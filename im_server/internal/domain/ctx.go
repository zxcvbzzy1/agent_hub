// Package domain 定义流程上下文。各个业务只依赖这里，互相之间不导入。
//
// 一次流程经过哪些步骤由 flow 决定；步骤之间要交换的数据都放在 Ctx 的字段里。
package domain

import (
	"context"
	"errors"
	"fmt"

	"agenthub/internal/shared/event"
)

// ErrDone 表示流程可以提前结束，例如重复提交时直接使用已有的消息。
// 它不是失败，但前面步骤占用的资源会退回。
var ErrDone = errors.New("流程提前结束")

// Ctx 是一次业务流程的上下文。每组字段只由一个业务写入，其他业务只读取。
type Ctx struct {
	context.Context //nolint:containedctx // Ctx 就是一次流程的 context，不会保存到别处

	// User 和 Request 由 flow 在流程开始时写入。
	User    User
	Request Request

	Chat  ChatData
	Task  TaskData
	Asset AssetData
	Agent AgentData

	// Pinned 是固定上下文，由插件追加，启动任务时一起发给智能体。
	Pinned []string
	// Ext 是插件自己的数据，业务不读取。
	Ext Extensions

	events []event.Event
}

// NewCtx 开始一次流程。
func NewCtx(ctx context.Context, userID string, request Request) *Ctx {
	return &Ctx{Context: ctx, User: User{ID: userID}, Request: request}
}

// Emit 记录一条业务事件，由 flow 里的通知步骤保存和推送。
func (c *Ctx) Emit(e event.Event) { c.events = append(c.events, e) }

// TakeEvents 取出还没有发布的事件。
func (c *Ctx) TakeEvents() []event.Event {
	events := c.events
	c.events = nil
	return events
}

// Missing 表示步骤需要的数据还没有写入，说明流程的步骤顺序不对。
func Missing(field string) error { return fmt.Errorf("流程缺少数据: %s", field) }

// Step 是流程里的一步。
type Step struct {
	Name string
	Run  func(c *Ctx) error
	// Undo 在后面的步骤失败，或者流程提前结束时，退回这一步占用的资源。可以为空。
	Undo func(c *Ctx) error
}

// Extensions 保存插件自己的数据，只能通过 Key 读写。
type Extensions struct{ values map[any]any }

// Key 是带类型的键。每次调用 NewKey 得到的键都不同，插件之间不会冲突。
type Key[T any] struct{ id *string }

// NewKey 创建一个键，name 只用于调试。
func NewKey[T any](name string) Key[T] { return Key[T]{id: &name} }

// Set 写入数据。
func (k Key[T]) Set(c *Ctx, value T) {
	if c.Ext.values == nil {
		c.Ext.values = map[any]any{}
	}
	c.Ext.values[k.id] = value
}

// Get 读取数据，没有写入时返回 false。
func (k Key[T]) Get(c *Ctx) (T, bool) {
	value, ok := c.Ext.values[k.id].(T)
	return value, ok
}
