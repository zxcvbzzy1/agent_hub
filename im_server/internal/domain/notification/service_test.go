package notification

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain"
	"agenthub/internal/infra/fake"
	"agenthub/internal/shared/event"
)

func newService() (*fake.World, *Service) {
	w := fake.New()
	return w, NewService(Deps{Events: w.Events, Stream: w.Stream, IDs: w.IDs, Now: w.Clock.Now, Logger: w.Logger})
}

func publish(t *testing.T, service *Service, e event.Event) {
	t.Helper()
	c := domain.NewCtx(t.Context(), "", domain.Request{})
	c.Emit(e)
	require.NoError(t, service.Publish(c), "已经保存，推送失败不影响业务")
}

func TestEventsSurviveAPushFailure(t *testing.T) {
	w, service := newService()
	w.Stream.Down = true
	e := event.Event{ID: "e", Name: "message.created", ConversationID: "c"}
	publish(t, service, e)
	require.NoError(t, service.Resend(t.Context()), "刚保存的事件可能正在推送，先不补发")
	w.Clock.Advance(2 * resendAfter)
	require.Error(t, service.Resend(t.Context()))
	w.Stream.Down = false
	require.NoError(t, service.Resend(t.Context()))
	require.NoError(t, service.Resend(t.Context()))
	publish(t, service, e)
	assert.Equal(t, []string{"message.created"}, w.Stream.Names(), "同一个事件只推送一次")
}

func TestSubscribe(t *testing.T) {
	w, service := newService()
	publish(t, service, event.Event{ID: "e", Name: "saved", ConversationID: "c"})
	publish(t, service, event.Event{Name: "live", ConversationID: "c", Transient: true})
	assert.Equal(t, []string{"saved"}, w.Events.Names(), "只推送的事件不保存")

	kinds := func() (names []string) {
		frames, err := service.Subscribe(t.Context(), "c", "g/0")
		require.NoError(t, err)
		for frame, err := range frames {
			require.NoError(t, err)
			names = append(names, map[bool]string{true: frame.Name}[frame.Kind == FrameEvent]+
				map[any]string{FrameReset: "reset", FrameReady: "ready", FrameCheckpoint: "checkpoint"}[frame.Kind])
		}
		return names
	}
	// 历史里已经发过的事件在实时部分只更新游标。
	assert.Equal(t, []string{"reset", "saved", "ready", "checkpoint", "live"}, kinds())
	w.Stream.Resumed = true
	assert.Equal(t, []string{"ready", "saved", "live"}, kinds())
}
