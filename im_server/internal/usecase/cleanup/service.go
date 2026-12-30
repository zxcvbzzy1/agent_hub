// Package cleanup 删除会话和智能体时，清理与它们有关的全部数据。
package cleanup

import (
	"context"
	"fmt"
	"log/slog"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/fault"
)

const batch = 20

// Conversations 读取和删除已经标记的会话。
type Conversations interface {
	GetDeleting(ctx context.Context, id string) (conversation.Conversation, error)
	ListDeleting(ctx context.Context, limit int) ([]conversation.Conversation, error)
	Delete(ctx context.Context, id string) error
	// RemoveAgent 把智能体从用户的会话设置里去掉。
	RemoveAgent(ctx context.Context, ownerID, agentID string) error
}

// Runs 删除会话的任务。
type Runs interface {
	ListByConversation(ctx context.Context, conversationID string, limit int) ([]run.Run, error)
	RequestCancel(ctx context.Context, id string) error
	Delete(ctx context.Context, id string) error
}

// Purger 删除一类会话数据，可以重复调用。
type Purger interface {
	RemoveByConversation(ctx context.Context, conversationID string) error
}

// Remote 删除 agent_flow 里的运行和目录。
type Remote interface {
	DeleteRun(ctx context.Context, runID string) error
	DeleteWorkspace(ctx context.Context, ownerID, workspaceID string) error
}

// Deps 是用例的依赖。Purgers 按顺序执行。
type Deps struct {
	Conversations Conversations
	Runs          Runs
	Remote        Remote
	Purgers       []Purger
	Logger        *slog.Logger
}

// Service 实现级联删除。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

// DeleteConversation 删除已经标记的会话。每一步都可以重复执行，最后才删除会话本身。
func (s *Service) DeleteConversation(ctx context.Context, id string) error {
	item, err := s.deps.Conversations.GetDeleting(ctx, id)
	if fault.Is(err, fault.KindNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get conversation: %w", err)
	}
	if err := s.deleteRuns(ctx, id); err != nil {
		return err
	}
	for _, purger := range s.deps.Purgers {
		if err := purger.RemoveByConversation(ctx, id); err != nil {
			return fmt.Errorf("purge conversation data: %w", err)
		}
	}
	// 用户指定的已有目录不删除，只清理系统创建的目录。
	if managed := item.Workspace.ManagedID; managed != "" {
		if err := s.deps.Remote.DeleteWorkspace(ctx, item.OwnerID, managed); err != nil && !fault.Is(err, fault.KindNotFound) {
			return fmt.Errorf("delete workspace: %w", err)
		}
	}
	if err := s.deps.Conversations.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete conversation: %w", err)
	}
	return nil
}

func (s *Service) deleteRuns(ctx context.Context, conversationID string) error {
	for {
		runs, err := s.deps.Runs.ListByConversation(ctx, conversationID, batch)
		if err != nil {
			return fmt.Errorf("list runs: %w", err)
		}
		if len(runs) == 0 {
			return nil
		}
		for _, item := range runs {
			if item.Status.Active() {
				if err := s.deps.Runs.RequestCancel(ctx, item.ID); err != nil {
					return fmt.Errorf("request cancel: %w", err)
				}
			}
			if err := s.deps.Remote.DeleteRun(ctx, item.ID); err != nil && !fault.Is(err, fault.KindNotFound) {
				return fmt.Errorf("delete remote run: %w", err)
			}
			if err := s.deps.Runs.Delete(ctx, item.ID); err != nil {
				return fmt.Errorf("delete run: %w", err)
			}
		}
	}
}

// ForgetAgent 在智能体删除后，把它从会话设置里去掉。历史消息保留。
func (s *Service) ForgetAgent(ctx context.Context, ownerID, agentID string) error {
	if err := s.deps.Conversations.RemoveAgent(ctx, ownerID, agentID); err != nil {
		return fmt.Errorf("remove agent from conversations: %w", err)
	}
	return nil
}

// Resume 继续之前没有完成的删除。
func (s *Service) Resume(ctx context.Context) error {
	items, err := s.deps.Conversations.ListDeleting(ctx, batch)
	if err != nil {
		return fmt.Errorf("list deleting conversations: %w", err)
	}
	for _, item := range items {
		if err := s.DeleteConversation(ctx, item.ID); err != nil {
			s.deps.Logger.WarnContext(ctx, "delete conversation failed, will retry", "conversation_id", item.ID, "error", err)
		}
	}
	return nil
}
