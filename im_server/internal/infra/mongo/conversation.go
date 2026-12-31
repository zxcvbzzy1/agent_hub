package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
)

type workspaceDoc struct {
	Path      string `bson:"path"`
	CustomID  string `bson:"custom_id"`
	ManagedID string `bson:"managed_id"`
}

// knowledgeDoc 是会话可以查的知识库。以前保存的会话没有这一项，mode 为空。
type knowledgeDoc struct {
	Mode    string   `bson:"mode"`
	BaseIDs []string `bson:"base_ids"`
}

type conversationDoc struct {
	ID             string        `bson:"_id"`
	Title          string        `bson:"title"`
	OwnerID        string        `bson:"owner_id"`
	LeadAgentID    string        `bson:"lead_agent_id"`
	MemberAgentIDs []string      `bson:"member_agent_ids"`
	Mode           string        `bson:"mode"`
	Workspace      workspaceDoc  `bson:"workspace"`
	MemoryWrite    bool          `bson:"memory_write"`
	Knowledge      knowledgeDoc  `bson:"knowledge"`
	AvatarURL      string        `bson:"avatar_url"`
	OriginID       string        `bson:"origin_id"`
	Dispatched     bool          `bson:"dispatched"`
	Pinned         bool          `bson:"pinned"`
	PinnedAt       clock.Seconds `bson:"pinned_at"`
	Archived       bool          `bson:"archived"`
	ArchivedAt     clock.Seconds `bson:"archived_at"`
	Deleting       bool          `bson:"deleting"`
	CreatedAt      clock.Seconds `bson:"created_at"`
	UpdatedAt      clock.Seconds `bson:"updated_at"`
}

