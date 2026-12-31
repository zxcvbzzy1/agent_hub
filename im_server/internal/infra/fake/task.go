package fake

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"slices"
	"strings"
	"sync"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

func runID(r interfaces.RunRecord) string           { return r.ID }
func fileID(r interfaces.FileRecord) string         { return r.ID }
func artifactID(r interfaces.ArtifactRecord) string { return r.ID }

// Runs 实现任务仓储。
type Runs struct{ *table[interfaces.RunRecord] }

func unfinished(status string) bool {
	return status == interfaces.RunPending || status == interfaces.RunRunning
}

// Insert 实现 interfaces.RunRepository。
func (r *Runs) Insert(_ context.Context, record interfaces.RunRecord) error { return r.insert(record) }

// Get 实现 interfaces.RunRepository。
func (r *Runs) Get(_ context.Context, id string) (interfaces.RunRecord, error) { return r.byID(id) }

// FindOwned 实现 interfaces.RunRepository。
func (r *Runs) FindOwned(_ context.Context, id, ownerID string) (interfaces.RunRecord, error) {
	return r.one(func(one interfaces.RunRecord) bool { return one.ID == id && one.OwnerID == ownerID })
}

// ListByConversation 实现 interfaces.RunRepository。
func (r *Runs) ListByConversation(_ context.Context, id string, limit int) ([]interfaces.RunRecord, error) {
	return newest(r.find(func(one interfaces.RunRecord) bool { return one.ConversationID == id }), limit), nil
}

// FindActive 实现 interfaces.RunRepository。
func (r *Runs) FindActive(_ context.Context, conversationID string) (interfaces.RunRecord, error) {
	found := newest(r.find(func(one interfaces.RunRecord) bool {
		return one.ConversationID == conversationID && unfinished(one.Status)
	}), 1)
	if len(found) == 0 {
		return interfaces.RunRecord{}, fault.NotFound(r.missing)
	}
	return found[0], nil
}

// ListByOwner 实现 interfaces.RunRepository。
func (r *Runs) ListByOwner(_ context.Context, ownerID string, active bool, limit int) ([]interfaces.RunRecord, error) {
	return newest(r.find(func(one interfaces.RunRecord) bool {
		return one.OwnerID == ownerID && unfinished(one.Status) == active
	}), limit), nil
}

// ListUnfinished 实现 interfaces.RunRepository。
func (r *Runs) ListUnfinished(context.Context, int) ([]string, error) {
	ids := []string{}
	for _, one := range r.find(func(one interfaces.RunRecord) bool { return unfinished(one.Status) }) {
		ids = append(ids, one.ID)
	}
	return ids, nil
}

// MarkLaunched 实现 interfaces.RunRepository。
func (r *Runs) MarkLaunched(_ context.Context, id, workspaceID string) error {
	r.change(r.is(id), func(one *interfaces.RunRecord) { one.Launched, one.WorkspaceID = true, workspaceID })
	return nil
}

// RequestCancel 实现 interfaces.RunRepository。
func (r *Runs) RequestCancel(_ context.Context, id string) error {
	r.change(r.is(id), func(one *interfaces.RunRecord) { one.CancelRequested = true })
	return nil
}

// SaveProgress 实现 interfaces.RunRepository，不会清除取消标记。
func (r *Runs) SaveProgress(_ context.Context, record interfaces.RunRecord) error {
	r.change(r.is(record.ID), func(old *interfaces.RunRecord) {
		record.Launched, record.WorkspaceID = old.Launched, old.WorkspaceID
		record.CancelRequested = record.CancelRequested || old.CancelRequested
		record.Agents = slices.Clone(record.Agents)
		*old = record
	})
	return nil
}

// Delete 实现 interfaces.RunRepository。
func (r *Runs) Delete(_ context.Context, id string) error { r.remove(r.is(id)); return nil }

// Files 实现附件仓储。
type Files struct{ *table[interfaces.FileRecord] }

// Create 实现 interfaces.FileRepository。
func (r *Files) Create(_ context.Context, record interfaces.FileRecord) error {
	return r.insert(record)
}

// Get 实现 interfaces.FileRepository。
func (r *Files) Get(_ context.Context, id string) (interfaces.FileRecord, error) { return r.byID(id) }

