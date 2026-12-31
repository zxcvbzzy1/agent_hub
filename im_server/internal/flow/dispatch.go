package flow

import (
	"slices"

	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/shared/fault"
)

// 这里是派发子会话和同组会话互相发消息的流程：处理智能体的请求，更新来源会话里的卡片，把结果送回发消息的会话。
// 来源会话和它派发的子会话是一组。
//
// 编号都由请求或任务推导，后台中途失败后可以从头再执行。

// serveDispatch 处理智能体的请求。请求本身有问题时把原因告诉智能体，暂时性错误由后台重试。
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
		result, err = t.messagePeer(c, request)
	case task.DispatchRead:
		result, err = t.readPeer(c, request)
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

// instruct 以主智能体的名义给子会话交代任务，完成后结果会送回来源会话。messageID 相同时只发送一次。
func (f *Flows) instruct(c *domain.Ctx, child *chat.Conversation, messageID, content string) (Started, error) {
	origin, err := f.Conversations.Get(c, c.User.ID, child.OriginID())
	if err != nil {
		return Started{}, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return f.send(c, origin, child, messageID, content, false)
}

// send 把当前任务的消息发给同一组的另一个会话。
func (f *Flows) send(c *domain.Ctx, from, to *chat.Conversation, messageID, content string, notifyOnly bool) (Started, error) {
	if !from.Dispatched() {
		// 启动任务之前先保存卡片，否则任务更新状态时可能找不到它。
		if err := f.Messages.SaveDispatchCard(c, to); err != nil {
			return Started{}, err //nolint:wrapcheck // 错误里已经写明步骤
		}
	}
	return f.deliver(c, f.Messages.PeerDraft(c, from, to, messageID, content, notifyOnly))
}

// checkCapacity 确认可以给会话发消息。来源会话不占子会话的名额；已经在运行时，不会增加同时运行的数量。
func (f *Flows) checkCapacity(c *domain.Ctx, child *chat.Conversation) error {
	if !child.Dispatched() {
		return nil
	}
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

// peer 读取当前会话，以及和它同一组的另一个会话，不能操作其他会话。
func (t *Tracker) peer(c *domain.Ctx, id string) (current, other *chat.Conversation, err error) {
	current, err = t.Conversations.Get(c, c.User.ID, c.Task.Run.ConversationID())
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	other, err = t.Conversations.Get(c, c.User.ID, id)
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return nil, nil, err //nolint:wrapcheck // 同上
	}
	if err != nil || other.GroupID() != current.GroupID() {
		return nil, nil, fault.NotFound("没有这个会话，只能联系来源会话和它派发的子会话: " + id)
	}
	if other.ID() == current.ID() {
		return nil, nil, fault.Invalid("这是当前会话，请填写其他会话的 conversation_id")
	}
	return current, other, nil
}

func (t *Tracker) messagePeer(c *domain.Ctx, request *task.DispatchRequest) (map[string]any, error) {
	current, other, err := t.peer(c, request.ConversationID)
	if err != nil {
		return nil, err
	}
	if err := t.checkReceiver(c, current, other); err != nil {
		return nil, err
	}
	started, err := t.send(c, current, other, request.NewID("message"), request.Message, request.NotifyOnly)
	if err != nil {
		return nil, err
	}
	return map[string]any{"conversation_id": other.ID(), "run_id": started.Run.ID, "queued": started.Queued}, nil
}

// checkReceiver 确认对方现在可以接收消息。
func (t *Tracker) checkReceiver(c *domain.Ctx, current, other *chat.Conversation) error {
	if current.Dispatched() { // 主智能体由用户直接指挥，可以让停止的子会话继续
		stopped, err := t.Tasks.Interrupted(c, other.ID())
		if err != nil {
			return err //nolint:wrapcheck // 错误里已经写明步骤
		}
		if stopped {
			return fault.Conflict("用户停止了对方的任务，暂时不能给它发消息")
		}
	}
	exhausted, err := t.exhausted(c, other)
	if err != nil {
		return err
	}
	if exhausted {
		return fault.Conflict("会话之间已经连续发了很多条消息，请先结束这一轮，等用户发消息后再继续")
	}
	return t.checkCapacity(c, other)
}

func (t *Tracker) exhausted(c *domain.Ctx, receiver *chat.Conversation) (bool, error) {
	group, err := t.Conversations.Group(c, c.User.ID, receiver.GroupID())
	if err != nil {
		return false, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return t.Messages.Exhausted(c, receiver.ID(), group) //nolint:wrapcheck // 同上
}

func (t *Tracker) readPeer(c *domain.Ctx, request *task.DispatchRequest) (map[string]any, error) {
	_, other, err := t.peer(c, request.ConversationID)
	if err != nil {
		return nil, err
	}
	if request.MessageID != "" {
		return t.Messages.FullText(c, other.ID(), request.MessageID, request.Offset) //nolint:wrapcheck // 错误里已经写明步骤
	}
	active, err := t.Tasks.ActiveByConversation(c, c.User.ID)
	if err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	status := "idle"
	if current := active[other.ID()]; current != nil {
		status = displayStatus(current)
	}
	messages, err := t.Messages.Excerpt(c, other.ID(), request.Count)
	if err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	return map[string]any{"conversation_id": other.ID(), "title": other.Title(), "status": status, "messages": messages}, nil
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
	return t.updateCard(c)
}

// updateCard 更新来源会话里的卡片。当前会话不是子会话，或者已经删除时不处理。
func (t *Tracker) updateCard(c *domain.Ctx) error {
	current, err := task.RunOf(c)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	child, err := t.Conversations.Get(c, c.User.ID, current.ConversationID())
	if fault.Is(err, fault.KindNotFound) || err == nil && !child.Dispatched() {
		return nil
	}
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return t.Messages.FollowDispatch(c, child.ID(), current.ID(), displayStatus(current)) //nolint:wrapcheck // 同上
}

// returnResults 在任务结束后，把结果送回发消息来的会话，并唤醒那里的主智能体。
// 用户取消的任务，以及用户自己发起的任务，只更新卡片。
func (t *Tracker) returnResults(c *domain.Ctx) error {
	if err := t.updateCard(c); err != nil || t.Tasks.Cancelled(c) {
		return err
	}
	waiting, err := t.Messages.Askers(c)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	for _, one := range waiting {
		err := t.sendResult(c, one)
		if permanent(err) { // 重试也不会成功，不能因此让任务一直结束不了
			t.Logger.WarnContext(c, "return result to conversation", "conversation_id", one.ConversationID, "error", err)
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *Tracker) sendResult(c *domain.Ctx, to chat.Asker) error {
	from, receiver, err := t.peer(c, to.ConversationID)
	if fault.Is(err, fault.KindNotFound) {
		return nil // 对方刚刚删除，或者来源会话删除以后不再是一组
	}
	if err != nil {
		return err
	}
	current, err := task.RunOf(c)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	view := current.View()
	draft, err := t.Messages.ResultDraft(c, from, to, view.Status, view.Error)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	hold, err := t.shouldHold(c, receiver)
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

// shouldHold 判断结果是不是只保存、不唤醒对方：用户刚停止了那里的任务，或者会话之间已经连续自动执行了很多轮。
// 保存的结果会在那个会话下一次执行时一起交给主智能体。
func (t *Tracker) shouldHold(c *domain.Ctx, receiver *chat.Conversation) (bool, error) {
	stopped, err := t.Tasks.Interrupted(c, receiver.ID())
	if err != nil || stopped {
		return stopped, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return t.exhausted(c, receiver)
}
