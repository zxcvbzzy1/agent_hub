package question

import (
	"context"
	"time"

	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/event"
)

// Messages 保存提问卡片和用户的回答。
type Messages interface {
	Get(ctx context.Context, id string) (message.Message, error)
	Insert(ctx context.Context, m message.Message) error
	SetMetadata(ctx context.Context, id string, metadata map[string]any) error
	ListByRun(ctx context.Context, runID string) ([]message.Message, error)
}

// Runs 读取自己的任务。
type Runs interface {
	FindOwned(ctx context.Context, id, ownerID string) (run.Run, error)
}

// Runner 把回答交给 agent_flow。
type Runner interface {
	AnswerQuestion(ctx context.Context, runID, questionID string, answers []run.Answer, files []run.InputFile) (map[string]any, error)
}

// Files 读取附件，并关联到消息。
type Files interface {
	GetMany(ctx context.Context, ids []string) ([]file.File, error)
}

// Attachments 管理消息里的文件。
type Attachments interface {
	Attach(ctx context.Context, userID string, m message.Message) (message.Message, error)
	Commit(ctx context.Context, m message.Message)
	Hydrate(ctx context.Context, items []message.Message) ([]message.Message, error)
}

// Uploader 把附件传给 agent_flow。
type Uploader interface {
	Upload(ctx context.Context, ownerID string, files []file.File) error
}

// Publisher 发布业务事件。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
}

// Deps 是用例的依赖。
type Deps struct {
	Messages    Messages
	Runs        Runs
	Runner      Runner
	Files       Files
	Attachments Attachments
	Uploader    Uploader
	Events      Publisher
	Now         func() time.Time
}
