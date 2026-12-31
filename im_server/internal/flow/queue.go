package flow

import (
	"context"
	"errors"
	"time"

	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/shared/fault"
)

// 同一个会话同时只执行一个任务。任务进行中收到的消息先排队，主智能体在下一次调用模型之前读取。
// 任务完成时还没有读到的，自动成为下一轮；任务失败或取消时，标记为没有送达。

const (
	lockWait = 15 * time.Second
	lockPoll = 20 * time.Millisecond
)

// Leases 保证同一项工作同时只有一个在做，被占用时返回 false。
type Leases interface {
	Hold(ctx context.Context, name string, work func(ctx context.Context) error) (bool, error)
}

// exclusive 依次执行会改变会话任务和队列的操作，避免同时启动两个任务。
func (f *Flows) exclusive(ctx context.Context, conversationID string, work func(ctx context.Context) error) error {
	deadline := time.Now().Add(lockWait)
	for {
		held, err := f.Leases.Hold(ctx, "conversation:"+conversationID, work)
		if held || err != nil {
			return err //nolint:wrapcheck // work 的错误里已经写明步骤
		}
		if time.Now().After(deadline) {
			return fault.New(fault.KindUnavailable, "会话正忙，请稍后再试")
		}
		select {
		case <-ctx.Done():
			return ctx.Err() //nolint:wrapcheck // 请求已经取消
		case <-time.After(lockPoll):
		}
	}
}

// advanceQueue 处理会话里排队的消息。每次都检查全部消息，所以中途失败时可以重新执行。
func (f *Flows) advanceQueue(ctx context.Context, conversationID string) error {
	return f.exclusive(ctx, conversationID, func(ctx context.Context) error {
		_, err := f.advance(ctx, conversationID)
		return err
	})
}

// lane 是处理队列时会话的状态。
type lane struct {
	// active 是进行中的任务，没有时为 nil。任务随时可能结束，所以整个处理过程只读取一次，否则后发的消息会插到前面。
	active *task.Run
	// blocked 表示前面有消息还没有交出去，后面的也要等，保持发送的顺序。
	blocked bool
}

// advance 按顺序处理会话里排队的消息，返回处理以后的状态。
func (f *Flows) advance(ctx context.Context, conversationID string) (*lane, error) {
	active, err := f.Tasks.Active(ctx, conversationID)
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	queued, err := f.Messages.Queue(ctx, conversationID)
	if err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	state := &lane{active: active}
	for _, message := range queued {
		if err := f.route(ctx, message, state); err != nil {
			return nil, err
		}
	}
	return state, nil
}

// route 决定一条排队的消息去哪里：交给进行中的任务、启动下一轮，或者标记为没有送达。
func (f *Flows) route(ctx context.Context, message *chat.Message, state *lane) error {
	c := domain.NewCtx(ctx, message.SenderID(), domain.Request{ConversationID: message.ConversationID(), MessageID: message.ID()})
	if err := run(c, step("读取会话", f.Conversations.Load), step("读取消息", f.Messages.Load)); err != nil {
		return err
	}
	if state.active == nil || message.RunID() != state.active.ID() {
		stopped, err := f.Tasks.Stopped(ctx, message.RunID())
		if err != nil {
			return err //nolint:wrapcheck // 错误里已经写明步骤
		}
		if stopped {
			return f.act(c, "标记没有送达", f.Messages.GiveUp)
		}
	}
	if state.active != nil {
		return f.enqueue(c, state)
	}
	if err := run(c, f.launchSteps()...); err != nil {
		return f.refuse(c, err)
	}
	started, err := task.RunOf(c)
	state.active = started
	return err //nolint:wrapcheck // 错误里已经写明缺少的数据
}

// refuse 处理不能启动下一轮的消息。暂时性错误原样返回，以后重试；其他错误标记为没有送达，不影响后面的消息。
func (f *Flows) refuse(c *domain.Ctx, cause error) error {
	if kind := fault.KindOf(cause); kind != fault.KindInvalid && kind != fault.KindNotFound {
		return cause
	}
	f.Logger.WarnContext(c, "queued message cannot start a task", "message_id", c.Request.MessageID, "error", cause)
	return f.act(c, "标记没有送达", f.Messages.GiveUp)
}

// enqueue 让消息排队，并交给能读到它的任务。交不出去时留在队列里，任务启动、重新连接和定时检查时会再试。
func (f *Flows) enqueue(c *domain.Ctx, state *lane) error {
	message, err := chat.MessageOf(c)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	reader := state.active.ReaderID()
	if reader == "" && message.Queued() {
		return nil // 正在取消，等任务结束后再处理
	}
	if err := f.act(c, "加入队列", func(c *domain.Ctx) error { return f.Messages.Enqueue(c, reader) }); err != nil {
		return err
	}
	if reader == "" || state.blocked {
		return nil
	}
	err = run(c,
		step("整理内容", f.Messages.PrepareText),
		step("上传附件", func(c *domain.Ctx) error { return f.Files.Send(c, c.Chat.FileIDs) }),
		step("送出消息", f.Tasks.SendMessage),
	)
	if err != nil {
		state.blocked = true
		f.Logger.InfoContext(c, "queued message not handed over yet", "message_id", c.Request.MessageID, "error", err)
	}
	return nil
}

// WithdrawMessage 撤回还没有送达的消息，返回它的内容，方便用户修改后重新发送。
func (f *Flows) WithdrawMessage(ctx context.Context, userID, messageID string) (chat.MessageView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{MessageID: messageID})
	load := step("读取消息", f.Messages.LoadWaiting)
	if err := run(c, load); err != nil {
		return chat.MessageView{}, err
	}
	err := f.exclusive(ctx, c.Chat.Message.ConversationID(), func(ctx context.Context) error {
		c.Context = ctx
		return run(c,
			load, // 等待期间可能已经读到
			step("撤回消息", f.Tasks.WithdrawMessage),
			step("去掉附件关系", func(c *domain.Ctx) error { return f.Files.Detach(c, messageID) }),
			step("删除消息", f.Messages.Withdraw),
			step("发布事件", f.Events.Publish),
		)
	})
	if err != nil {
		return chat.MessageView{}, err
	}
	return messageView(c)
}

// ResumeQueues 继续处理没有处理完的队列，由后台定时执行。
func (f *Flows) ResumeQueues(ctx context.Context) error {
	ids, err := f.Messages.QueuedConversations(ctx)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	var errs []error
	for _, id := range ids {
		if err := f.advanceQueue(ctx, id); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
