package chat

import (
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
)

// 这里是会话业务对外的 JSON 格式，HTTP 接口和推送的事件共用。

// DirectoryView 是会话的工作目录。
type DirectoryView struct {
	Path string `json:"path"`
}

// ConversationView 是会话。
type ConversationView struct {
	ID             string         `json:"conversation_id"`
	Title          string         `json:"title"`
	OwnerID        string         `json:"created_by"`
	LeadAgentID    string         `json:"lead_agent_id"`
	MemberAgentIDs []string       `json:"member_agent_ids"`
	Mode           string         `json:"mode"`
	Workspace      DirectoryView  `json:"workspace"`
	MemoryWrite    bool           `json:"memory_write_enabled"`
	Knowledge      KnowledgeScope `json:"knowledge"`
	AvatarURL      string         `json:"avatar_url"`
	OriginID       string         `json:"origin_conversation_id"`
	Dispatched     bool           `json:"dispatched"`
	Pinned         bool           `json:"pinned"`
	PinnedAt       clock.Seconds  `json:"pinned_at"`
	Archived       bool           `json:"archived"`
	ArchivedAt     clock.Seconds  `json:"archived_at"`
	CreatedAt      clock.Seconds  `json:"created_at"`
	UpdatedAt      clock.Seconds  `json:"updated_at"`
}

// View 返回对外的格式。
func (c *Conversation) View() ConversationView {
	d := c.data
	mode, bases := c.Knowledge()
	return ConversationView{ID: d.ID, Title: d.Title, OwnerID: d.OwnerID, LeadAgentID: d.LeadAgentID,
		MemberAgentIDs: d.MemberAgentIDs, Mode: d.Mode, Workspace: DirectoryView{Path: d.Workspace.Path},
		MemoryWrite: d.MemoryWrite, Knowledge: KnowledgeScope{Mode: mode, BaseIDs: bases},
		AvatarURL: d.AvatarURL, OriginID: d.OriginID, Dispatched: d.Dispatched, Pinned: d.Pinned, PinnedAt: d.PinnedAt, Archived: d.Archived,
		ArchivedAt: d.ArchivedAt, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
}

// Summary 是会话列表里的一项。
type Summary struct {
	ConversationView
	LastMessage  *MessageView `json:"last_message"`
	MessageCount int          `json:"message_count"`
}

// Activity 是用来计算未读数的摘要。
type Activity struct {
	ConversationID string        `json:"conversation_id"`
	MessageCount   int           `json:"message_count"`
	LastMessageAt  clock.Seconds `json:"last_message_at"`
	UpdatedAt      clock.Seconds `json:"updated_at"`
}

// PartView 是消息的一段内容。
type PartView struct {
	Type        string         `json:"type"`
	Text        string         `json:"text,omitempty"`
	Language    string         `json:"language,omitempty"`
	URL         string         `json:"url,omitempty"`
	Name        string         `json:"name,omitempty"`
	MimeType    string         `json:"mime_type,omitempty"`
	Size        int64          `json:"size,omitempty"`
	ArtifactID  string         `json:"artifact_id,omitempty"`
	FileID      string         `json:"file_id,omitempty"`
	Diff        string         `json:"diff,omitempty"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// MessageView 是消息。
type MessageView struct {
	ID             string         `json:"message_id"`
	ConversationID string         `json:"conversation_id"`
	SenderType     string         `json:"sender_type"`
	SenderID       string         `json:"sender_id"`
	Parts          []PartView     `json:"content_parts"`
	Mentions       []string       `json:"mentions"`
	ReplyTo        string         `json:"reply_to"`
	QuoteOf        string         `json:"quote_of"`
	RunID          string         `json:"run_id"`
	Status         string         `json:"status"`
	ClientID       string         `json:"client_message_id,omitempty"`
	Metadata       map[string]any `json:"metadata"`
	CreatedAt      clock.Seconds  `json:"created_at"`
	UpdatedAt      clock.Seconds  `json:"updated_at"`
}

// View 返回对外的格式。
func (m *Message) View() MessageView {
	d := m.data
	parts := make([]PartView, 0, len(d.Parts))
	for _, part := range d.Parts {
		parts = append(parts, PartView(part))
	}
	return MessageView{ID: d.ID, ConversationID: d.ConversationID, SenderType: d.SenderType, SenderID: d.SenderID,
		Parts: parts, Mentions: d.Mentions, ReplyTo: d.ReplyTo, QuoteOf: d.QuoteOf, RunID: d.RunID, Status: d.Status,
		ClientID: d.ClientID, Metadata: d.Metadata, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
}

// ActionView 是用户对消息的操作。
type ActionView struct {
	ID        string         `json:"action_id"`
	MessageID string         `json:"message_id"`
	Type      string         `json:"action_type"`
	ActorID   string         `json:"actor_id"`
	Payload   map[string]any `json:"payload"`
	CreatedAt clock.Seconds  `json:"created_at"`
}

// FavoriteView 是收藏。
type FavoriteView struct {
	ID              string        `json:"favorite_id"`
	ConversationID  string        `json:"conversation_id"`
	OwnerID         string        `json:"created_by"`
	Title           string        `json:"title"`
	Content         string        `json:"content"`
	SourceMessageID string        `json:"source_message_id"`
	Enabled         bool          `json:"enabled"`
	CreatedAt       clock.Seconds `json:"created_at"`
	UpdatedAt       clock.Seconds `json:"updated_at"`
}

// View 返回对外的格式。
func (f *Favorite) View() FavoriteView { return FavoriteView(f.data) }

func actionView(record interfaces.ActionRecord) ActionView { return ActionView(record) }
