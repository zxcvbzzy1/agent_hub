package flow

import (
	"slices"

	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/shared/fault"
)

// 这里是主智能体派发子会话的流程：处理派发请求，更新来源会话里的卡片，把结果送回来源会话。
//
// 编号都由请求或任务推导，后台中途失败后可以从头再执行。

// serveDispatch 处理智能体的派发请求。请求本身有问题时把原因告诉智能体，暂时性错误由后台重试。
func (t *Tracker) serveDispatch(c *domain.Ctx) error {
	request, err := t.Tasks.DispatchRequest(c)
	if err != nil || request == nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	var result map[string]any
	switch request.Operation {
	case task.DispatchCreate:
		result, err = t.createChild(c, request)
	case task.DispatchSend:
		result, err = t.messageChild(c, request)
	case task.DispatchRead:
		result, err = t.readChild(c, request)
	default:
		err = fault.Invalid("不支持的操作: " + request.Operation)
	}
	if permanent(err) {
		return t.Tasks.RefuseDispatch(c, request, err) //nolint:wrapcheck // 错误里已经写明步骤
	}
	if err != nil {
		return err
	}
	return t.Tasks.ReplyDispatch(c, request, result) //nolint:wrapcheck // 同上
}

// permanent 判断错误是不是由请求的内容引起的，重试没有用。
func permanent(err error) bool {
	return err != nil && slices.Contains([]fault.Kind{fault.KindInvalid, fault.KindNotFound, fault.KindConflict, fault.KindGone,
		fault.KindTooLarge}, fault.KindOf(err))
}

func (t *Tracker) createChild(c *domain.Ctx, request *task.DispatchRequest) (map[string]any, error) {
	originID, id := c.Task.Run.ConversationID(), request.NewID("conversation")
	child, err := t.Conversations.Get(c, c.User.ID, id)
	if fault.Is(err, fault.KindNotFound) {
		if err := t.checkRunning(c, originID); err != nil {
			return nil, err
		}
		if _, err = t.CreateConversation(c, c.User.ID, chat.ConversationDraft{ID: id, Title: request.Title,
			LeadAgentID: request.LeadAgentID, Mode: request.Mode, DispatchedBy: originID}); err != nil {
			return nil, err
		}
		child, err = t.Conversations.Get(c, c.User.ID, id)
	}
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	if err := t.Tasks.CopyPermissions(c, originID, id); err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	started, err := t.instruct(c, child, request.NewID("message"), request.Message)
	if err != nil {
		return nil, err
	}
	return map[string]any{"conversation_id": id, "title": child.Title(), "run_id": started.Run.ID}, nil
}

