package conversation

import (
	"context"
	"time"

	"agenthub/internal/legacy/domain/agent"
	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/favorite"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/shared/event"
)

// Repository 保存会话。查不到时返回 NotFound。
type Repository interface {
	Insert(ctx context.Context, c conversation.Conversation) error
	FindOwned(ctx context.Context, id, ownerID string) (conversation.Conversation, error)
	ListOwned(ctx context.Context, ownerID string) ([]conversation.Conversation, error)
	// Update 保存用户可以修改的设置，不包括工作目录和活动时间。
	Update(ctx context.Context, c conversation.Conversation) error
	SetDirectory(ctx context.Context, id, path, workspaceID string) error
	MarkDeleting(ctx context.Context, id string) error
}

// MessageStats 查询各个会话的消息数和最后一条消息。
type MessageStats interface {
	Counts(ctx context.Context, conversationIDs []string) (map[string]int, error)
	Latest(ctx context.Context, conversationIDs []string) (map[string]message.Message, error)
}

// Favorites 用于从已有会话复制收藏。
type Favorites interface {
	List(ctx context.Context, conversationID string) ([]favorite.Favorite, error)
	Insert(ctx context.Context, f favorite.Favorite) error
}

// Agents 列出用户能看到的智能体。
type Agents interface {
	ListAgents(ctx context.Context, userID string) ([]agent.Agent, error)
}

// Workspaces 登记 agent_flow 所在机器上的已有目录。
type Workspaces interface {
	CreateWorkspace(ctx context.Context, ownerID, path string) (string, error)
}

// Cleaner 删除会话的全部数据。
type Cleaner interface {
	DeleteConversation(ctx context.Context, conversationID string) error
}

// Publisher 发布业务事件。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
}

// Deps 是用例的依赖。
type Deps struct {
	Conversations Repository
	Messages      MessageStats
	Favorites     Favorites
	Agents        Agents
	Workspaces    Workspaces
	Cleaner       Cleaner
	Events        Publisher
	NewID         func() string
	Now           func() time.Time
}
