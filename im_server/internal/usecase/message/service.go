// Package message 实现消息的发送、查询和操作记录。
package message

import (
	"context"
	"fmt"
	"slices"

	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// MaxWindow 是一页最多返回的消息数。
const MaxWindow = 200

// Service 实现消息用例。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

// Post 保存用户消息，不启动任务。ClientID 相同的重复提交返回已有的消息。
func (s *Service) Post(ctx context.Context, userID string, draft message.Draft) (message.Message, error) {
	if err := draft.Validate(); err != nil {
		return message.Message{}, err
	}
	if _, err := s.deps.Conversations.FindOwned(ctx, draft.ConversationID, userID); err != nil {
		return message.Message{}, fmt.Errorf("find conversation: %w", err)
	}
	if saved, found, err := s.duplicate(ctx, userID, draft); err != nil || found {
		return saved, err
	}
	if err := s.checkMentions(ctx, userID, draft.Mentions); err != nil {
		return message.Message{}, err
	}
	now := clock.From(s.deps.Now())
	item, err := s.deps.Files.Attach(ctx, userID, message.Message{
		ID: s.deps.NewID(), ConversationID: draft.ConversationID, SenderType: message.SenderUser, SenderID: userID,
		Parts: draft.Parts, Mentions: draft.Mentions, ReplyTo: draft.ReplyTo, QuoteOf: draft.QuoteOf,
		Status: message.StatusSent, ClientID: draft.ClientID, Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return message.Message{}, fmt.Errorf("attach files: %w", err)
	}
	if err := s.deps.Messages.Insert(ctx, item); err != nil {
		if releaseErr := s.deps.Files.Release(context.WithoutCancel(ctx), item.ID); releaseErr != nil {
			return message.Message{}, fmt.Errorf("release files: %w", releaseErr)
		}
		// 两次提交同时到达时，返回先保存的那一条。
		if saved, found, dupErr := s.duplicate(ctx, userID, draft); fault.Is(err, fault.KindConflict) && (found || dupErr != nil) {
			return saved, dupErr
		}
		return message.Message{}, fmt.Errorf("insert message: %w", err)
	}
	s.deps.Files.Commit(ctx, item)
	if err := s.deps.Conversations.Touch(ctx, item.ConversationID, now); err != nil {
		return message.Message{}, fmt.Errorf("touch conversation: %w", err)
	}
	if err := s.deps.Events.Publish(ctx, Created(item)); err != nil {
		return message.Message{}, fmt.Errorf("publish message: %w", err)
	}
	return item, nil
}

// Created 返回消息的创建事件，编号由消息推导，重复发布只保存一次。
func Created(m message.Message) event.Event {
	return event.Event{
		ID: ident.Derive(event.MessageCreated, m.ID), Name: event.MessageCreated, ConversationID: m.ConversationID,
		RunID: m.RunID, MessageID: m.ID, Payload: map[string]any{"message": m},
	}
}

func (s *Service) duplicate(ctx context.Context, userID string, draft message.Draft) (message.Message, bool, error) {
	if draft.ClientID == "" {
		return message.Message{}, false, nil
	}
	saved, err := s.deps.Messages.FindByClientID(ctx, userID, draft.ClientID)
	if fault.Is(err, fault.KindNotFound) {
		return message.Message{}, false, nil
	}
	if err != nil {
		return message.Message{}, false, fmt.Errorf("find by client id: %w", err)
	}
	if !draft.SameAs(saved) {
		return message.Message{}, false, fault.Invalid("此消息已提交，不能更改内容，请刷新聊天")
	}
	return saved, true, nil
}

func (s *Service) checkMentions(ctx context.Context, userID string, mentions []string) error {
	if len(mentions) == 0 {
		return nil
	}
	agents, err := s.deps.Agents.ListAgents(ctx, userID)
	if err != nil {
		return fmt.Errorf("list agents: %w", err)
	}
	visible := make([]string, 0, len(agents))
	for _, item := range agents {
		visible = append(visible, item.ID)
	}
	for _, id := range mentions {
		if !slices.Contains(visible, id) {
			return fault.Invalid("被 @ 的智能体不存在: " + id)
		}
	}
	return nil
}

// List 返回一页消息。beforeID 为空时返回最新的一页。
func (s *Service) List(ctx context.Context, userID, conversationID, beforeID string, limit int) (message.Window, error) {
	if _, err := s.deps.Conversations.FindOwned(ctx, conversationID, userID); err != nil {
		return message.Window{}, fmt.Errorf("find conversation: %w", err)
	}
	if limit <= 0 || limit > MaxWindow {
		limit = MaxWindow
	}
	window, err := s.deps.Messages.ListWindow(ctx, conversationID, beforeID, limit)
	if err != nil {
		return message.Window{}, fmt.Errorf("list messages: %w", err)
	}
	if window.Items, err = s.deps.Files.Hydrate(ctx, window.Items); err != nil {
		return message.Window{}, fmt.Errorf("hydrate files: %w", err)
	}
	return window, nil
}

// Record 保存用户对消息的操作。
func (s *Service) Record(ctx context.Context, userID, messageID, kind string, payload map[string]any) (message.Action, error) {
	if !message.ValidActionType(kind) {
		return message.Action{}, fault.Invalid("不支持的操作类型: " + kind)
	}
	item, err := s.deps.Messages.Get(ctx, messageID)
	if err != nil {
		return message.Action{}, fmt.Errorf("get message: %w", err)
	}
	if _, err := s.deps.Conversations.FindOwned(ctx, item.ConversationID, userID); err != nil {
		return message.Action{}, fmt.Errorf("find conversation: %w", err)
	}
	action := message.Action{ID: s.deps.NewID(), MessageID: messageID, Type: kind, ActorID: userID, Payload: payload,
		CreatedAt: clock.From(s.deps.Now())}
	if err := s.deps.Messages.InsertAction(ctx, item.ConversationID, action); err != nil {
		return message.Action{}, fmt.Errorf("insert action: %w", err)
	}
	return action, s.deps.Events.Publish(ctx, event.Event{
		Name: event.MessageAction, ConversationID: item.ConversationID, MessageID: messageID,
		Payload: map[string]any{"message_id": messageID, "action": action},
	})
}
