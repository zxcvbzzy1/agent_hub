package projection

import (
	"context"
	"iter"
	"log/slog"
	"time"

	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
)

// RunRepository 保存任务的进度。
type RunRepository interface {
	Get(ctx context.Context, id string) (run.Run, error)
	// SaveProgress 保存状态、卡片和游标，不修改取消标记。
	SaveProgress(ctx context.Context, r run.Run) error
}

// Launcher 启动还没有开始的运行。
type Launcher interface {
	Launch(ctx context.Context, r run.Run) error
}

// Runner 观察 agent_flow 里的运行。
type Runner interface {
	WatchRun(ctx context.Context, runID, cursor, agentID string) iter.Seq2[run.StreamItem, error]
	GetRun(ctx context.Context, runID string) (run.Snapshot, error)
	CancelRun(ctx context.Context, runID string) error
	ListRunEvents(ctx context.Context, runID string) ([]run.Event, error)
}

// Messages 保存智能体的回复，并更新用户消息的状态。
type Messages interface {
	Get(ctx context.Context, id string) (message.Message, error)
	Insert(ctx context.Context, m message.Message) error
	// SetRunStatus 只在消息仍属于这个任务时修改。
	SetRunStatus(ctx context.Context, messageID, runID, status string) error
}

// Conversations 更新会话的最近活动时间。
type Conversations interface {
	Touch(ctx context.Context, id string, at clock.Seconds) error
}

// Questions 把智能体的提问和回答保存成消息。
type Questions interface {
	Sync(ctx context.Context, r run.Run, item map[string]any) error
	Close(ctx context.Context, r run.Run) error
}

// Publisher 发布业务事件。Broadcast 只推送，不保存。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
	Broadcast(ctx context.Context, e event.Event)
}

// Deps 是用例的依赖。
type Deps struct {
	Runs          RunRepository
	Launcher      Launcher
	Runner        Runner
	Messages      Messages
	Conversations Conversations
	Questions     Questions
	Events        Publisher
	Now           func() time.Time
	Logger        *slog.Logger
	// LaunchWindow 是 agent_flow 不可用时，任务最多等待多久。
	LaunchWindow time.Duration
}