// GetMany 实现 interfaces.FileRepository。
func (r *Files) GetMany(_ context.Context, ids []string) ([]interfaces.FileRecord, error) {
	items, seen := []interfaces.FileRecord{}, map[string]bool{}
	for _, id := range ids {
		if record, err := r.byID(id); err == nil && !seen[id] {
			items, seen[id] = append(items, record), true
		}
	}
	return items, nil
}

// ListAttached 实现 interfaces.FileRepository。
func (r *Files) ListAttached(_ context.Context, ownerID, before string, limit int) ([]interfaces.FileRecord, error) {
	return newest(r.find(func(one interfaces.FileRecord) bool {
		return one.OwnerID == ownerID && one.Status == interfaces.FileAttached && (before == "" || one.ID < before)
	}), limit), nil
}

// ListStale 实现 interfaces.FileRepository。
func (r *Files) ListStale(_ context.Context, now clock.Seconds, _ int) ([]interfaces.FileRecord, error) {
	return r.find(func(one interfaces.FileRecord) bool {
		return one.Status == interfaces.FileDeleting || one.Status == interfaces.FilePending && one.ExpiresAt <= now
	}), nil
}

// SetStatus 实现 interfaces.FileRepository。
func (r *Files) SetStatus(_ context.Context, id string, from []string, to string, expiresAt clock.Seconds) (bool, error) {
	return r.change(func(one interfaces.FileRecord) bool { return one.ID == id && slices.Contains(from, one.Status) },
		func(one *interfaces.FileRecord) { one.Status, one.ExpiresAt = to, expiresAt }), nil
}

// Links 实现附件关系仓储。
type Links struct{ Items []interfaces.LinkRecord }

// Add 实现 interfaces.LinkRepository，已经存在的不重复保存。
func (r *Links) Add(_ context.Context, links []interfaces.LinkRecord) error {
	for _, link := range links {
		if !slices.ContainsFunc(r.Items, func(old interfaces.LinkRecord) bool {
			return old.FileID == link.FileID && old.MessageID == link.MessageID
		}) {
			r.Items = append(r.Items, link)
		}
	}
	return nil
}

// ListByFile 实现 interfaces.LinkRepository。
func (r *Links) ListByFile(_ context.Context, id string) ([]interfaces.LinkRecord, error) {
	found := []interfaces.LinkRecord{}
	for _, link := range r.Items {
		if link.FileID == id {
			found = append(found, link)
		}
	}
	return found, nil
}

// RemoveByMessage 实现 interfaces.LinkRepository。
func (r *Links) RemoveByMessage(_ context.Context, id string) error {
	r.Items = slices.DeleteFunc(r.Items, func(link interfaces.LinkRecord) bool { return link.MessageID == id })
	return nil
}

// RemoveByConversation 实现 interfaces.LinkRepository。
func (r *Links) RemoveByConversation(_ context.Context, id string) error {
	r.Items = slices.DeleteFunc(r.Items, func(link interfaces.LinkRecord) bool { return link.ConversationID == id })
	return nil
}

// Artifacts 实现产物仓储。
type Artifacts struct {
	*table[interfaces.ArtifactRecord]
}

// Create 实现 interfaces.ArtifactRepository。
func (r *Artifacts) Create(_ context.Context, record interfaces.ArtifactRecord) error {
	return r.insert(record)
}

// FindOwned 实现 interfaces.ArtifactRepository。
func (r *Artifacts) FindOwned(_ context.Context, id, ownerID string) (interfaces.ArtifactRecord, error) {
	return r.one(func(one interfaces.ArtifactRecord) bool { return one.ID == id && one.OwnerID == ownerID })
}

// ListOwned 实现 interfaces.ArtifactRepository。
func (r *Artifacts) ListOwned(_ context.Context, ownerID string, limit int) ([]interfaces.ArtifactRecord, error) {
	return newest(r.find(func(one interfaces.ArtifactRecord) bool { return one.OwnerID == ownerID }), limit), nil
}

// Blobs 实现文件内容的保存。
type Blobs struct{ Content map[string]string }

// Save 实现 interfaces.BlobStore。
func (b *Blobs) Save(_ context.Context, id string, content io.Reader, limit int64) (int64, string, error) {
	raw, err := io.ReadAll(content)
	if err != nil {
		return 0, "", err //nolint:wrapcheck // 测试替身
	}
	if int64(len(raw)) > limit {
		return 0, "", fault.New(fault.KindTooLarge, "文件超过大小上限")
	}
	b.Content[id] = string(raw)
	return int64(len(raw)), "sha-" + id, nil
}

