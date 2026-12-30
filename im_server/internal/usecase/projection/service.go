// Package projection 跟踪一次运行，把运行事件变成会话里的消息、状态和业务事件。
package projection

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

const (
	saveInterval  = time.Second
	emptyReply    = "已完成"
	cancelMessage = "用户中断"
)

// errNotFinished 表示事件流提前断开，需要重新连接。
var errNotFinished = errors.New("run stream ended before the run finished")

// Service 实现运行的跟踪。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

// Follow 跟踪任务直到结束。返回错误时可以再次调用，会从保存的游标继续，不会产生重复的消息。
func (s *Service) Follow(ctx context.Context, runID string) error {
	task, err := s.deps.Runs.Get(ctx, runID)
	if fault.Is(err, fault.KindNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get run: %w", err)
	}
	if !task.Status.Active() {
		return nil
	}
	if !task.Launched && task.CancelRequested {
		return s.finish(ctx, &task, run.Snapshot{Status: run.StatusCancelled, Error: cancelMessage}, nil)
	}
	if err := s.launch(ctx, &task); err != nil {
		return err
	}
	if !task.Status.Active() {
		return nil
	}
	terminal, err := s.watch(ctx, &task)
	if err != nil {
		return err
	}
	snapshot, err := s.deps.Runner.GetRun(ctx, runID)
	if err != nil {
		return fmt.Errorf("get run result: %w", err)
	}
	if snapshot.Status.Active() {
		return errNotFinished
	}
	return s.finish(ctx, &task, snapshot, terminal)
}

// launch 启动运行。暂时性错误交给调用方重试，其他错误直接结束任务。
func (s *Service) launch(ctx context.Context, task *run.Run) error {
	if task.Cursor != "" {
		// 重新连接时补发断开期间记录的取消请求。
		return s.cancelIfRequested(ctx, task.ID)
	}
	err := s.deps.Launcher.Launch(ctx, *task)
	if err == nil {
		return s.cancelIfRequested(ctx, task.ID)
	}
	if ctx.Err() != nil {
		return err
	}
	kind := fault.KindOf(err)
	expired := clock.From(s.deps.Now()) > task.CreatedAt.Add(s.deps.LaunchWindow)
	if (kind == fault.KindUnavailable || kind == fault.KindTimeout || kind == fault.KindInternal) && !expired {
		return err
	}
	s.deps.Logger.WarnContext(ctx, "launch run failed", "run_id", task.ID, "error", err)
	reason := fault.MessageOf(err)
	if reason == "" {
		reason = "任务启动失败，请稍后重试"
	}
	// 请求可能已经到达，只是没有收到响应。
	if err := s.deps.Runner.CancelRun(ctx, task.ID); err != nil {
		s.deps.Logger.DebugContext(ctx, "cancel unlaunched run", "run_id", task.ID, "error", err)
	}
	return s.finish(ctx, task, run.Snapshot{Status: run.StatusFailed, Error: reason}, nil)
}

// cancelIfRequested 处理启动过程中到达的取消请求。
func (s *Service) cancelIfRequested(ctx context.Context, runID string) error {
	latest, err := s.deps.Runs.Get(ctx, runID)
	if err != nil {
		return fmt.Errorf("reload run: %w", err)
	}
	if !latest.CancelRequested {
		return nil
	}
	if err := s.deps.Runner.CancelRun(ctx, runID); err != nil && !fault.Is(err, fault.KindNotFound) {
		return fmt.Errorf("cancel run: %w", err)
	}
	return nil
}

