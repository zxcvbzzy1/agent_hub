package notify

import (
	"context"
	"encoding/json"
	"iter"
	"log/slog"
	"time"

	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
)

// Store 保存事件，是历史事件的来源。
type Store interface {
	// Insert 保存事件，ID 重复时返回 false。
	Insert(ctx context.Context, record event.Record) (bool, error)
	MarkPushed(ctx context.Context, ids []string) error
	ListUnpushed(ctx context.Context, before clock.Seconds, limit int) ([]event.Record, error)
	ListRecent(ctx context.Context, conversationID string, limit int) ([]event.Record, error)
	DeleteByRun(ctx context.Context, runID string) error
	DeleteByConversation(ctx context.Context, conversationID string) error
}

// Stream 把事件实时推送给订阅者，只保留最近一段。
type Stream interface {
	Append(ctx context.Context, conversationID, name string, body json.RawMessage) error
	// Resume 返回从游标继续的位置；游标失效时 resumed 为 false，position 是当前末尾。
	Resume(ctx context.Context, conversationID, cursor string) (position string, resumed bool, err error)
	Read(ctx context.Context, conversationID, position string) iter.Seq2[event.Frame, error]
	// Reset 清空会话的事件流，订阅者会重新加载历史。
	Reset(ctx context.Context, conversationID string) error
}

// Ownership 确认会话属于当前用户。
type Ownership interface {
	CheckOwner(ctx context.Context, conversationID, userID string) error
}

// Deps 是用例的依赖。
type Deps struct {
	Store  Store
	Stream Stream
	Owners Ownership
	NewID  func() string
	Now    func() time.Time
	Logger *slog.Logger
}
