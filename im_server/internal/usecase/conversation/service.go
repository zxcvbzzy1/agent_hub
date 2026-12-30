// Package conversation 实现会话的管理。
package conversation

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

// Service 实现会话用例。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) now() clock.Seconds { return clock.From(s.deps.Now()) }

// Create 新建会话，可以不指定智能体。
func (s *Service) Create(ctx context.Context, userID string, draft conversation.Draft) (conversation.Conversation, error) {
	title, err := conversation.CleanTitle(draft.Title)
	if err != nil {
		return conversation.Conversation{}, err
	}
	now := s.now()
	item := conversation.Conversation{ID: s.deps.NewID(), Title: title, OwnerID: userID, LeadAgentID: draft.LeadAgentID,
		MemberAgentIDs: draft.MemberAgentIDs, Mode: draft.Mode, AvatarURL: draft.AvatarURL,
		CreatedAt: now, UpdatedAt: now}
	if draft.CopyFrom != "" {
		if err := s.copySettings(ctx, userID, draft.CopyFrom, &item); err != nil {
			return conversation.Conversation{}, err
		}
	}
	if draft.MemoryWrite != nil {
		item.MemoryWrite = *draft.MemoryWrite
	}
	if item.MemberAgentIDs == nil {
		item.MemberAgentIDs = []string{}
	}
	if item.Mode == "" {
		item.Mode = run.ModeReact
	}
	if !item.Mode.Valid() {
		return conversation.Conversation{}, fault.Invalid("mode 必须是 react 或 plan")
	}
	if err := s.checkAgents(ctx, userID, item); err != nil {
		return conversation.Conversation{}, err
	}
	if path := strings.TrimSpace(draft.WorkspacePath); path != "" {
		if err := s.useDirectory(ctx, userID, path, &item.Workspace); err != nil {
			return conversation.Conversation{}, err
		}
	}
	if err := s.deps.Conversations.Insert(ctx, item); err != nil {
		return conversation.Conversation{}, fmt.Errorf("insert conversation: %w", err)
	}
	if draft.CopyFrom != "" {
		if err := s.copyFavorites(ctx, draft.CopyFrom, item); err != nil {
			return conversation.Conversation{}, err
		}
	}
	return item, s.publish(ctx, event.ConversationCreated, item)
}

// copySettings 复制成员、模式和目录。自动创建的目录属于原来的会话，不会共用。
func (s *Service) copySettings(ctx context.Context, userID, sourceID string, into *conversation.Conversation) error {
	source, err := s.deps.Conversations.FindOwned(ctx, sourceID, userID)
	if err != nil {
		return fmt.Errorf("find source conversation: %w", err)
	}
	if into.LeadAgentID == "" {
		into.LeadAgentID = source.LeadAgentID
	}
	if into.MemberAgentIDs == nil {
		into.MemberAgentIDs = source.MemberAgentIDs
	}
	if into.Mode == "" {
		into.Mode = source.Mode
	}
	into.MemoryWrite = source.MemoryWrite
	into.Workspace.Path, into.Workspace.CustomID = source.Workspace.Path, source.Workspace.CustomID
	return nil
}

func (s *Service) copyFavorites(ctx context.Context, sourceID string, into conversation.Conversation) error {
	items, err := s.deps.Favorites.List(ctx, sourceID)
	if err != nil {
		return fmt.Errorf("list favorites: %w", err)
	}
	for _, item := range items {
		item.ID, item.ConversationID, item.SourceMessageID = s.deps.NewID(), into.ID, ""
		if err := s.deps.Favorites.Insert(ctx, item); err != nil {
			return fmt.Errorf("copy favorite: %w", err)
		}
	}
	return nil
}

func (s *Service) checkAgents(ctx context.Context, userID string, item conversation.Conversation) error {
	ids := slices.Clone(item.MemberAgentIDs)
	if item.LeadAgentID != "" {
		ids = append(ids, item.LeadAgentID)
	}
	if len(ids) == 0 {
		return nil
	}
	agents, err := s.deps.Agents.ListAgents(ctx, userID)
	if err != nil {
		return fmt.Errorf("list agents: %w", err)
	}
	visible := map[string]bool{}
	for _, one := range agents {
		visible[one.ID] = true
	}
	for _, id := range ids {
		if !visible[id] {
			return fault.NotFound("智能体不存在: " + id)
		}
	}
	return nil
}