// watch 处理运行事件，返回结束事件。结束事件要等回复保存后再发布。
func (s *Service) watch(ctx context.Context, task *run.Run) (*run.Event, error) {
	savedAt := s.deps.Now()
	for item, err := range s.deps.Runner.WatchRun(ctx, task.ID, task.Cursor, "") {
		if err != nil {
			return nil, fmt.Errorf("watch run: %w", err)
		}
		switch item.Kind {
		case run.StreamReset:
			task.Agents, task.Cursor = nil, ""
			continue
		case run.StreamEvent:
			if item.Event.Terminal() {
				return &item.Event, nil
			}
			if err := s.project(ctx, task, item.Event); err != nil {
				return nil, err
			}
		}
		if item.Cursor != "" {
			task.Cursor = item.Cursor
		}
		// 游标保存得晚一些没有关系，重复的事件编号相同，只会保存一次。
		if now := s.deps.Now(); item.Cursor != "" && now.Sub(savedAt) >= saveInterval {
			if err := s.save(ctx, task); err != nil {
				return nil, err
			}
			savedAt = now
		}
	}
	return nil, nil //nolint:nilnil // 没有收到结束事件时由调用方查询结果
}

func (s *Service) save(ctx context.Context, task *run.Run) error {
	task.UpdatedAt = clock.From(s.deps.Now())
	if err := s.deps.Runs.SaveProgress(ctx, *task); err != nil {
		return fmt.Errorf("save run: %w", err)
	}
	return nil
}

func (s *Service) project(ctx context.Context, task *run.Run, e run.Event) error {
	before := task.Status
	changed := task.Apply(e)
	if task.Status != before {
		if err := s.save(ctx, task); err != nil {
			return err
		}
		if err := s.deps.Messages.SetRunStatus(ctx, task.MessageID, task.ID, string(task.Status)); err != nil {
			return fmt.Errorf("set message status: %w", err)
		}
	}
	if kind, _ := e.Payload["kind"].(string); kind == run.KindQuestion &&
		(e.Name == run.EventConfirmation || e.Name == run.EventConfirmed) {
		if err := s.deps.Questions.Sync(ctx, *task, e.Payload); err != nil {
			return fmt.Errorf("sync question: %w", err)
		}
	}
	if visible(e.Name) {
		if err := s.deps.Events.Publish(ctx, s.business(task, e)); err != nil {
			return fmt.Errorf("publish %s: %w", e.Name, err)
		}
	}
	if changed {
		if e.Name == run.EventConfirmation || e.Name == run.EventConfirmed {
			if err := s.save(ctx, task); err != nil {
				return err
			}
		}
		s.broadcast(ctx, task)
	}
	return nil
}

