package task

import (
	"context"
	"time"

	"agenthub/internal/legacy/domain/agent"
	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/favorite"
	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/event"
)

// RunRepository 保存任务。查不到时返回 NotFound。
type RunRepository interface {
	Insert(ctx context.Context, r run.Run) error
	Get(ctx context.Context, id string) (run.Run, error)
	FindOwned(ctx context.Context, id, ownerID string) (run.Run, error)
	ListByConversation(ctx context.Context, conversationID string, limit int) ([]run.Run, error)
	ListByOwner(ctx context.Context, ownerID string, active bool, limit int) ([]run.Run, error)
	MarkLaunched(ctx context.Context, id, workspaceID string) error
	Delete(ctx context.Context, id string) error
}

// Conversations 读取自己的会话，并记录自动创建的目录。
type Conversations interface {
	FindOwned(ctx context.Context, id, ownerID string) (conversation.Conversation, error)
	// SetManagedWorkspace 只在还没有目录时写入，返回最终使用的编号。
	SetManagedWorkspace(ctx context.Context, id, workspaceID string) (string, error)
}

// Messages 读取消息，并把消息和任务关联起来。
type Messages interface {
	Get(ctx context.Context, id string) (message.Message, error)
	ListBefore(ctx context.Context, m message.Message, limit int) ([]message.Message, error)
	ListByRun(ctx context.Context, runID string) ([]message.Message, error)
	// AssignRun 只在 run_id 仍是 previous 时修改，返回是否修改。
	AssignRun(ctx context.Context, messageID, previous, runID, status string) (bool, error)
	Delete(ctx context.Context, id string) error
}

// Files 读取附件的摘要和内容。
type Files interface {
	GetMany(ctx context.Context, ids []string) ([]file.File, error)
}

// Uploader 把 agent_flow 还没有的附件传过去。
type Uploader interface {
	Upload(ctx context.Context, ownerID string, files []file.File) error
}

// Favorites 读取会话的收藏。
type Favorites interface {
	List(ctx context.Context, conversationID string) ([]favorite.Favorite, error)
}

// Agents 列出用户能看到的智能体。
type Agents interface {
	ListAgents(ctx context.Context, userID string) ([]agent.Agent, error)
}

// Runner 控制 agent_flow 里的运行。
type Runner interface {
	StartRun(ctx context.Context, request run.StartRequest) error
	DeleteRun(ctx context.Context, runID string) error
}

// Workspaces 创建工作目录。
type Workspaces interface {
	CreateWorkspace(ctx context.Context, ownerID, path string) (string, error)
}

// EventCleaner 删除一条消息的历史事件，并让订阅者重新加载。
type EventCleaner interface {
	DeleteByRun(ctx context.Context, conversationID, runID string) error
}

// Dispatcher 把任务交给后台执行，不等待结果。
type Dispatcher interface{ Dispatch(runID string) }

// Publisher 发布业务事件。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
}

// Deps 是任务用例的依赖。
type Deps struct {
	Runs          RunRepository
	Conversations Conversations
	Messages      Messages
	Agents        Agents
	Runner        Runner
	EventLog      EventCleaner
	Events        Publisher
	Dispatcher    Dispatcher
	NewID         func() string
	Now           func() time.Time
}

// LauncherDeps 是启动器的依赖。
type LauncherDeps struct {
	Runs          RunRepository
	Conversations Conversations
	Messages      Messages
	Files         Files
	Uploader      Uploader
	Favorites     Favorites
	Runner        Runner
	Workspaces    Workspaces
}
