package fake

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

func conversationID(r interfaces.ConversationRecord) string { return r.ID }
func messageID(r interfaces.MessageRecord) string           { return r.ID }
func favoriteID(r interfaces.FavoriteRecord) string         { return r.ID }

// Conversations 实现会话仓储。
type Conversations struct {
	*table[interfaces.ConversationRecord]
}

// Insert 实现 interfaces.ConversationRepository。
func (r *Conversations) Insert(_ context.Context, record interfaces.ConversationRecord) error {
	return r.insert(record)
}

// FindOwned 实现 interfaces.ConversationRepository。
func (r *Conversations) FindOwned(_ context.Context, id, ownerID string) (interfaces.ConversationRecord, error) {
	return r.one(func(one interfaces.ConversationRecord) bool {
		return one.ID == id && one.OwnerID == ownerID && !one.Deleting
	})
}

// ListOwned 实现 interfaces.ConversationRepository。
func (r *Conversations) ListOwned(_ context.Context, ownerID string) ([]interfaces.ConversationRecord, error) {
	items := r.find(func(one interfaces.ConversationRecord) bool { return one.OwnerID == ownerID && !one.Deleting })
	slices.SortStableFunc(items, func(a, b interfaces.ConversationRecord) int { return int(b.UpdatedAt - a.UpdatedAt) })
	return items, nil
}

// Update 实现 interfaces.ConversationRepository，不包括工作目录和活动时间。
func (r *Conversations) Update(_ context.Context, record interfaces.ConversationRecord) error {
	r.change(r.is(record.ID), func(old *interfaces.ConversationRecord) {
		record.Workspace, record.UpdatedAt, record.Deleting = old.Workspace, old.UpdatedAt, old.Deleting
		*old = record
	})
	return nil
}

// SetDirectory 实现 interfaces.ConversationRepository。
func (r *Conversations) SetDirectory(_ context.Context, id, path, workspaceID string) error {
	r.change(r.is(id), func(one *interfaces.ConversationRecord) {
		one.Workspace.Path, one.Workspace.CustomID = path, workspaceID
	})
	return nil
}

// SetManagedWorkspace 实现 interfaces.ConversationRepository。
func (r *Conversations) SetManagedWorkspace(_ context.Context, id, workspaceID string) (string, error) {
	r.change(r.is(id), func(one *interfaces.ConversationRecord) {
		if one.Workspace.ManagedID == "" {
			one.Workspace.ManagedID = workspaceID
		}
	})
	record, err := r.byID(id)
	return record.Workspace.ManagedID, err
}

// Touch 实现 interfaces.ConversationRepository。
func (r *Conversations) Touch(_ context.Context, id string, at clock.Seconds) error {
	r.change(r.is(id), func(one *interfaces.ConversationRecord) { one.UpdatedAt = max(one.UpdatedAt, at) })
	return nil
}

// RemoveAgent 实现 interfaces.ConversationRepository。
func (r *Conversations) RemoveAgent(_ context.Context, ownerID, agentID string) error {
	r.change(func(one interfaces.ConversationRecord) bool { return one.OwnerID == ownerID }, func(one *interfaces.ConversationRecord) {
		if one.LeadAgentID == agentID {
			one.LeadAgentID = ""
		}
		one.MemberAgentIDs = slices.DeleteFunc(slices.Clone(one.MemberAgentIDs), func(id string) bool { return id == agentID })
	})
	return nil
}

// Detach 实现 interfaces.ConversationRepository。
func (r *Conversations) Detach(_ context.Context, ownerID, originID string) error {
	r.change(func(one interfaces.ConversationRecord) bool {
		return one.OwnerID == ownerID && one.OriginID == originID && one.Dispatched
	}, func(one *interfaces.ConversationRecord) { one.OriginID, one.Dispatched = "", false })
	return nil
}

// WorkspaceInUse 实现 interfaces.ConversationRepository。
func (r *Conversations) WorkspaceInUse(_ context.Context, ownerID, workspaceID, exceptID string) (bool, error) {
	return len(r.find(func(one interfaces.ConversationRecord) bool {
		return one.OwnerID == ownerID && one.ID != exceptID && !one.Deleting &&
			(one.Workspace.ManagedID == workspaceID || one.Workspace.CustomID == workspaceID)
	})) > 0, nil
}