func newConversationDoc(c interfaces.ConversationRecord) conversationDoc {
	return conversationDoc{
		ID: c.ID, Title: c.Title, OwnerID: c.OwnerID, LeadAgentID: c.LeadAgentID, MemberAgentIDs: c.MemberAgentIDs,
		Mode: c.Mode, Workspace: workspaceDoc(c.Workspace), MemoryWrite: c.MemoryWrite, Knowledge: knowledgeDoc(c.Knowledge),
		AvatarURL: c.AvatarURL, OriginID: c.OriginID, Dispatched: c.Dispatched,
		Pinned: c.Pinned, PinnedAt: c.PinnedAt, Archived: c.Archived, ArchivedAt: c.ArchivedAt, Deleting: c.Deleting,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func (d conversationDoc) item() interfaces.ConversationRecord {
	return interfaces.ConversationRecord{
		ID: d.ID, Title: d.Title, OwnerID: d.OwnerID, LeadAgentID: d.LeadAgentID, MemberAgentIDs: d.MemberAgentIDs,
		Mode: d.Mode, Workspace: interfaces.DirectoryRecord(d.Workspace), MemoryWrite: d.MemoryWrite, Knowledge: interfaces.KnowledgeScope(d.Knowledge),
		AvatarURL: d.AvatarURL, OriginID: d.OriginID, Dispatched: d.Dispatched,
		Pinned: d.Pinned, PinnedAt: d.PinnedAt, Archived: d.Archived, ArchivedAt: d.ArchivedAt, Deleting: d.Deleting,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

// Conversations 实现会话仓储。已经标记删除的会话对用户不可见。
type Conversations struct {
	collection[conversationDoc, interfaces.ConversationRecord]
}

// NewConversations 创建会话仓储。
func NewConversations(c *Client) *Conversations {
	return &Conversations{collection[conversationDoc, interfaces.ConversationRecord]{
		col: c.db.Collection(conversationsCollection), toItem: conversationDoc.item, missing: "会话不存在"}}
}

// Insert 保存新会话。
func (r *Conversations) Insert(ctx context.Context, c interfaces.ConversationRecord) error {
	return r.insert(ctx, newConversationDoc(c))
}

// FindOwned 返回自己的会话。
func (r *Conversations) FindOwned(ctx context.Context, id, ownerID string) (interfaces.ConversationRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id, "owner_id": ownerID, "deleting": false})
}

// ListOwned 返回自己的全部会话，最近有活动的在前。
func (r *Conversations) ListOwned(ctx context.Context, ownerID string) ([]interfaces.ConversationRecord, error) {
	return r.find(ctx, bson.M{"owner_id": ownerID, "deleting": false},
		bson.D{{Key: "updated_at", Value: -1}, {Key: "_id", Value: -1}}, 0)
}

// Update 保存用户可以修改的设置。
func (r *Conversations) Update(ctx context.Context, c interfaces.ConversationRecord) error {
	doc := newConversationDoc(c)
	_, err := r.updateOne(ctx, bson.M{"_id": c.ID}, bson.M{
		"title": doc.Title, "lead_agent_id": doc.LeadAgentID, "member_agent_ids": doc.MemberAgentIDs, "mode": doc.Mode,
		"memory_write": doc.MemoryWrite, "knowledge": doc.Knowledge, "avatar_url": doc.AvatarURL, "pinned": doc.Pinned, "pinned_at": doc.PinnedAt,
		"archived": doc.Archived, "archived_at": doc.ArchivedAt,
	})
	return err
}

// SetDirectory 保存用户指定的已有目录，path 为空表示改用系统创建的目录。
func (r *Conversations) SetDirectory(ctx context.Context, id, path, workspaceID string) error {
	_, err := r.updateOne(ctx, bson.M{"_id": id}, bson.M{"workspace.path": path, "workspace.custom_id": workspaceID})
	return err
}

// SetManagedWorkspace 只在还没有目录时写入，返回最终使用的编号。
func (r *Conversations) SetManagedWorkspace(ctx context.Context, id, workspaceID string) (string, error) {
	if _, err := r.updateOne(ctx, bson.M{"_id": id, "workspace.managed_id": ""},
		bson.M{"workspace.managed_id": workspaceID}); err != nil {
		return "", err
	}
	item, err := r.findOne(ctx, bson.M{"_id": id})
	return item.Workspace.ManagedID, err
}

// Touch 更新最近活动时间，不会改成更早的时间。
func (r *Conversations) Touch(ctx context.Context, id string, at clock.Seconds) error {
	if _, err := r.col.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$max": bson.M{"updated_at": at}}); err != nil {
		return fmt.Errorf("touch conversation: %w", err)
	}
	return nil
}

// Detach 让来源会话派发的子会话变成普通会话。
func (r *Conversations) Detach(ctx context.Context, ownerID, originID string) error {
	if _, err := r.col.UpdateMany(ctx, bson.M{"owner_id": ownerID, "origin_id": originID, "dispatched": true},
		bson.M{"$set": bson.M{"origin_id": "", "dispatched": false}}); err != nil {
		return fmt.Errorf("detach conversations: %w", err)
	}
	return nil
}

// WorkspaceInUse 判断除 exceptID 以外，还有没有会话使用这个工作目录。
func (r *Conversations) WorkspaceInUse(ctx context.Context, ownerID, workspaceID, exceptID string) (bool, error) {
	items, err := r.find(ctx, bson.M{"owner_id": ownerID, "deleting": false, "_id": bson.M{"$ne": exceptID},
		"$or": bson.A{bson.M{"workspace.managed_id": workspaceID}, bson.M{"workspace.custom_id": workspaceID}}}, oldestFirst, 1)
	return len(items) > 0, err
}

// MarkDeleting 标记会话正在删除，之后用户不再看到它。
func (r *Conversations) MarkDeleting(ctx context.Context, id string) error {
	_, err := r.updateOne(ctx, bson.M{"_id": id}, bson.M{"deleting": true})
	return err
}

// GetDeleting 返回正在删除的会话。
func (r *Conversations) GetDeleting(ctx context.Context, id string) (interfaces.ConversationRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id, "deleting": true})
}

// ListDeleting 返回没有删除完的会话。
func (r *Conversations) ListDeleting(ctx context.Context, limit int) ([]interfaces.ConversationRecord, error) {
	return r.find(ctx, bson.M{"deleting": true}, oldestFirst, limit)
}

// Delete 删除会话记录。
func (r *Conversations) Delete(ctx context.Context, id string) error {
	return r.deleteMany(ctx, bson.M{"_id": id})
}

// RemoveAgent 把智能体从用户的会话设置里去掉。
func (r *Conversations) RemoveAgent(ctx context.Context, ownerID, agentID string) error {
	if _, err := r.col.UpdateMany(ctx, bson.M{"owner_id": ownerID, "lead_agent_id": agentID},
		bson.M{"$set": bson.M{"lead_agent_id": ""}}); err != nil {
		return fmt.Errorf("clear lead agent: %w", err)
	}
	if _, err := r.col.UpdateMany(ctx, bson.M{"owner_id": ownerID, "member_agent_ids": agentID},
		bson.M{"$pull": bson.M{"member_agent_ids": agentID}}); err != nil {
		return fmt.Errorf("remove member agent: %w", err)
	}
	return nil
}
