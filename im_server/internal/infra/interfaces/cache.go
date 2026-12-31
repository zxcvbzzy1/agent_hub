package interfaces

import (
	"context"
	"encoding/json"
	"iter"
)

// FrameKind 是事件流里一帧的类型。
type FrameKind int

// 事件流先发 Reset 和历史，再发 Ready，之后是实时事件。Checkpoint 只更新游标。
const (
	FrameEvent FrameKind = iota
	FrameReset
	FrameReady
	FrameCheckpoint
)

// EventFrame 是推送给前端的一帧。Cursor 用于断线后继续。
type EventFrame struct {
	Kind   FrameKind
	Cursor string
	Name   string
	Body   json.RawMessage
}

// EventStream 把事件实时推送给订阅者，只保留最近一段。
type EventStream interface {
	Append(ctx context.Context, conversationID, name string, body json.RawMessage) error
	// Resume 返回从游标继续的位置；游标失效时 resumed 为 false，position 是当前末尾。
	Resume(ctx context.Context, conversationID, cursor string) (position string, resumed bool, err error)
	Read(ctx context.Context, conversationID, position string) iter.Seq2[EventFrame, error]
	// Reset 清空会话的事件流，订阅者会重新加载历史。
	Reset(ctx context.Context, conversationID string) error
}

// Leases 保证同一项工作同时只有一个进程在做。
type Leases interface {
	// Hold 拿到租约后执行 work，租约被别人占用时返回 false。
	Hold(ctx context.Context, name string, work func(ctx context.Context) error) (bool, error)
}
