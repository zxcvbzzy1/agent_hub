package task

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"time"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

// launchPoll 是等待任务启动时的查询间隔。
const launchPoll = 200 * time.Millisecond

// 这里是用户对进行中任务的查看、取消和审批。

// Cancel 取消整个任务，包括主智能体请来的其他智能体。任务已经结束时不做任何修改。
func (s *Service) Cancel(ctx context.Context, userID, id string) (*Run, error) {
	run, err := s.Get(ctx, userID, id)
	if err != nil || !run.Active() {
		return run, err
	}
	// 先记录再通知：任务可能还没有启动，启动后会检查这个标记。
	if err := s.deps.Runs.RequestCancel(ctx, id); err != nil {
		return nil, fmt.Errorf("request cancel: %w", err)
	}
	run.requestCancel()
	err = s.deps.Gateway.CancelRun(ctx, id)
	// 不可用时由跟踪任务的后台在恢复连接后补发。
	if err != nil && !fault.Is(err, fault.KindNotFound) && !fault.Is(err, fault.KindUnavailable) {
		return nil, fmt.Errorf("cancel run: %w", err)
	}
	return run, nil
}

// Events 返回任务的执行过程。agentID 不为空时只返回这个智能体的事件和运行结束事件。
func (s *Service) Events(ctx context.Context, userID, id, agentID string) ([]domain.RunEvent, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	events, err := s.deps.Gateway.ListRunEvents(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list run events: %w", err)
	}
	kept := make([]domain.RunEvent, 0, len(events))
	for _, e := range events {
		if agentID == "" || e.AgentID == agentID || runEvent(e).terminal() {
			kept = append(kept, domain.RunEvent(e))
		}
	}
	return kept, nil
}

// Watch 实时返回任务的执行过程，直接读取 agent_flow，不另外保存。任务还没有启动时先等待。
func (s *Service) Watch(ctx context.Context, userID, id, agentID, cursor string) (iter.Seq2[StreamItem, error], error) {
	run, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return func(yield func(StreamItem, error) bool) {
		for {
			if run.data.Launched && !s.relay(ctx, run, cursor, agentID, yield) {
				return
			}
			if !run.Active() {
				// 没有启动就结束的任务没有执行过程。
				yield(StreamItem{Kind: StreamReady}, nil)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(launchPoll):
			}
			if run, err = s.Get(ctx, userID, id); err != nil {
				yield(StreamItem{}, err)
				return
			}
		}
	}, nil
}

// relay 转发 agent_flow 的事件流。返回 true 表示启动请求还没有送达，要稍后重试：任务在发出请求之前就标记为已启动。
func (s *Service) relay(ctx context.Context, run *Run, cursor, agentID string, yield func(StreamItem, error) bool) (retry bool) {
	received := false
	for item, err := range s.deps.Gateway.WatchRun(ctx, run.ID(), cursor, agentID) {
		if !received && run.Active() && fault.Is(err, fault.KindNotFound) {
			return true
		}
		received = true
		if !yield(item, err) {
			return false
		}
	}
	return false
}

// ContextUsage 返回每个智能体的上下文用量。
func (s *Service) ContextUsage(ctx context.Context, userID, id string) ([]map[string]any, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	items, err := s.deps.Gateway.GetContextUsage(ctx, id)
	if fault.Is(err, fault.KindNotFound) {
		return nil, nil
	}
	return items, wrap("get context usage", err)
}

// ContextSnapshot 返回智能体最近一次发给模型的内容，还没有调用过模型时返回 nil。
func (s *Service) ContextSnapshot(ctx context.Context, userID, id, agentID string) (map[string]any, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	item, err := s.deps.Gateway.GetContextSnapshot(ctx, id, agentID)
	if fault.Is(err, fault.KindNotFound) {
		return nil, nil
	}
	return item, wrap("get context snapshot", err)
}

// Confirmations 返回等待用户处理的审批和提问。
func (s *Service) Confirmations(ctx context.Context, userID, id string) ([]map[string]any, error) {
	run, err := s.Get(ctx, userID, id)
	if err != nil || !run.Active() {
		return nil, err
	}
	items, err := s.deps.Confirmations.ListConfirmations(ctx, id)
	if fault.Is(err, fault.KindNotFound) {
		return nil, nil
	}
	// 派发请求由系统处理，不需要用户确认。
	items = slices.DeleteFunc(items, func(item map[string]any) bool { return item["kind"] == KindConversation })
	return items, wrap("list confirmations", err)
}

// Resolve 允许或拒绝一次工具调用。
func (s *Service) Resolve(ctx context.Context, userID, id, confirmationID string, approved bool, reason string) (map[string]any, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	item, err := s.deps.Confirmations.ResolveConfirmation(ctx, id, confirmationID,
		interfaces.Decision{Approved: approved, Reason: reason})
	return item, wrap("resolve confirmation", err)
}

// Answer 把用户的回答交给 agent_flow。同一个问题只有第一次回答有效，重复提交返回已有的结果。
func (s *Service) Answer(c *domain.Ctx, questionID string, answers []Answer) error {
	run, err := RunOf(c)
	if err != nil {
		return err
	}
	replies := make([]interfaces.QuestionReply, 0, len(answers))
	for _, answer := range answers {
		replies = append(replies, interfaces.QuestionReply(answer))
	}
	item, err := s.deps.Confirmations.AnswerQuestion(c, run.ID(), questionID, replies, inputFiles(c.Asset.Inputs))
	if err != nil {
		return fmt.Errorf("answer question: %w", err)
	}
	c.Task.Item = item
	return nil
}

func inputFiles(files []domain.InputFile) []interfaces.InputFile {
	items := make([]interfaces.InputFile, 0, len(files))
	for _, file := range files {
		items = append(items, interfaces.InputFile(file))
	}
	return items
}
