package message

import (
	"context"
	"time"

	"agenthub/internal/legacy/domain/agent"
	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
)

// Repository 保存消息。查不到时返回 NotFound。
type Repository interface {
	// Insert 保存消息。ID 或 ClientID 重复时返回 Conflict。
	Insert(ctx context.Context, m message.Message) error
	Get(ctx context.Context, id string) (message.Message, error)
	FindByClientID(ctx context.Context, senderID, clientID string) (message.Message, error)
	ListWindow(ctx context.Context, conversationID, beforeID string, limit int) (message.Window, error)
	InsertAction(ctx context.Context, conversationID string, a message.Action) error
}

// Conversations 读取自己的会话，并更新最近活动时间。
type Conversations interface {
	FindOwned(ctx context.Context, id, ownerID string) (conversation.Conversation, error)
	Touch(ctx context.Context, id string, at clock.Seconds) error
}

// Attachments 管理消息里的文件。
type Attachments interface {
	Attach(ctx context.Context, userID string, m message.Message) (message.Message, error)
	Commit(ctx context.Context, m message.Message)
	Release(ctx context.Context, messageID string) error
	Hydrate(ctx context.Context, items []message.Message) ([]message.Message, error)
}

// Agents 列出用户能看到的智能体。
type Agents interface {
	ListAgents(ctx context.Context, userID string) ([]agent.Agent, error)
}

// Publisher 发布业务事件。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
}

// Deps 是用例的依赖。
type Deps struct {
	Messages      Repository
	Conversations Conversations
	Files         Attachments
	Agents        Agents
	Events        Publisher
	NewID         func() string
	Now           func() time.Time
}