func (s *Service) useDirectory(ctx context.Context, userID, path string, into *conversation.Workspace) error {
	id, err := s.deps.Workspaces.CreateWorkspace(ctx, userID, path)
	if err != nil {
		return fmt.Errorf("register directory: %w", err)
	}
	into.Path, into.CustomID = path, id
	return nil
}

// Get 返回自己的会话。
func (s *Service) Get(ctx context.Context, userID, id string) (conversation.Conversation, error) {
	item, err := s.deps.Conversations.FindOwned(ctx, id, userID)
	if err != nil {
		return conversation.Conversation{}, fmt.Errorf("find conversation: %w", err)
	}
	return item, nil
}

// List 返回自己的全部会话，置顶的在前，其余按最近活动排序。
func (s *Service) List(ctx context.Context, userID string) ([]conversation.Summary, error) {
	items, err := s.deps.Conversations.ListOwned(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	counts, latest, err := s.stats(ctx, items)
	if err != nil {
		return nil, err
	}
	result := make([]conversation.Summary, 0, len(items))
	for _, item := range items {
		summary := conversation.Summary{Conversation: item, MessageCount: counts[item.ID]}
		if last, ok := latest[item.ID]; ok {
			summary.LastMessage = &last
		}
		result = append(result, summary)
	}
	return result, nil
}

// Activity 返回各个会话的消息数，用来计算未读。
func (s *Service) Activity(ctx context.Context, userID string) ([]conversation.Activity, error) {
	items, err := s.deps.Conversations.ListOwned(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	counts, latest, err := s.stats(ctx, items)
	if err != nil {
		return nil, err
	}
	result := make([]conversation.Activity, 0, len(items))
	for _, item := range items {
		result = append(result, conversation.Activity{ConversationID: item.ID, MessageCount: counts[item.ID],
			LastMessageAt: latest[item.ID].CreatedAt, UpdatedAt: item.UpdatedAt})
	}
	return result, nil
}

func (s *Service) stats(ctx context.Context, items []conversation.Conversation) (map[string]int, map[string]message.Message, error) {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	counts, err := s.deps.Messages.Counts(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("count messages: %w", err)
	}
	latest, err := s.deps.Messages.Latest(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("latest messages: %w", err)
	}
	return counts, latest, nil
}

// Update 修改会话。工作目录为空字符串时恢复成系统自动创建的目录。
func (s *Service) Update(ctx context.Context, userID, id string, changes conversation.Changes) (conversation.Conversation, error) {
	current, err := s.Get(ctx, userID, id)
	if err != nil {
		return conversation.Conversation{}, err
	}
	item, err := current.Apply(changes, s.now())
	if err != nil {
		return conversation.Conversation{}, err
	}
	if changes.LeadAgentID != nil || changes.MemberAgentIDs != nil {
		if err := s.checkAgents(ctx, userID, item); err != nil {
			return conversation.Conversation{}, err
		}
	}
	if changes.WorkspacePath != nil {
		if err := s.changeDirectory(ctx, userID, strings.TrimSpace(*changes.WorkspacePath), &item); err != nil {
			return conversation.Conversation{}, err
		}
	}
	if err := s.deps.Conversations.Update(ctx, item); err != nil {
		return conversation.Conversation{}, fmt.Errorf("update conversation: %w", err)
	}
	return item, s.publish(ctx, event.ConversationUpdated, item)
}

func (s *Service) changeDirectory(ctx context.Context, userID, path string, item *conversation.Conversation) error {
	if path == item.Workspace.Path {
		return nil
	}
	if path == "" {
		item.Workspace.Path, item.Workspace.CustomID = "", ""
	} else if err := s.useDirectory(ctx, userID, path, &item.Workspace); err != nil {
		return err
	}
	if err := s.deps.Conversations.SetDirectory(ctx, item.ID, item.Workspace.Path, item.Workspace.CustomID); err != nil {
		return fmt.Errorf("set directory: %w", err)
	}
	return nil
}

// Delete 删除会话和它的全部数据。中途失败时会话已经不可见，由后台继续清理。
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return err
	}
	if err := s.deps.Conversations.MarkDeleting(ctx, id); err != nil {
		return fmt.Errorf("mark conversation deleting: %w", err)
	}
	return s.deps.Cleaner.DeleteConversation(ctx, id)
}

func (s *Service) publish(ctx context.Context, name string, item conversation.Conversation) error {
	return s.deps.Events.Publish(ctx, event.Event{
		Name: name, ConversationID: item.ID, Payload: map[string]any{"conversation": item},
	})
}
