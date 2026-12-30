// Package task 实现任务的创建、重新生成、查询和启动。
package task

import (
	"context"
	"fmt"

	"agenthub/internal/legacy/domain/agent"
	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

const (
	promptPreview = 200
	listLimit     = 200
	recentLimit   = 20
)

// Service 实现任务用例。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

// Start 为一条用户消息启动任务。mode 为空时使用会话的设置。
// 消息已经有进行中的任务时直接返回那个任务。
func (s *Service) Start(ctx context.Context, userID, conversationID, messageID string, mode run.Mode) (run.Run, error) {
	item, conv, err := s.load(ctx, userID, conversationID, messageID)
	if err != nil {
		return run.Run{}, err
	}
	if item.RunID != "" {
		current, err := s.deps.Runs.Get(ctx, item.RunID)
		if err == nil && current.Status.Active() {
			return current, nil
		}
		if err != nil && !fault.Is(err, fault.KindNotFound) {
			return run.Run{}, fmt.Errorf("get current run: %w", err)
		}
	}
	return s.create(ctx, conv, item, mode)
}

func (s *Service) load(ctx context.Context, userID, conversationID, messageID string) (message.Message, conversation.Conversation, error) {
	conv, err := s.deps.Conversations.FindOwned(ctx, conversationID, userID)
	if err != nil {
		return message.Message{}, conversation.Conversation{}, fmt.Errorf("find conversation: %w", err)
	}
	item, err := s.deps.Messages.Get(ctx, messageID)
	if err == nil && item.ConversationID != conversationID {
		err = fault.NotFound("消息不存在")
	}
	if err != nil {
		return message.Message{}, conversation.Conversation{}, fmt.Errorf("get message: %w", err)
	}
	return item, conv, item.Runnable()
}

func (s *Service) create(ctx context.Context, conv conversation.Conversation, item message.Message, mode run.Mode) (run.Run, error) {
	if mode == "" {
		mode = conv.Mode
	}
	if !mode.Valid() {
		return run.Run{}, fault.Invalid("mode 必须是 react 或 plan")
	}
	agents, err := s.deps.Agents.ListAgents(ctx, conv.OwnerID)
	if err != nil {
		return run.Run{}, fmt.Errorf("list agents: %w", err)
	}
	lineup := agent.SelectLineup(mode, conv.LeadAgentID, conv.MemberAgentIDs, item.Mentions, agents)
	now := clock.From(s.deps.Now())
	task := run.Run{
		ID: s.deps.NewID(), ConversationID: conv.ID, MessageID: item.ID, OwnerID: conv.OwnerID, Mode: mode,
		Prompt: preview(item.Text()), LeadAgentID: lineup.LeadID, AvailableAgents: lineup.Available,
		RequiredAgents: lineup.Required, MemoryWrite: conv.MemoryWrite, Status: run.StatusPending,
		Agents: []run.Card{}, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.deps.Runs.Insert(ctx, task); err != nil {
		return run.Run{}, fmt.Errorf("insert run: %w", err)
	}
	assigned, err := s.deps.Messages.AssignRun(ctx, item.ID, item.RunID, task.ID, message.StatusPending)
	if err != nil {
		return run.Run{}, fmt.Errorf("assign run: %w", err)
	}
	if !assigned {
		return s.useExisting(ctx, task.ID, item.ID)
	}
	if err := s.deps.Events.Publish(ctx, event.Event{
		Name: event.RunCreated, ConversationID: conv.ID, RunID: task.ID, MessageID: item.ID,
		Payload: map[string]any{"message_id": item.ID, "run": task},
	}); err != nil {
		return run.Run{}, fmt.Errorf("publish run: %w", err)
	}
	s.deps.Dispatcher.Dispatch(task.ID)
	return task, nil
}

// useExisting 处理同一条消息被同时启动两次：保留先写入的任务。
func (s *Service) useExisting(ctx context.Context, unusedID, messageID string) (run.Run, error) {
	if err := s.deps.Runs.Delete(ctx, unusedID); err != nil {
		return run.Run{}, fmt.Errorf("delete unused run: %w", err)
	}
	item, err := s.deps.Messages.Get(ctx, messageID)
	if err != nil {
		return run.Run{}, fmt.Errorf("reload message: %w", err)
	}
	current, err := s.deps.Runs.Get(ctx, item.RunID)
	if err != nil {
		return run.Run{}, fmt.Errorf("get winning run: %w", err)
	}
	return current, nil
}

// Regenerate 删除上一次的回复，并用同一条消息重新启动任务。
func (s *Service) Regenerate(ctx context.Context, userID, conversationID, messageID string, mode run.Mode) (run.Run, error) {
	item, conv, err := s.load(ctx, userID, conversationID, messageID)
	if err != nil {
		return run.Run{}, err
	}
	if item.RunID != "" {
		if err := s.discard(ctx, conv, item); err != nil {
			return run.Run{}, err
		}
	}
	return s.create(ctx, conv, item, mode)
}

func (s *Service) discard(ctx context.Context, conv conversation.Conversation, item message.Message) error {
	current, err := s.deps.Runs.Get(ctx, item.RunID)
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return fmt.Errorf("get run: %w", err)
	}
	if err == nil && current.Status.Active() {
		return fault.Conflict("任务还在进行，请先取消")
	}
	replies, err := s.deps.Messages.ListByRun(ctx, item.RunID)
	if err != nil {
		return fmt.Errorf("list replies: %w", err)
	}
	for _, reply := range replies {
		if reply.ID == item.ID {
			continue
		}
		if err := s.deps.Messages.Delete(ctx, reply.ID); err != nil {
			return fmt.Errorf("delete reply: %w", err)
		}
	}
	if err := s.deps.Runner.DeleteRun(ctx, item.RunID); err != nil && !fault.Is(err, fault.KindNotFound) {
		return fmt.Errorf("delete previous run: %w", err)
	}
	if err := s.deps.EventLog.DeleteByRun(ctx, conv.ID, item.RunID); err != nil {
		return fmt.Errorf("delete run events: %w", err)
	}
	if err := s.deps.Runs.Delete(ctx, item.RunID); err != nil {
		return fmt.Errorf("delete run: %w", err)
	}
	return s.deps.Events.Publish(ctx, event.Event{
		Name: event.MessageRegenerated, ConversationID: conv.ID, MessageID: item.ID,
		Payload: map[string]any{"message_id": item.ID, "previous_run_id": item.RunID},
	})
}

// Get 返回自己的任务。
func (s *Service) Get(ctx context.Context, userID, runID string) (run.Run, error) {
	item, err := s.deps.Runs.FindOwned(ctx, runID, userID)
	if err != nil {
		return run.Run{}, fmt.Errorf("find run: %w", err)
	}
	return item, nil
}

// List 返回会话里的任务，新的在前。
func (s *Service) List(ctx context.Context, userID, conversationID string) ([]run.Run, error) {
	if _, err := s.deps.Conversations.FindOwned(ctx, conversationID, userID); err != nil {
		return nil, fmt.Errorf("find conversation: %w", err)
	}
	items, err := s.deps.Runs.ListByConversation(ctx, conversationID, listLimit)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return items, nil
}

// ListActive 返回自己进行中的任务和最近结束的任务。
func (s *Service) ListActive(ctx context.Context, userID string) (active, recent []run.Run, err error) {
	if active, err = s.deps.Runs.ListByOwner(ctx, userID, true, listLimit); err != nil {
		return nil, nil, fmt.Errorf("list active runs: %w", err)
	}
	if recent, err = s.deps.Runs.ListByOwner(ctx, userID, false, recentLimit); err != nil {
		return nil, nil, fmt.Errorf("list recent runs: %w", err)
	}
	return active, recent, nil
}

func preview(text string) string {
	runes := []rune(text)
	if len(runes) > promptPreview {
		return string(runes[:promptPreview]) + "…"
	}
	return text
}