// instruct 以主智能体的名义给子会话发消息，完成后结果会送回来源会话。messageID 相同时只发送一次。
func (f *Flows) instruct(c *domain.Ctx, child *chat.Conversation, messageID, content string) (Started, error) {
	// 启动任务之前先保存卡片，否则任务更新状态时可能找不到它。
	if err := f.Messages.SaveDispatchCard(c, child); err != nil {
		return Started{}, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return f.deliver(c, chat.MessageDraft{ConversationID: child.ID(), Parts: []chat.Part{{Type: chat.PartText, Text: content}},
		ClientID: messageID, Source: chat.SourceLead, Extra: map[string]any{"origin_conversation_id": child.OriginID()}})
}

// checkCapacity 确认可以给子会话发消息。它已经在运行时，不会增加同时运行的数量。
func (f *Flows) checkCapacity(c *domain.Ctx, child *chat.Conversation) error {
	active, err := f.Tasks.Active(c, child.ID())
	if err != nil || active != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return f.checkRunning(c, child.OriginID())
}

// checkRunning 限制同时运行的子会话数量。
func (f *Flows) checkRunning(c *domain.Ctx, originID string) error {
	children, err := f.Conversations.Children(c, c.User.ID, originID)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	active, err := f.Tasks.ActiveByConversation(c, c.User.ID)
	if err != nil {
		return err //nolint:wrapcheck // 同上
	}
	running := 0
	for _, child := range children {
		if active[child.ID()] != nil {
			running++
		}
	}
	if running >= task.MaxRunningChildren {
		return fault.Conflict("同时运行的子会话不能超过 5 个，请等其中一个完成后再试")
	}
	return nil
}

// child 读取当前会话派发的子会话，不能操作其他会话。
func (t *Tracker) child(c *domain.Ctx, id string) (*chat.Conversation, error) {
	child, err := t.Conversations.Get(c, c.User.ID, id)
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	if err != nil || !child.Dispatched() || child.OriginID() != c.Task.Run.ConversationID() {
		return nil, fault.NotFound("没有这个子会话，只能操作当前会话派发的子会话: " + id)
	}
	return child, nil
}

func (t *Tracker) messageChild(c *domain.Ctx, request *task.DispatchRequest) (map[string]any, error) {
	child, err := t.child(c, request.ConversationID)
	if err != nil {
		return nil, err
	}
	if err := t.checkCapacity(c, child); err != nil {
		return nil, err
	}
	started, err := t.instruct(c, child, request.NewID("message"), request.Message)
	if err != nil {
		return nil, err
	}
	return map[string]any{"conversation_id": child.ID(), "run_id": started.Run.ID, "queued": started.Queued}, nil
}

func (t *Tracker) readChild(c *domain.Ctx, request *task.DispatchRequest) (map[string]any, error) {
	child, err := t.child(c, request.ConversationID)
	if err != nil {
		return nil, err
	}
	if request.MessageID != "" {
		return t.Messages.FullText(c, child.ID(), request.MessageID, request.Offset) //nolint:wrapcheck // 错误里已经写明步骤
	}
	active, err := t.Tasks.ActiveByConversation(c, c.User.ID)
	if err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	status := "idle"
	if current := active[child.ID()]; current != nil {
		status = displayStatus(current)
	}
	messages, err := t.Messages.Excerpt(c, child.ID(), request.Count)
	if err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	return map[string]any{"conversation_id": child.ID(), "title": child.Title(), "status": status, "messages": messages}, nil
}

func displayStatus(current *task.Run) string {
	if current.Waiting() {
		return chat.CardWaiting
	}
	return current.Status()
}

// deliver 发送消息并启动任务，会话里有任务在进行时排队。重试时使用已有的消息。
func (f *Flows) deliver(c *domain.Ctx, draft chat.MessageDraft) (Started, error) {
	return f.StartTask(c, c.User.ID, Start{ConversationID: draft.ConversationID, Draft: draft})
}

// followDispatch 在子会话的状态变化后，更新来源会话里的卡片。
func (t *Tracker) followDispatch(c *domain.Ctx) error {
	if !t.Tasks.StatusVisible(c) {
		return nil
	}
	_, err := t.updateCard(c)
	return err
}

// updateCard 更新来源会话里的卡片。当前会话不是子会话，或者已经删除时返回 nil。
func (t *Tracker) updateCard(c *domain.Ctx) (*chat.Conversation, error) {
	current, err := task.RunOf(c)
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	child, err := t.Conversations.Get(c, c.User.ID, current.ConversationID())
	if fault.Is(err, fault.KindNotFound) || err == nil && !child.Dispatched() {
		return nil, nil
	}
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return child, t.Messages.FollowDispatch(c, child.ID(), current.ID(), displayStatus(current)) //nolint:wrapcheck // 同上
}

// returnResult 在子会话的任务结束后，把结果送回来源会话，并唤醒主智能体。
// 用户取消的任务，以及用户自己在子会话里发起的任务，只更新卡片。
func (t *Tracker) returnResult(c *domain.Ctx) error {
	child, err := t.updateCard(c)
	if err != nil || child == nil || t.Tasks.Cancelled(c) {
		return err
	}
	asked, err := t.Messages.AskedByLead(c)
	if err != nil || !asked {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	if _, err := t.Conversations.Get(c, c.User.ID, child.OriginID()); err != nil {
		if fault.Is(err, fault.KindNotFound) {
			return nil // 来源会话刚刚删除
		}
		return err //nolint:wrapcheck // 同上
	}
	err = t.sendResult(c, child)
	if permanent(err) { // 重试也不会成功，不能因此让子会话的任务一直结束不了
		t.Logger.WarnContext(c, "return result to origin conversation", "conversation_id", child.ID(), "error", err)
		return nil
	}
	return err
}

func (t *Tracker) sendResult(c *domain.Ctx, child *chat.Conversation) error {
	current, err := task.RunOf(c)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	view := current.View()
	draft, err := t.Messages.ResultDraft(c, child, view.Status, view.Error)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	hold, err := t.shouldHold(c, child.OriginID())
	if err != nil {
		return err
	}
	if hold {
		_, err = t.PostMessage(c, c.User.ID, draft)
	} else {
		_, err = t.deliver(c, draft)
	}
	return err
}

// shouldHold 判断结果是不是只保存、不唤醒主智能体：用户刚停止了来源会话的任务，或者已经连续自动执行了很多轮。
// 保存的结果会在用户下一次发消息时一起交给主智能体。
func (t *Tracker) shouldHold(c *domain.Ctx, originID string) (bool, error) {
	stopped, err := t.Tasks.Interrupted(c, originID)
	if err != nil || stopped {
		return stopped, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return t.Messages.ResultsExhausted(c, originID) //nolint:wrapcheck // 同上
}
