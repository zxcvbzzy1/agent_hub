package file

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

type world struct {
	Repository
	records  map[string]file.File
	links    []file.Link
	messages map[string]bool
	blobs    map[string]string
	remote   error
	events   int
	now      time.Time
}

func (w *world) Create(_ context.Context, f file.File) error { w.records[f.ID] = f; return nil }
func (w *world) Get(_ context.Context, id string) (file.File, error) {
	record, ok := w.records[id]
	if !ok {
		return file.File{}, fault.NotFound("文件不存在")
	}
	return record, nil
}

func (w *world) ListStale(_ context.Context, now clock.Seconds, _ int) (items []file.File, _ error) {
	for _, record := range w.records {
		if record.Status == file.StatusDeleting || record.Status == file.StatusPending && record.ExpiresAt <= now {
			items = append(items, record)
		}
	}
	return items, nil
}

func (w *world) SetStatus(_ context.Context, id string, from []string, to string, expires clock.Seconds) (bool, error) {
	record := w.records[id]
	if !slices.Contains(from, record.Status) {
		return false, nil
	}
	record.Status, record.ExpiresAt = to, expires
	w.records[id] = record
	return true, nil
}

func (w *world) Add(_ context.Context, links []file.Link) error {
	w.links = append(w.links, links...)
	return nil
}
func (w *world) RemoveByMessage(context.Context, string) error           { w.links = nil; return nil }
func (w *world) RemoveByConversation(context.Context, string) error      { return nil }
func (w *world) ListByFile(context.Context, string) ([]file.Link, error) { return w.links, nil }
func (w *world) Exists(_ context.Context, id string) (bool, error)       { return w.messages[id], nil }
func (w *world) DeleteInputFile(context.Context, string, string) error   { return w.remote }
func (w *world) Publish(context.Context, event.Event) error              { w.events++; return nil }

type blobStore struct{ *world }

func (b blobStore) Save(_ context.Context, id string, content io.Reader, _ int64) (int64, string, error) {
	raw, err := io.ReadAll(content)
	b.blobs[id] = string(raw)
	return int64(len(raw)), "sum", err
}
func (b blobStore) Open(_ context.Context, id string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(b.blobs[id])), nil
}
func (b blobStore) Delete(_ context.Context, id string) error { delete(b.blobs, id); return nil }

func upload(t *testing.T) (*world, *Service, file.File) {
	t.Helper()
	w := &world{records: map[string]file.File{}, messages: map[string]bool{}, blobs: map[string]string{}, now: time.Unix(1000, 0)}
	service := New(Deps{Files: w, Links: w, Messages: w, Blobs: blobStore{w}, Remote: w, Events: w,
		NewID: func() string { return "f" }, Now: func() time.Time { return w.now }, Logger: slog.New(slog.DiscardHandler)})
	record, err := service.Upload(t.Context(), "u", "a.txt", "text/plain", strings.NewReader("x"))
	require.NoError(t, err)
	return w, service, record
}

func draft() message.Message {
	return message.Message{ID: "m", ConversationID: "c", Parts: []message.Part{{Type: message.PartFile, FileID: "f"}}}
}

func TestUnsentFileExpires(t *testing.T) {
	w, service, _ := upload(t)
	w.now = w.now.Add(file.PendingTTL + time.Second)
	_, _, err := service.Download(t.Context(), "u", "f")
	assert.True(t, fault.Is(err, fault.KindGone))
	require.NoError(t, service.Sweep(t.Context()))
	assert.Empty(t, w.blobs)
	assert.Equal(t, file.StatusDeleted, w.records["f"].Status)
}

func TestSweepKeepsFileOfASavedMessage(t *testing.T) {
	w, service, _ := upload(t)
	_, err := service.Attach(t.Context(), "u", draft())
	require.NoError(t, err)
	// 消息已经保存，但进程在 Commit 之前退出。
	w.messages["m"] = true
	w.now = w.now.Add(2 * file.PendingTTL)
	require.NoError(t, service.Sweep(t.Context()))
	assert.Equal(t, file.StatusAttached, w.records["f"].Status)
	assert.NotEmpty(t, w.blobs)
}

func TestInterruptedDeletionIsFinishedBySweep(t *testing.T) {
	w, service, _ := upload(t)
	w.links, w.remote = []file.Link{{FileID: "f", ConversationID: "c"}}, fault.New(fault.KindUnavailable, "不可用")
	_, err := service.Delete(t.Context(), "u", "f")
	require.Error(t, err)
	assert.NotEmpty(t, w.blobs)
	w.remote = nil
	require.NoError(t, service.Sweep(t.Context()))
	assert.Empty(t, w.blobs)
	assert.Equal(t, 1, w.events)
}

func TestOnlyTheOwnerCanUseAFile(t *testing.T) {
	_, service, _ := upload(t)
	_, err := service.Attach(t.Context(), "other", draft())
	assert.True(t, fault.Is(err, fault.KindInvalid))
	_, err = service.Delete(t.Context(), "other", "f")
	assert.True(t, fault.Is(err, fault.KindNotFound))
}