// MarkDeleting 实现 interfaces.ConversationRepository。
func (r *Conversations) MarkDeleting(_ context.Context, id string) error {
	r.change(r.is(id), func(one *interfaces.ConversationRecord) { one.Deleting = true })
	return nil
}

// GetDeleting 实现 interfaces.ConversationRepository。
func (r *Conversations) GetDeleting(_ context.Context, id string) (interfaces.ConversationRecord, error) {
	return r.one(func(one interfaces.ConversationRecord) bool { return one.ID == id && one.Deleting })
}

// ListDeleting 实现 interfaces.ConversationRepository。
func (r *Conversations) ListDeleting(context.Context, int) ([]interfaces.ConversationRecord, error) {
	return r.find(func(one interfaces.ConversationRecord) bool { return one.Deleting }), nil
}

// Delete 实现 interfaces.ConversationRepository。
func (r *Conversations) Delete(_ context.Context, id string) error { r.remove(r.is(id)); return nil }

// Messages 实现消息仓储。
type Messages struct {
	*table[interfaces.MessageRecord]
	Actions []interfaces.ActionRecord
	// BeforeInsert 在保存之前执行，用来模拟同时到达的请求。
	BeforeInsert func(record interfaces.MessageRecord)
	// BeforeAssign 在关联任务之前执行，作用相同。
	BeforeAssign func(messageID string)
}

// Insert 实现 interfaces.MessageRepository。
func (r *Messages) Insert(_ context.Context, record interfaces.MessageRecord) error {
	if hook := r.BeforeInsert; hook != nil {
		r.BeforeInsert = nil
		hook(record)
	}
	if record.ClientID != "" && len(r.find(sameClient(record.SenderID, record.ClientID))) > 0 {
		return fault.Conflict("数据已经存在")
	}
	return r.insert(record)
}

func sameClient(senderID, clientID string) func(interfaces.MessageRecord) bool {
	return func(one interfaces.MessageRecord) bool { return one.SenderID == senderID && one.ClientID == clientID }
}

// Get 实现 interfaces.MessageRepository。
func (r *Messages) Get(_ context.Context, id string) (interfaces.MessageRecord, error) {
	return r.byID(id)
}

// Exists 实现 interfaces.MessageRepository。
func (r *Messages) Exists(_ context.Context, id string) (bool, error) {
	return len(r.find(r.is(id))) > 0, nil
}

// FindByClientID 实现 interfaces.MessageRepository。
func (r *Messages) FindByClientID(_ context.Context, senderID, clientID string) (interfaces.MessageRecord, error) {
	return r.one(sameClient(senderID, clientID))
}

func (r *Messages) before(conversationID, id string) []interfaces.MessageRecord {
	items := byTime(r.find(func(one interfaces.MessageRecord) bool { return one.ConversationID == conversationID }))
	if end := slices.IndexFunc(items, r.is(id)); end >= 0 {
		return items[:end]
	}
	return items
}

