// Package notify 保存并推送会话的业务事件。
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"time"

	"agenthub/internal/domain/clock"
	"agenthub/internal/domain/event"
	"agenthub/internal/domain/fault"
)

const (
	snapshotLimit = 2000
	resendBatch   = 200
	// resendAfter 避免和正在进行的推送重复。
	resendAfter = 5 * time.Second
)

// Service 实现事件的发布和订阅。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

// Publish 先保存再推送。推送失败时只写日志，由 Resend 补发。
func (s *Service) Publish(ctx context.Context, e event.Event) error {
	record, err := s.encode(e)
	if err != nil {
		return err
	}
	created, err := s.deps.Store.Insert(ctx, record)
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

// Broadcast 只推送不保存，用于可以重新查询的状态。
func (s *Service) Broadcast(ctx context.Context, e event.Event) {
	record, err := s.encode(e)
	if err == nil {
		err = s.deps.Stream.Append(ctx, record.ConversationID, record.Name, record.Body)
	}
	if err != nil {
		s.deps.Logger.WarnContext(ctx, "broadcast event failed", "event", e.Name, "error", err)
	}
}

// Resend 补发已经保存但没有推送的事件。
func (s *Service) Resend(ctx context.Context) error {
	before := clock.From(s.deps.Now().Add(-resendAfter))
	records, err := s.deps.Store.ListUnpushed(ctx, before, resendBatch)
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

func (s *Service) push(ctx context.Context, record event.Record) error {
	if err := s.deps.Stream.Append(ctx, record.ConversationID, record.Name, record.Body); err != nil {
		return fmt.Errorf("append event: %w", err)
	}
	if err := s.deps.Store.MarkPushed(ctx, []string{record.ID}); err != nil {
		return fmt.Errorf("mark event pushed: %w", err)
	}
	return nil
}

// DeleteByRun 删除一个任务的历史事件，并让订阅者重新加载。
func (s *Service) DeleteByRun(ctx context.Context, conversationID, runID string) error {
	if err := s.deps.Store.DeleteByRun(ctx, runID); err != nil {
		return fmt.Errorf("delete run events: %w", err)
	}
	return s.reset(ctx, conversationID)
}

// RemoveByConversation 删除会话的全部事件。
func (s *Service) RemoveByConversation(ctx context.Context, conversationID string) error {
	if err := s.deps.Store.DeleteByConversation(ctx, conversationID); err != nil {
		return fmt.Errorf("delete conversation events: %w", err)
	}
	return s.reset(ctx, conversationID)
}

func (s *Service) reset(ctx context.Context, conversationID string) error {
	if err := s.deps.Stream.Reset(ctx, conversationID); err != nil {
		return fmt.Errorf("reset stream: %w", err)
	}
	return nil
}

func (s *Service) encode(e event.Event) (event.Record, error) {
	if e.ConversationID == "" {
		return event.Record{}, errors.New("event has no conversation")
	}
	if e.ID == "" {
		e.ID = s.deps.NewID()
	}
	if e.CreatedAt == 0 {
		e.CreatedAt = clock.From(s.deps.Now())
	}
	if e.Payload == nil {
		e.Payload = map[string]any{}
	}
	body, err := json.Marshal(e)
	if err != nil {
		return event.Record{}, fmt.Errorf("encode event %s: %w", e.Name, err)
	}
	return event.Record{ID: e.ID, Name: e.Name, ConversationID: e.ConversationID, RunID: e.RunID,
		MessageID: e.MessageID, Body: body, CreatedAt: e.CreatedAt}, nil
}

// Subscribe 返回会话的事件流。游标有效时从断开的位置继续，否则先发送历史。
func (s *Service) Subscribe(ctx context.Context, userID, conversationID, cursor string) (iter.Seq2[event.Frame, error], error) {
	if err := s.deps.Owners.CheckOwner(ctx, conversationID, userID); err != nil {
		return nil, err
	}
	position, resumed, err := s.deps.Stream.Resume(ctx, conversationID, cursor)
	if err != nil {
		return nil, fault.Wrap(fault.KindUnavailable, "事件推送暂时不可用，请稍后重试", err)
	}
	var history []event.Record
	if !resumed {
		// 先记下位置再读历史，中间产生的事件会在历史之后再发一次，由前端按 event_id 去重。
		if history, err = s.deps.Store.ListRecent(ctx, conversationID, snapshotLimit); err != nil {
			return nil, fmt.Errorf("list events: %w", err)
		}
	}
	return func(yield func(event.Frame, error) bool) {
		if !resumed && !replay(yield, history) {
			return
		}
		if !yield(event.Frame{Kind: event.FrameReady, Cursor: position}, nil) {
			return
		}
		s.live(ctx, conversationID, position, history, yield)
	}, nil
}

func replay(yield func(event.Frame, error) bool, history []event.Record) bool {
	if !yield(event.Frame{Kind: event.FrameReset}, nil) {
		return false
	}
	for _, record := range history {
		if !yield(event.Frame{Kind: event.FrameEvent, Name: record.Name, Body: record.Body}, nil) {
			return false
		}
	}
	return true
}

func (s *Service) live(ctx context.Context, conversationID, position string, history []event.Record,
	yield func(event.Frame, error) bool) {
	sent := make(map[string]bool, len(history))
	for _, record := range history {
		sent[string(record.Body)] = true
	}
	for frame, err := range s.deps.Stream.Read(ctx, conversationID, position) {
		if err == nil && frame.Kind == event.FrameEvent && sent[string(frame.Body)] {
			frame = event.Frame{Kind: event.FrameCheckpoint, Cursor: frame.Cursor}
		}
		if !yield(frame, err) || err != nil {
			return
		}
	}
}
