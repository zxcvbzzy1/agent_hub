// Package event 定义推送给前端的业务事件。
package event

import (
	"encoding/json"

	"agenthub/internal/shared/clock"
)

// 会话事件流里的事件名称。运行产生的事件沿用 agent_flow 的名称。
const (
	MessageCreated      = "message.created"
	MessageRegenerated  = "message.regenerated"
	MessageAction       = "message.action"
	ConversationCreated = "conversation.created"
	ConversationUpdated = "conversation.updated"
	FavoriteCreated     = "favorite.created"
	FavoriteUpdated     = "favorite.updated"
	FavoriteDeleted     = "favorite.deleted"
	FileDeleted         = "file.deleted"
	RunCreated          = "run.created"
	TaskUpdated         = "task.updated"
)

// Event 是会话里的一条业务事件。ID 相同的事件只保存一次。
type Event struct {
	ID             string         `json:"event_id"`
	Name           string         `json:"name"`
	ConversationID string         `json:"conversation_id"`
	RunID          string         `json:"run_id"`
	MessageID      string         `json:"message_id"`
	AgentID        string         `json:"agent_id"`
	AgentName      string         `json:"agent_name"`
	ExecutionID    string         `json:"execution_id"`
	Payload        map[string]any `json:"payload"`
	CreatedAt      clock.Seconds  `json:"created_at"`
	// Transient 表示只推送不保存，用于可以重新查询的状态。
	Transient bool `json:"-"`
}

// Record 是已经编码的事件，保存和推送时不再解析内容。
type Record struct {
	ID             string
	Name           string
	ConversationID string
	RunID          string
	MessageID      string
	Body           json.RawMessage
	CreatedAt      clock.Seconds
}

// FrameKind 是事件流里一帧的类型。
type FrameKind int

// 事件流先发 Reset 和历史，再发 Ready，之后是实时事件。
const (
	FrameEvent FrameKind = iota
	FrameReset
	FrameReady
	FrameCheckpoint
)

// Frame 是推送给前端的一帧。Cursor 用于断线后继续。
type Frame struct {
	Kind   FrameKind
	Cursor string
	Name   string
	Body   json.RawMessage
}