func byTime(items []interfaces.MessageRecord) []interfaces.MessageRecord {
	slices.SortStableFunc(items, func(a, b interfaces.MessageRecord) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
	return items
}

// ListQueued 实现 interfaces.MessageRepository。
func (r *Messages) ListQueued(_ context.Context, conversationID string) ([]interfaces.MessageRecord, error) {
	return byTime(r.find(func(one interfaces.MessageRecord) bool {
		return one.ConversationID == conversationID && one.Status == interfaces.MessageQueued
	})), nil
}

// QueuedConversations 实现 interfaces.MessageRepository。
func (r *Messages) QueuedConversations(context.Context) ([]string, error) {
	ids := []string{}
	for _, one := range r.All() {
		if one.Status == interfaces.MessageQueued && !slices.Contains(ids, one.ConversationID) {
			ids = append(ids, one.ConversationID)
		}
	}
	return ids, nil
}

// ListWindow 实现 interfaces.MessageRepository。
func (r *Messages) ListWindow(_ context.Context, conversationID, beforeID string, limit int) ([]interfaces.MessageRecord, bool, error) {
	items := r.before(conversationID, beforeID)
	start := max(0, len(items)-limit)
	return items[start:], start > 0, nil
}

// ListBefore 实现 interfaces.MessageRepository。
func (r *Messages) ListBefore(_ context.Context, record interfaces.MessageRecord, limit int) ([]interfaces.MessageRecord, error) {
	items := r.before(record.ConversationID, record.ID)
	return items[max(0, len(items)-limit):], nil
}

// ListByRun 实现 interfaces.MessageRepository。
func (r *Messages) ListByRun(_ context.Context, runID string) ([]interfaces.MessageRecord, error) {
	return byTime(r.find(func(one interfaces.MessageRecord) bool { return one.RunID == runID })), nil
}

// Counts 实现 interfaces.MessageRepository。
func (r *Messages) Counts(_ context.Context, ids []string) (map[string]int, error) {
	counts := map[string]int{}
	for _, one := range r.All() {
		if slices.Contains(ids, one.ConversationID) {
			counts[one.ConversationID]++
		}
	}
	return counts, nil
}

// Latest 实现 interfaces.MessageRepository。
func (r *Messages) Latest(_ context.Context, ids []string) (map[string]interfaces.MessageRecord, error) {
	latest := map[string]interfaces.MessageRecord{}
	for _, one := range r.All() {
		if slices.Contains(ids, one.ConversationID) {
			latest[one.ConversationID] = one
		}
	}
	return latest, nil
}

// AssignRun 实现 interfaces.MessageRepository。
func (r *Messages) AssignRun(_ context.Context, messageID, previous string, to interfaces.Placement) (bool, error) {
	if hook := r.BeforeAssign; hook != nil {
		r.BeforeAssign = nil
		hook(messageID)
	}
	return r.change(func(one interfaces.MessageRecord) bool { return one.ID == messageID && one.RunID == previous },
		func(one *interfaces.MessageRecord) {
			one.RunID, one.Status = to.RunID, to.Status
			if to.CreatedAt != 0 {
				one.CreatedAt = to.CreatedAt
			}
		}), nil
}

// SetRunStatus 实现 interfaces.MessageRepository。
func (r *Messages) SetRunStatus(_ context.Context, messageID, runID, status string) error {
	r.change(func(one interfaces.MessageRecord) bool { return one.ID == messageID && one.RunID == runID },
		func(one *interfaces.MessageRecord) { one.Status = status })
	return nil
}

// SetMetadata 实现 interfaces.MessageRepository。
func (r *Messages) SetMetadata(_ context.Context, id string, metadata map[string]any) error {
	r.change(r.is(id), func(one *interfaces.MessageRecord) { one.Metadata = maps.Clone(metadata) })
	return nil
}

// InsertAction 实现 interfaces.MessageRepository。
func (r *Messages) InsertAction(_ context.Context, _ string, action interfaces.ActionRecord) error {
	r.Actions = append(r.Actions, action)
	return nil
}

// Delete 实现 interfaces.MessageRepository。
func (r *Messages) Delete(_ context.Context, id string) error { r.remove(r.is(id)); return nil }

// RemoveByConversation 实现 interfaces.MessageRepository。
func (r *Messages) RemoveByConversation(_ context.Context, id string) error {
	r.remove(func(one interfaces.MessageRecord) bool { return one.ConversationID == id })
	return nil
}

// Favorites 实现收藏仓储。
type Favorites struct {
	*table[interfaces.FavoriteRecord]
}

// Insert 实现 interfaces.FavoriteRepository。
func (r *Favorites) Insert(_ context.Context, record interfaces.FavoriteRecord) error {
	return r.insert(record)
}

// List 实现 interfaces.FavoriteRepository。
func (r *Favorites) List(_ context.Context, conversationID string) ([]interfaces.FavoriteRecord, error) {
	return r.find(func(one interfaces.FavoriteRecord) bool { return one.ConversationID == conversationID }), nil
}

// FindOwned 实现 interfaces.FavoriteRepository。
func (r *Favorites) FindOwned(_ context.Context, id, ownerID string) (interfaces.FavoriteRecord, error) {
	return r.one(func(one interfaces.FavoriteRecord) bool { return one.ID == id && one.OwnerID == ownerID })
}

// Update 实现 interfaces.FavoriteRepository。
func (r *Favorites) Update(_ context.Context, record interfaces.FavoriteRecord) error {
	r.change(r.is(record.ID), func(one *interfaces.FavoriteRecord) { *one = record })
	return nil
}

// Delete 实现 interfaces.FavoriteRepository。
func (r *Favorites) Delete(_ context.Context, id string) error { r.remove(r.is(id)); return nil }

// RemoveByConversation 实现 interfaces.FavoriteRepository。
func (r *Favorites) RemoveByConversation(_ context.Context, id string) error {
	r.remove(func(one interfaces.FavoriteRecord) bool { return one.ConversationID == id })
	return nil
}
