package chat

import (
	"context"
	"fmt"
	"slices"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// MaxWindow 是一页最多返回的消息数。
const MaxWindow = 200

var actionTypes = []string{"reply", "quote", "copy", "expand", "apply_diff"}

// MessageService 管理消息。
type MessageService struct{ deps Deps }

// NewMessageService 创建消息服务。
func NewMessageService(deps Deps) *MessageService { return &MessageService{deps: deps} }

// MessageOf 取回流程里的消息。
func MessageOf(c *domain.Ctx) (*Message, error) {
	message, ok := c.Chat.Message.(*Message)
	if !ok {
		return nil, domain.Missing("Chat.Message")
	}
	return message, nil
}

func (s *MessageService) restore(record interfaces.MessageRecord) *Message {
	return &Message{data: record, types: s.deps.types()}
}

func (s *MessageService) restoreAll(records []interfaces.MessageRecord) []*Message {
	items := make([]*Message, 0, len(records))
	for _, record := range records {
		items = append(items, s.restore(record))
	}
	return items
}

func (s *MessageService) get(ctx context.Context, id string) (*Message, error) {
	record, err := s.deps.Messages.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}
	return s.restore(record), nil
}

// Draft 检查用户提交的消息。相同的内容已经提交过时，使用已有的消息并结束流程。
func (s *MessageService) Draft(c *domain.Ctx, draft MessageDraft) error {
	message, err := newMessage(s.deps.IDs.NewID(), c.User.ID, draft, s.deps.types(), s.deps.now())
	if err != nil {
		return err
	}
	conversation, err := s.deps.owned(c, c.User.ID, draft.ConversationID)
	if err != nil {
		return err
	}
	c.Chat.Conversation = conversation
	saved, err := s.duplicate(c, message)
	if err != nil {
		return err
	}
	if saved != nil {
		c.Chat.Message = saved
		return domain.ErrDone
	}
	c.Chat.Message, c.Chat.AgentIDs, c.Chat.FileIDs = message, message.Mentions(), message.FileIDs()
	return nil
}

// duplicate 查找之前提交的同一条消息，没有时返回 nil。
func (s *MessageService) duplicate(ctx context.Context, message *Message) (*Message, error) {
	if message.data.ClientID == "" {
		return nil, nil
	}
	record, err := s.deps.Messages.FindByClientID(ctx, message.data.SenderID, message.data.ClientID)
	if fault.Is(err, fault.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find by client id: %w", err)
	}
	saved := s.restore(record)
	if !saved.sameAs(message) {
		return nil, fault.Invalid("此消息已提交，不能更改内容，请刷新聊天")
	}
	return saved, nil
}

// CheckMentions 确认被点名的智能体用户都能使用。
func (s *MessageService) CheckMentions(c *domain.Ctx) error {
	message, err := MessageOf(c)
	if err != nil || len(message.data.Mentions) == 0 {
		return err
	}
	return message.checkMentions(c.Agent.Visible)
}

// Save 保存用户消息。两次相同的提交同时到达时，使用先保存的那一条并结束流程。
func (s *MessageService) Save(c *domain.Ctx) error {
	message, err := MessageOf(c)
	if err != nil {
		return err
	}
	message.fillFiles(c.Asset.Files)
	err = s.deps.Messages.Insert(c, message.data)
	if fault.Is(err, fault.KindConflict) {
		saved, findErr := s.duplicate(c, message)
		if findErr != nil {
			return findErr
		}
		if saved != nil {
			c.Chat.Message = saved
			return domain.ErrDone
		}
	}
	if err != nil {
		return fmt.Errorf("insert message: %w", err)
	}
	return nil
}

// Posted 在消息保存后更新会话的活动时间，并通知前端。
func (s *MessageService) Posted(c *domain.Ctx) error {
	message, err := MessageOf(c)
	if err != nil {
		return err
	}
	if err := s.deps.Conversations.Touch(c, message.ConversationID(), message.data.CreatedAt); err != nil {
		return fmt.Errorf("touch conversation: %w", err)
	}
	s.Announce(c, message, createdID(message))
	return nil
}

// createdID 由消息推导创建事件的编号，重复发布只保存一次。
func createdID(message *Message) string { return ident.Derive(event.MessageCreated, message.ID()) }

// Announce 通知前端显示一条消息。eventID 相同的通知只保存一次。
func (s *MessageService) Announce(c *domain.Ctx, message *Message, eventID string) {
	e := event.Event{ID: eventID, Name: event.MessageCreated, ConversationID: message.ConversationID(),
		RunID: message.RunID(), MessageID: message.ID(), Payload: map[string]any{"message": message.View()}}
	if message.Source() == SourceReply {
		e.AgentID = message.SenderID()
	}
	c.Emit(e)
}

// List 读取一页消息，beforeID 为空时返回最新的一页。附件的状态由 FillFiles 补全。
func (s *MessageService) List(c *domain.Ctx, beforeID string, limit int) ([]*Message, bool, error) {
	if limit <= 0 || limit > MaxWindow {
		limit = MaxWindow
	}
	records, more, err := s.deps.Messages.ListWindow(c, c.Request.ConversationID, beforeID, limit)
	if err != nil {
		return nil, false, fmt.Errorf("list messages: %w", err)
	}
	items := s.restoreAll(records)
	for _, item := range items {
		c.Chat.FileIDs = append(c.Chat.FileIDs, item.FileIDs()...)
	}
	return items, more, nil
}

// FillFiles 用附件的当前状态更新消息，已经删除的附件会标记出来。
func (s *MessageService) FillFiles(c *domain.Ctx, items ...*Message) {
	for _, item := range items {
		item.fillFiles(c.Asset.Files)
	}
}

// Record 保存用户对消息的操作，例如复制和展开。
func (s *MessageService) Record(c *domain.Ctx, kind string, payload map[string]any) (ActionView, error) {
	if !slices.Contains(actionTypes, kind) {
		return ActionView{}, fault.Invalid("不支持的操作类型: " + kind)
	}
	message, err := s.get(c, c.Request.MessageID)
	if err != nil {
		return ActionView{}, err
	}
	if _, err := s.deps.owned(c, c.User.ID, message.ConversationID()); err != nil {
		return ActionView{}, err
	}
	record := interfaces.ActionRecord{ID: s.deps.IDs.NewID(), MessageID: message.ID(), Type: kind, ActorID: c.User.ID,
		Payload: payload, CreatedAt: s.deps.now()}
	if err := s.deps.Messages.InsertAction(c, message.ConversationID(), record); err != nil {
		return ActionView{}, fmt.Errorf("insert action: %w", err)
	}
	view := actionView(record)
	c.Emit(event.Event{Name: event.MessageAction, ConversationID: message.ConversationID(), MessageID: message.ID(),
		Payload: map[string]any{"message_id": message.ID(), "action": view}})
	return view, nil
}

// FindSaved 查询附件用到的消息是否已经保存。
func (s *MessageService) FindSaved(c *domain.Ctx) error {
	c.Chat.Saved = map[string]bool{}
	for _, id := range c.Asset.MessageIDs {
		saved, err := s.deps.Messages.Exists(c, id)
		if err != nil {
			return fmt.Errorf("check message: %w", err)
		}
		c.Chat.Saved[id] = saved
	}
	return nil
}