// visible 判断运行事件是否进入会话的事件流。模型输出和工具细节只在查看单个智能体时读取。
func visible(name string) bool {
	switch name {
	case run.EventStarted, "llm.call.updated":
		return true
	}
	for _, prefix := range []string{"agent.execution.", "plan.", "human.confirmation.", "artifacts.", "context."} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func (s *Service) business(task *run.Run, e run.Event) event.Event {
	payload := make(map[string]any, len(e.Payload)+1)
	for key, value := range e.Payload {
		// 工具参数可能很大，审批时通过接口查询。
		if key != "arguments" {
			payload[key] = value
		}
	}
	payload["message_id"] = task.MessageID
	name, _ := e.Payload["agent_name"].(string)
	return event.Event{
		ID: ident.Derive("run-event", e.ID), Name: e.Name, ConversationID: task.ConversationID, RunID: task.ID,
		MessageID: task.MessageID, AgentID: e.AgentID, AgentName: name, ExecutionID: e.ExecutionID,
		Payload: payload, CreatedAt: e.CreatedAt,
	}
}

func (s *Service) broadcast(ctx context.Context, task *run.Run) {
	view := *task
	view.Final = ""
	s.deps.Events.Broadcast(ctx, event.Event{
		Name: event.TaskUpdated, ConversationID: task.ConversationID, RunID: task.ID, MessageID: task.MessageID,
		Payload: map[string]any{"task": view},
	})
}

// finish 保存回复、关闭提问、更新状态，最后才发布结束事件。每一步都可以重复执行。
func (s *Service) finish(ctx context.Context, task *run.Run, snapshot run.Snapshot, terminal *run.Event) error {
	task.Merge(snapshot)
	task.Settle()
	if task.FinishedAt == 0 {
		task.FinishedAt = clock.From(s.deps.Now())
	}
	if task.Status == run.StatusFinished {
		if err := s.reply(ctx, task); err != nil {
			return err
		}
	}
	if err := s.deps.Questions.Close(ctx, *task); err != nil {
		return fmt.Errorf("close questions: %w", err)
	}
	if err := s.deps.Messages.SetRunStatus(ctx, task.MessageID, task.ID, string(task.Status)); err != nil {
		return fmt.Errorf("set message status: %w", err)
	}
	if err := s.deps.Events.Publish(ctx, s.closing(task, terminal)); err != nil {
		return fmt.Errorf("publish result: %w", err)
	}
	if err := s.save(ctx, task); err != nil {
		return err
	}
	s.broadcast(ctx, task)
	return nil
}

func (s *Service) closing(task *run.Run, terminal *run.Event) event.Event {
	payload := map[string]any{"run_id": task.ID, "message_id": task.MessageID, "status": task.Status}
	name := run.EventFinished
	if task.Status != run.StatusFinished {
		name = run.EventFailed
		payload["error"], payload["error_code"] = task.Error, task.ErrorCode
		payload["cancelled"] = task.Status == run.StatusCancelled
	}
	createdAt := task.FinishedAt
	if terminal != nil {
		createdAt = terminal.CreatedAt
	}
	return event.Event{
		ID: ident.Derive("run-closed", task.ID), Name: name, ConversationID: task.ConversationID, RunID: task.ID,
		MessageID: task.MessageID, AgentID: task.LeadAgentID, Payload: payload, CreatedAt: createdAt,
	}
}

func (s *Service) reply(ctx context.Context, task *run.Run) error {
	id := ident.Derive("run-reply", task.ID)
	item, err := s.deps.Messages.Get(ctx, id)
	if fault.Is(err, fault.KindNotFound) {
		item, err = s.newReply(ctx, task, id)
	}
	if err != nil {
		return err
	}
	if err := s.deps.Events.Publish(ctx, event.Event{
		ID: ident.Derive(event.MessageCreated, id), Name: event.MessageCreated, ConversationID: task.ConversationID,
		RunID: task.ID, MessageID: id, AgentID: item.SenderID, Payload: map[string]any{"message": item},
	}); err != nil {
		return fmt.Errorf("publish reply: %w", err)
	}
	return nil
}

func (s *Service) newReply(ctx context.Context, task *run.Run, id string) (message.Message, error) {
	events, err := s.deps.Runner.ListRunEvents(ctx, task.ID)
	if err != nil {
		return message.Message{}, fmt.Errorf("list run events: %w", err)
	}
	text := strings.TrimSpace(task.Final)
	if text == "" {
		text = emptyReply
	}
	now := clock.From(s.deps.Now())
	item := message.Message{
		ID: id, ConversationID: task.ConversationID, SenderType: message.SenderAgent, SenderID: task.LeadAgentID,
		Parts: append([]message.Part{{Type: message.PartText, Text: text}}, artifactParts(events)...), RunID: task.ID,
		Status: message.StatusFinished, CreatedAt: now, UpdatedAt: now, ReplyTo: task.MessageID,
		Metadata: map[string]any{"source": message.SourceReply, "reply_to": task.MessageID, "mode": string(task.Mode)},
	}
	if err := s.deps.Messages.Insert(ctx, item); err != nil && !fault.Is(err, fault.KindConflict) {
		return message.Message{}, fmt.Errorf("insert reply: %w", err)
	}
	if err := s.deps.Conversations.Touch(ctx, task.ConversationID, now); err != nil {
		return message.Message{}, fmt.Errorf("touch conversation: %w", err)
	}
	return item, nil
}