// Open 实现 interfaces.BlobStore。
func (b *Blobs) Open(_ context.Context, id string) (io.ReadCloser, error) {
	content, found := b.Content[id]
	if !found {
		return nil, fault.NotFound("文件不存在")
	}
	return io.NopCloser(strings.NewReader(content)), nil
}

// Delete 实现 interfaces.BlobStore。
func (b *Blobs) Delete(_ context.Context, id string) error { delete(b.Content, id); return nil }

// Events 实现事件仓储。
type Events struct {
	mu     sync.Mutex
	items  []interfaces.EventRecord
	pushed map[string]bool
}

// Names 返回保存过的事件名称。
func (r *Events) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.items))
	for _, one := range r.items {
		names = append(names, one.Name)
	}
	return names
}

// Payloads 返回指定名称的事件内容。
func (r *Events) Payloads(name string) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	found := []map[string]any{}
	for _, one := range r.items {
		var body struct {
			Payload map[string]any `json:"payload"`
		}
		if one.Name == name && json.Unmarshal(one.Body, &body) == nil {
			found = append(found, body.Payload)
		}
	}
	return found
}

func (r *Events) find(match func(interfaces.EventRecord) bool) []interfaces.EventRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	found := []interfaces.EventRecord{}
	for _, one := range r.items {
		if match(one) {
			found = append(found, one)
		}
	}
	return found
}

// Insert 实现 interfaces.EventRepository。
func (r *Events) Insert(_ context.Context, record interfaces.EventRecord) (bool, error) {
	if len(r.find(func(one interfaces.EventRecord) bool { return one.ID == record.ID })) > 0 {
		return false, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = append(r.items, record)
	return true, nil
}

// MarkPushed 实现 interfaces.EventRepository。
func (r *Events) MarkPushed(_ context.Context, ids []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		r.pushed[id] = true
	}
	return nil
}

// ListUnpushed 实现 interfaces.EventRepository。
func (r *Events) ListUnpushed(_ context.Context, before clock.Seconds, _ int) ([]interfaces.EventRecord, error) {
	return r.find(func(one interfaces.EventRecord) bool { return !r.pushed[one.ID] && one.CreatedAt <= before }), nil
}

// ListRecent 实现 interfaces.EventRepository。
func (r *Events) ListRecent(_ context.Context, id string, _ int) ([]interfaces.EventRecord, error) {
	return r.find(func(one interfaces.EventRecord) bool { return one.ConversationID == id }), nil
}

// DeleteByRun 实现 interfaces.EventRepository。
func (r *Events) DeleteByRun(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = slices.DeleteFunc(r.items, func(one interfaces.EventRecord) bool { return one.RunID == id })
	return nil
}

// DeleteByConversation 实现 interfaces.EventRepository。
func (r *Events) DeleteByConversation(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = slices.DeleteFunc(r.items, func(one interfaces.EventRecord) bool { return one.ConversationID == id })
	return nil
}

// Stream 实现实时推送。Read 返回已有的内容后结束。
type Stream struct {
	mu     sync.Mutex
	frames []interfaces.EventFrame
	Down   bool
	// Resumed 表示游标有效。
	Resumed bool
	Resets  int
}

// Names 返回推送过的事件名称。
func (s *Stream) Names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.frames))
	for _, frame := range s.frames {
		names = append(names, frame.Name)
	}
	return names
}

// Append 实现 interfaces.EventStream。
func (s *Stream) Append(_ context.Context, _, name string, body json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Down {
		return errors.New("redis down")
	}
	s.frames = append(s.frames, interfaces.EventFrame{Name: name, Body: body, Cursor: "g/" + name})
	return nil
}

// Resume 实现 interfaces.EventStream。
func (s *Stream) Resume(context.Context, string, string) (string, bool, error) {
	return "g/0", s.Resumed, nil
}

// Read 实现 interfaces.EventStream。
func (s *Stream) Read(context.Context, string, string) iter.Seq2[interfaces.EventFrame, error] {
	s.mu.Lock()
	frames := slices.Clone(s.frames)
	s.mu.Unlock()
	return func(yield func(interfaces.EventFrame, error) bool) {
		for _, frame := range frames {
			if !yield(frame, nil) {
				return
			}
		}
	}
}

// Reset 实现 interfaces.EventStream。
func (s *Stream) Reset(context.Context, string) error { s.Resets++; return nil }
