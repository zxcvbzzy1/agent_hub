// Package notification 是通知业务：保存并推送会话的事件，处理订阅和补发。
package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"time"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

const (
	snapshotLimit = 2000
	resendBatch   = 200
	// resendAfter 避免和正在进行的推送重复。
	resendAfter = 5 * time.Second
)

// Frame 是推送给前端的一帧。
type Frame = interfaces.EventFrame

// FrameKind 是帧的类型。
type FrameKind = interfaces.FrameKind

// 帧的类型。
const (
	FrameEvent      = interfaces.FrameEvent
	FrameReset      = interfaces.FrameReset
	FrameReady      = interfaces.FrameReady
	FrameCheckpoint = interfaces.FrameCheckpoint
)

// Deps 是通知业务的依赖，全部来自 infra 的统一接口。
type Deps struct {
	Events interfaces.EventRepository
	Stream interfaces.EventStream
	IDs    interfaces.IDGenerator
	Now    func() time.Time
	Logger *slog.Logger
}

// Service 发布事件，并处理订阅。
type Service struct{ deps Deps }

// NewService 创建通知服务。
func NewService(deps Deps) *Service { return &Service{deps: deps} }

// Publish 发布流程里记录的事件，按记录的顺序。先保存再推送，推送失败时只写日志，由 Resend 补发。
func (s *Service) Publish(c *domain.Ctx) error {
	for _, e := range c.TakeEvents() {
		if e.Transient {
			s.broadcast(c, e)
			continue
		}
		if err := s.publish(c, e); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) publish(ctx context.Context, e event.Event) error {
	record, err := s.encode(e)
	if err != nil {
		return err
	}
	created, err := s.deps.Events.Insert(ctx, record)
	if err != nil {
		return fmt.Errorf("save event %s: %w", e.Name, err)
	}
	if !created {
		return nil
	}
	if err := s.push(ctx, record); err != nil {
		s.deps.Logger.WarnContext(ctx, "push event failed, will retry", "event", e.Name, "error", err)
	}
	return nil
}

// broadcast 只推送不保存，用于可以重新查询的状态。
func (s *Service) broadcast(ctx context.Context, e event.Event) {
	record, err := s.encode(e)
	if err == nil {
		err = s.deps.Stream.Append(ctx, record.ConversationID, record.Name, record.Body)
	}
	if err != nil {
		s.deps.Logger.WarnContext(ctx, "broadcast event failed", "event", e.Name, "error", err)
	}
}

func (s *Service) push(ctx context.Context, record interfaces.EventRecord) error {
	if err := s.deps.Stream.Append(ctx, record.ConversationID, record.Name, record.Body); err != nil {
		return fmt.Errorf("append event: %w", err)
	}
	if err := s.deps.Events.MarkPushed(ctx, []string{record.ID}); err != nil {
		return fmt.Errorf("mark event pushed: %w", err)
	}
	return nil
}

func (s *Service) encode(e event.Event) (interfaces.EventRecord, error) {
	if e.ConversationID == "" {
		return interfaces.EventRecord{}, errors.New("event has no conversation")
	}
	if e.ID == "" {
		e.ID = s.deps.IDs.NewID()
	}
	if e.CreatedAt == 0 {
		e.CreatedAt = clock.From(s.deps.Now())
	}
	if e.Payload == nil {
		e.Payload = map[string]any{}
	}
	body, err := json.Marshal(e)
	if err != nil {
		return interfaces.EventRecord{}, fmt.Errorf("encode event %s: %w", e.Name, err)
	}
	return interfaces.EventRecord{ID: e.ID, Name: e.Name, ConversationID: e.ConversationID, RunID: e.RunID,
		MessageID: e.MessageID, Body: body, CreatedAt: e.CreatedAt}, nil
}

// Resend 补发已经保存但没有推送的事件。
func (s *Service) Resend(ctx context.Context) error {
	records, err := s.deps.Events.ListUnpushed(ctx, clock.From(s.deps.Now().Add(-resendAfter)), resendBatch)
	if err != nil {
		return fmt.Errorf("list unpushed events: %w", err)
	}
	for _, record := range records {
		if err := s.push(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// ForgetRun 删除消息上一次任务的历史事件，并让订阅者重新加载。
func (s *Service) ForgetRun(c *domain.Ctx) error {
	if c.Chat.Message == nil {
		return domain.Missing("Chat.Message")
	}
	if c.Chat.Message.RunID() == "" {
		return nil
	}
	if err := s.deps.Events.DeleteByRun(c, c.Chat.Message.RunID()); err != nil {
		return fmt.Errorf("delete run events: %w", err)
	}
	return s.reset(c, c.Request.ConversationID)
}

// RemoveAll 删除会话的全部事件，可以重复执行。
func (s *Service) RemoveAll(c *domain.Ctx) error {
	if err := s.deps.Events.DeleteByConversation(c, c.Request.ConversationID); err != nil {
		return fmt.Errorf("delete conversation events: %w", err)
	}
	return s.reset(c, c.Request.ConversationID)
}

func (s *Service) reset(ctx context.Context, conversationID string) error {
	if err := s.deps.Stream.Reset(ctx, conversationID); err != nil {
		return fmt.Errorf("reset stream: %w", err)
	}
	return nil
}

// Subscribe 返回会话的事件流。游标有效时从断开的位置继续，否则先发送历史。会话的归属由 flow 检查。
func (s *Service) Subscribe(ctx context.Context, conversationID, cursor string) (iter.Seq2[Frame, error], error) {
	position, resumed, err := s.deps.Stream.Resume(ctx, conversationID, cursor)
	if err != nil {
		return nil, fault.Wrap(fault.KindUnavailable, "事件推送暂时不可用，请稍后重试", err)
	}
	var history []interfaces.EventRecord
	if !resumed {
		// 先记下位置再读历史，中间产生的事件会在历史之后再发一次，由前端按 event_id 去重。
		if history, err = s.deps.Events.ListRecent(ctx, conversationID, snapshotLimit); err != nil {
			return nil, fmt.Errorf("list events: %w", err)
		}
	}
	return func(yield func(Frame, error) bool) {
		if !resumed && !replay(yield, history) {
			return
		}
		if !yield(Frame{Kind: FrameReady, Cursor: position}, nil) {
			return
		}
		s.live(ctx, conversationID, position, history, yield)
	}, nil
}

func replay(yield func(Frame, error) bool, history []interfaces.EventRecord) bool {
	if !yield(Frame{Kind: FrameReset}, nil) {
		return false
	}
	for _, record := range history {
		if !yield(Frame{Kind: FrameEvent, Name: record.Name, Body: record.Body}, nil) {
			return false
		}
	}
	return true
}

func (s *Service) live(ctx context.Context, conversationID, position string, history []interfaces.EventRecord,
	yield func(Frame, error) bool) {
	sent := make(map[string]bool, len(history))
	for _, record := range history {
		sent[string(record.Body)] = true
	}
	for frame, err := range s.deps.Stream.Read(ctx, conversationID, position) {
		if err == nil && frame.Kind == FrameEvent && sent[string(frame.Body)] {
			frame = Frame{Kind: FrameCheckpoint, Cursor: frame.Cursor}
		}
		if !yield(frame, err) || err != nil {
			return
		}
	}
}
