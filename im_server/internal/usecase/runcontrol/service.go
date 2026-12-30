// Package runcontrol 实现对进行中任务的查看、取消和审批。
package runcontrol

import (
	"context"
	"fmt"
	"iter"
	"time"

	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/fault"
)

// launchPoll 是等待任务启动时的查询间隔。
const launchPoll = 200 * time.Millisecond

// Runs 读取自己的任务，并记录取消请求。
type Runs interface {
	FindOwned(ctx context.Context, id, ownerID string) (run.Run, error)
	RequestCancel(ctx context.Context, id string) error
}

// Runner 控制 agent_flow 里的运行。
type Runner interface {
	CancelRun(ctx context.Context, runID string) error
	WatchRun(ctx context.Context, runID, cursor, agentID string) iter.Seq2[run.StreamItem, error]
	ListRunEvents(ctx context.Context, runID string) ([]run.Event, error)
}

// Inspector 查询上下文用量和待处理的确认。
type Inspector interface {
	GetContextUsage(ctx context.Context, runID string) ([]map[string]any, error)
	ListConfirmations(ctx context.Context, runID string) ([]map[string]any, error)
	ResolveConfirmation(ctx context.Context, runID, confirmationID string, approved bool, reason string) (map[string]any, error)
}

// Service 实现任务控制。
type Service struct {
	runs      Runs
	runner    Runner
	inspector Inspector
}

// New 创建用例。
func New(runs Runs, runner Runner, inspector Inspector) *Service {
	return &Service{runs: runs, runner: runner, inspector: inspector}
}

func (s *Service) owned(ctx context.Context, userID, runID string) (run.Run, error) {
	task, err := s.runs.FindOwned(ctx, runID, userID)
	if err != nil {
		return run.Run{}, fmt.Errorf("find run: %w", err)
	}
	return task, nil
}

// Cancel 取消整个任务，包括主智能体请来的其他智能体。任务已经结束时不做任何修改。
func (s *Service) Cancel(ctx context.Context, userID, runID string) (run.Run, error) {
	task, err := s.owned(ctx, userID, runID)
	if err != nil || !task.Status.Active() {
		return task, err
	}
	// 先记录再通知：任务可能还没有启动，启动后会检查这个标记。
	if err := s.runs.RequestCancel(ctx, runID); err != nil {
		return run.Run{}, fmt.Errorf("request cancel: %w", err)
	}
	task.CancelRequested = true
	err = s.runner.CancelRun(ctx, runID)
	// 不可用时由跟踪任务的后台在恢复连接后补发。
	if err != nil && !fault.Is(err, fault.KindNotFound) && !fault.Is(err, fault.KindUnavailable) {
		return run.Run{}, fmt.Errorf("cancel run: %w", err)
	}
	return task, nil
}

// Events 返回任务的执行过程。agentID 不为空时只返回这个智能体的事件和运行结束事件。
func (s *Service) Events(ctx context.Context, userID, runID, agentID string) ([]run.Event, error) {
	if _, err := s.owned(ctx, userID, runID); err != nil {
		return nil, err
	}
	events, err := s.runner.ListRunEvents(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("list run events: %w", err)
	}
	if agentID == "" {
		return events, nil
	}
	kept := make([]run.Event, 0, len(events))
	for _, e := range events {
		if e.AgentID == agentID || e.Terminal() {
			kept = append(kept, e)
		}
	}
	return kept, nil
}

// Watch 实时返回任务的执行过程，直接读取 agent_flow，不另外保存。任务还没有启动时先等待。
func (s *Service) Watch(ctx context.Context, userID, runID, agentID, cursor string) (iter.Seq2[run.StreamItem, error], error) {
	task, err := s.owned(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	return func(yield func(run.StreamItem, error) bool) {
		for !task.Launched && task.Status.Active() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(launchPoll):
			}
			if task, err = s.owned(ctx, userID, runID); err != nil {
				yield(run.StreamItem{}, err)
				return
			}
		}
		if !task.Launched {
			// 没有启动就结束的任务没有执行过程。
			yield(run.StreamItem{Kind: run.StreamReady}, nil)
			return
		}
		s.runner.WatchRun(ctx, runID, cursor, agentID)(yield)
	}, nil
}

// ContextUsage 返回每个智能体的上下文用量。
func (s *Service) ContextUsage(ctx context.Context, userID, runID string) ([]map[string]any, error) {
	if _, err := s.owned(ctx, userID, runID); err != nil {
		return nil, err
	}
	items, err := s.inspector.GetContextUsage(ctx, runID)
	if fault.Is(err, fault.KindNotFound) {
		return nil, nil
	}
	return items, err
}

// Confirmations 返回等待用户处理的审批和提问。
func (s *Service) Confirmations(ctx context.Context, userID, runID string) ([]map[string]any, error) {
	task, err := s.owned(ctx, userID, runID)
	if err != nil || !task.Status.Active() {
		return nil, err
	}
	items, err := s.inspector.ListConfirmations(ctx, runID)
	if fault.Is(err, fault.KindNotFound) {
		return nil, nil
	}
	return items, err
}

// Resolve 允许或拒绝一次工具调用。
func (s *Service) Resolve(ctx context.Context, userID, runID, confirmationID string, approved bool, reason string) (map[string]any, error) {
	if _, err := s.owned(ctx, userID, runID); err != nil {
		return nil, err
	}
	item, err := s.inspector.ResolveConfirmation(ctx, runID, confirmationID, approved, reason)
	if err != nil {
		return nil, fmt.Errorf("resolve confirmation: %w", err)
	}
	return item, nil
}
