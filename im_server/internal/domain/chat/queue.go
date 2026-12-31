package chat

import (
	"context"
	"fmt"
	"strconv"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// 这里是任务进行中发送的消息：先排队，智能体读到后进入对话，任务停止时还没有读到的不再发送。

// 任务进行中发送的消息的状态。
const (
	StatusQueued      = interfaces.MessageQueued
	StatusDelivered   = "delivered"
	StatusUndelivered = "undelivered"
)

const supplementTitle = "【后来补充的消息】"

// waiting 判断消息是不是还没有被智能体读到。
func (m *Message) waiting() bool {
	return m.data.Status == StatusQueued || m.data.Status == StatusUndelivered
}

// Queued 判断消息是不是在排队。
func (m *Message) Queued() bool { return m.data.Status == StatusQueued }

// QueueDraft 让还没有保存的消息直接进入排队状态。runID 是能读到它的任务，为空表示留给下一轮。
func (s *MessageService) QueueDraft(c *domain.Ctx, runID string) error {
	message, err := MessageOf(c)
	if err == nil {
		message.follow(runID, StatusQueued)
	}
	return err
}

// Enqueue 让已经保存的消息排队，已经排在这个任务里时不做任何事。
func (s *MessageService) Enqueue(c *domain.Ctx, runID string) error {
	message, err := MessageOf(c)
	if err != nil || message.Queued() && message.RunID() == runID {
		return err
	}
	to := interfaces.Placement{RunID: runID, Status: StatusQueued}
	if !message.Queued() {
		to.CreatedAt = s.deps.now() // 重新发送的消息排在最后
	}
	return s.move(c, message, to)
}

// GiveUp 把排队的消息标记为没有送达，并去掉它和任务的关系，用户可以重新发送。
func (s *MessageService) GiveUp(c *domain.Ctx) error {
	message, err := MessageOf(c)
	if err != nil || !message.Queued() {
		return err
	}
	return s.move(c, message, interfaces.Placement{Status: StatusUndelivered})
}

// Delivered 处理一条运行事件：智能体读到排队的消息后，把消息放进对话，时间是读到的时间。
func (s *MessageService) Delivered(c *domain.Ctx, e domain.RunEvent) error {
	if e.Name != event.MessageDelivered {
		return nil
	}
	if c.Task.Run == nil {
		return domain.Missing("Task.Run")
	}
	message, err := s.Find(c, TextOf(e.Payload, "message_id"))
	if err != nil || message == nil || message.RunID() != c.Task.Run.ID() {
		return err
	}
	if message.Queued() {
		return s.move(c, message, interfaces.Placement{RunID: message.RunID(), Status: StatusDelivered, CreatedAt: e.CreatedAt})
	}
	if message.data.Status == StatusDelivered {
		s.Announce(c, message, stateID(message)) // 上次可能没来得及通知
	}
	return nil
}

func (s *MessageService) move(c *domain.Ctx, message *Message, to interfaces.Placement) error {
	moved, err := s.deps.Messages.AssignRun(c, message.ID(), message.RunID(), to)
	if err != nil {
		return fmt.Errorf("move message: %w", err)
	}
	if !moved {
		return fault.Conflict("消息已经变化，请刷新聊天")
	}
	message.follow(to.RunID, to.Status)
	if to.CreatedAt != 0 {
		message.data.CreatedAt = to.CreatedAt
	}
	s.Announce(c, message, stateID(message))
	return nil
}

// stateID 由消息现在的状态推导通知的编号，重复通知只保存一次。
func stateID(m *Message) string {
	at := strconv.FormatFloat(float64(m.data.CreatedAt), 'f', -1, 64)
	return ident.Derive(event.MessageCreated, m.ID(), m.RunID(), m.data.Status, at)
}

// Queue 返回会话里排队的消息，按发送的顺序。会话的归属由 flow 检查。
func (s *MessageService) Queue(ctx context.Context, conversationID string) ([]*Message, error) {
	records, err := s.deps.Messages.ListQueued(ctx, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list queued messages: %w", err)
	}
	return s.restoreAll(records), nil
}

// QueuedConversations 返回有消息在排队的会话。
func (s *MessageService) QueuedConversations(ctx context.Context) ([]string, error) {
	ids, err := s.deps.Messages.QueuedConversations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list queued conversations: %w", err)
	}
	return ids, nil
}

// Awaiting 判断这个任务还有没有排队的消息。
func (s *MessageService) Awaiting(c *domain.Ctx) (bool, error) {
	if c.Task.Run == nil {
		return false, domain.Missing("Task.Run")
	}
	queued, err := s.Queue(c, c.Task.Run.ConversationID())
	for _, message := range queued {
		if message.RunID() == c.Task.Run.ID() {
			return true, err
		}
	}
	return false, err
}

// LoadWaiting 读取要撤回的消息，只能是还没有送达的。
func (s *MessageService) LoadWaiting(c *domain.Ctx) error {
	message, err := s.get(c, c.Request.MessageID)
	if err != nil {
		return err
	}
	if _, err := s.deps.owned(c, c.User.ID, message.ConversationID()); err != nil {
		return err
	}
	if !message.waiting() {
		return fault.Conflict("智能体已经读到这条消息，不能撤回")
	}
	if message.Source() == SourceLead || message.Source() == SourceResult {
		return fault.Conflict("这条消息由智能体发送，不能撤回")
	}
	c.Chat.Message = message
	return nil
}

// Withdraw 删除还没有送达的消息，并通知其他打开的页面。
func (s *MessageService) Withdraw(c *domain.Ctx) error {
	message, err := MessageOf(c)
	if err != nil {
		return err
	}
	if err := s.deps.Messages.Delete(c, message.ID()); err != nil {
		return fmt.Errorf("delete message: %w", err)
	}
	c.Emit(event.Event{ID: ident.Derive(event.MessageDeleted, message.ID()), Name: event.MessageDeleted,
		ConversationID: message.ConversationID(), MessageID: message.ID(), Payload: map[string]any{"message_id": message.ID()}})
	return nil
}

// CheckRegenerate 确认可以用这条消息重新生成。任务进行中发送的消息属于别的消息启动的任务。
func (s *MessageService) CheckRegenerate(c *domain.Ctx) error {
	message, err := MessageOf(c)
	if err == nil && (message.Queued() || message.data.Status == StatusDelivered) {
		return fault.Invalid("这条消息是在任务进行中发送的，请重新生成它所在的回复")
	}
	return err
}

// supplements 返回一个任务里已经读到的补充消息，按读到的顺序。
func (s *MessageService) supplements(ctx context.Context, runID string) ([]*Message, error) {
	messages, err := s.ListByRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	kept := messages[:0]
	for _, message := range messages {
		if message.data.Status == StatusDelivered {
			kept = append(kept, message)
		}
	}
	return kept, nil
}

// carry 在重新执行时，把上一次任务读到的补充消息转到新任务。
func (s *MessageService) carry(c *domain.Ctx, previous, runID string) error {
	if previous == "" {
		return nil
	}
	messages, err := s.supplements(c, previous)
	if err != nil {
		return err
	}
	for _, message := range messages {
		if err := s.move(c, message, interfaces.Placement{RunID: runID, Status: StatusDelivered}); err != nil {
			return err
		}
	}
	return nil
}

// arrival 返回消息启动任务时在会话里的时间。排过队的消息移到上一轮回复之后，其他的不变。
func (s *MessageService) arrival(message *Message) clock.Seconds {
	if message.waiting() {
		return s.deps.now()
	}
	return 0
}
