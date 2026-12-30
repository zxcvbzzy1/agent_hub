package notify

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

type world struct {
	saved   []event.Record
	pushed  map[string]bool
	stream  []event.Frame
	down    bool
	resumed bool
	resets  int
}

func (w *world) Insert(_ context.Context, record event.Record) (bool, error) {
	for _, item := range w.saved {
		if item.ID == record.ID {
			return false, nil
		}
	}
	w.saved = append(w.saved, record)
	return true, nil
}

func (w *world) MarkPushed(_ context.Context, ids []string) error {
	for _, id := range ids {
		w.pushed[id] = true
	}
	return nil
}

func (w *world) ListUnpushed(context.Context, clock.Seconds, int) ([]event.Record, error) {
	var items []event.Record
	for _, item := range w.saved {
		if !w.pushed[item.ID] {
			items = append(items, item)
		}
	}
	return items, nil
}

func (w *world) ListRecent(context.Context, string, int) ([]event.Record, error) { return w.saved, nil }
func (w *world) DeleteByRun(context.Context, string) error                       { return nil }
func (w *world) DeleteByConversation(context.Context, string) error              { return nil }
func (w *world) Reset(context.Context, string) error                             { w.resets++; return nil }

func (w *world) Append(_ context.Context, _, name string, body json.RawMessage) error {
	if w.down {
		return errors.New("redis down")
	}
	w.stream = append(w.stream, event.Frame{Name: name, Body: body, Cursor: "g/" + name})
	return nil
}

func (w *world) Resume(context.Context, string, string) (string, bool, error) {
	return "g/1", w.resumed, nil
}

func (w *world) Read(context.Context, string, string) iter.Seq2[event.Frame, error] {
	return func(yield func(event.Frame, error) bool) {
		for _, frame := range w.stream {
			if !yield(frame, nil) {
				return
			}
		}
	}
}

func (w *world) CheckOwner(_ context.Context, _, user string) error {
	if user != "owner" {
		return fault.NotFound("会话不存在")
	}
	return nil
}

func newWorld() (*world, *Service) {
	w := &world{pushed: map[string]bool{}}
	return w, New(Deps{Store: w, Stream: w, Owners: w, NewID: func() string { return "generated" },
		Now: func() time.Time { return time.Unix(1, 0) }, Logger: slog.New(slog.DiscardHandler)})
}

func TestEventsSurviveAPushFailure(t *testing.T) {
	w, service := newWorld()
	w.down = true
	e := event.Event{ID: "e", Name: "message.created", ConversationID: "c"}
	require.NoError(t, service.Publish(t.Context(), e), "已经保存，推送失败不影响业务")
	require.Error(t, service.Resend(t.Context()))
	w.down = false
	require.NoError(t, service.Resend(t.Context()))
	require.NoError(t, service.Resend(t.Context()))
	require.NoError(t, service.Publish(t.Context(), e))
	assert.Len(t, w.stream, 1, "同一个事件只推送一次")
}

func TestSubscribe(t *testing.T) {
	w, service := newWorld()
	_, err := service.Subscribe(t.Context(), "other", "c", "")
	assert.True(t, fault.Is(err, fault.KindNotFound))
	require.NoError(t, service.Publish(t.Context(), event.Event{ID: "e", Name: "saved", ConversationID: "c"}))
	service.Broadcast(t.Context(), event.Event{Name: "live", ConversationID: "c"})

	kinds := func() (names []string) {
		frames, err := service.Subscribe(t.Context(), "owner", "c", "g/0")
		require.NoError(t, err)
		for frame, err := range frames {
			require.NoError(t, err)
			names = append(names, map[event.FrameKind]string{event.FrameReset: "reset", event.FrameReady: "ready",
				event.FrameCheckpoint: "checkpoint", event.FrameEvent: frame.Name}[frame.Kind])
		}
		return names
	}
	// 历史里已经发过的事件在实时部分只更新游标。
	assert.Equal(t, []string{"reset", "saved", "ready", "checkpoint", "live"}, kinds())
	w.resumed = true
	assert.Equal(t, []string{"ready", "saved", "live"}, kinds())
}
