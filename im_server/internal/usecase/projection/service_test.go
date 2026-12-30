package projection

import (
	"context"
	"errors"
	"iter"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

// world 用内存实现全部依赖，记录写入的内容。
type world struct {
	task      run.Run
	messages  map[string]message.Message
	events    map[string]event.Event
	order     []string
	launches  int
	launchErr error
	cancels   int
	stream    []run.StreamItem
	streamErr error
	result    run.Snapshot
	questions int
}

func (w *world) Get(_ context.Context, id string) (run.Run, error) {
	if id != w.task.ID {
		return run.Run{}, fault.NotFound("任务不存在")
	}
	return w.task, nil
}

func (w *world) SaveProgress(_ context.Context, r run.Run) error { w.task = r; return nil }

func (w *world) Launch(context.Context, run.Run) error { w.launches++; return w.launchErr }

func (w *world) WatchRun(context.Context, string, string, string) iter.Seq2[run.StreamItem, error] {
	return func(yield func(run.StreamItem, error) bool) {
		for _, item := range w.stream {
			if !yield(item, nil) {
				return
			}
		}
		if w.streamErr != nil {
			yield(run.StreamItem{}, w.streamErr)
		}
	}
}

func (w *world) GetRun(context.Context, string) (run.Snapshot, error) { return w.result, nil }
func (w *world) CancelRun(context.Context, string) error              { w.cancels++; return nil }
func (w *world) ListRunEvents(context.Context, string) ([]run.Event, error) {
	var events []run.Event
	for _, item := range w.stream {
		if item.Kind == run.StreamEvent {
			events = append(events, item.Event)
		}
	}
	return events, nil
}

func (w *world) Publish(_ context.Context, e event.Event) error {
	if _, saved := w.events[e.ID]; !saved {
		w.events[e.ID] = e
		w.order = append(w.order, e.Name)
	}
	return nil
}
func (w *world) Broadcast(context.Context, event.Event)              {}
func (w *world) Sync(context.Context, run.Run, map[string]any) error { w.questions++; return nil }
func (w *world) Close(context.Context, run.Run) error                { return nil }
func (w *world) Touch(context.Context, string, clock.Seconds) error  { return nil }
func (w *world) SetRunStatus(_ context.Context, id, _, status string) error {
	return w.setStatus(id, status)
}

func (w *world) setStatus(id, status string) error {
	item := w.messages[id]
	item.Status = status
	w.messages[id] = item
	return nil
}

type messageStore struct{ *world }

func (m messageStore) Get(_ context.Context, id string) (message.Message, error) {
	item, ok := m.messages[id]
	if !ok {
		return message.Message{}, fault.NotFound("消息不存在")
	}
	return item, nil
}

func (m messageStore) Insert(_ context.Context, item message.Message) error {
	if _, exists := m.messages[item.ID]; exists {
		return fault.Conflict("数据已经存在")
	}
	m.messages[item.ID] = item
	return nil
}

func newWorld() (*world, *Service) {
	now := time.Unix(1000, 0)
	w := &world{
		task: run.Run{ID: "r1", MessageID: "m1", ConversationID: "c1", LeadAgentID: "lead", Status: run.StatusPending,
			CreatedAt: clock.From(now)},
		messages: map[string]message.Message{"m1": {ID: "m1", RunID: "r1"}}, events: map[string]event.Event{},
	}
	return w, New(Deps{Runs: w, Launcher: w, Runner: w, Messages: messageStore{w}, Conversations: w, Questions: w, Events: w,
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler), LaunchWindow: time.Minute})
}

func emit(id, name string, payload map[string]any) run.StreamItem {
	return run.StreamItem{Kind: run.StreamEvent, Cursor: "g/" + id,
		Event: run.Event{ID: id, Name: name, AgentID: "lead", ExecutionID: "e1", Payload: payload}}
}

func finishedStream() []run.StreamItem {
	return []run.StreamItem{
		emit("1", run.EventStarted, nil), emit("2", run.EventExecutionStarted, map[string]any{"agent_name": "主"}),
		emit("3", "llm.delta", nil), emit("4", run.EventExecutionFinished, nil), {Kind: run.StreamReady, Cursor: "g/4"},
		emit("5", run.EventFinished, nil),
	}
}

func (w *world) replies() []message.Message {
	var found []message.Message
	for _, item := range w.messages {
		if item.SenderType == message.SenderAgent {
			found = append(found, item)
		}
	}
	return found
}

func TestFollowSavesReplyBeforePublishingResult(t *testing.T) {
	w, service := newWorld()
	w.stream, w.result = finishedStream(), run.Snapshot{Status: run.StatusFinished, Final: "答案"}
	require.NoError(t, service.Follow(t.Context(), "r1"))
	assert.Equal(t, run.StatusFinished, w.task.Status)
	assert.Equal(t, "finished", w.messages["m1"].Status)
	require.Len(t, w.replies(), 1)
	assert.Equal(t, "答案", w.replies()[0].Text())
	// 模型的逐字输出不进入会话事件流；回复先于结束事件。
	assert.Equal(t, []string{run.EventStarted, run.EventExecutionStarted, run.EventExecutionFinished,
		event.MessageCreated, run.EventFinished}, w.order)
}

func TestFollowAgainCreatesNothingTwice(t *testing.T) {
	w, service := newWorld()
	w.stream, w.streamErr = finishedStream()[:4], errors.New("connection reset")
	require.Error(t, service.Follow(t.Context(), "r1"), "断线要交给调用方重试")
	assert.True(t, w.task.Status.Active())
	// 重新连接后收到完整历史。
	w.stream, w.streamErr = append([]run.StreamItem{{Kind: run.StreamReset}}, finishedStream()...), nil
	w.result = run.Snapshot{Status: run.StatusFinished, Final: "答案"}
	require.NoError(t, service.Follow(t.Context(), "r1"))
	assert.Len(t, w.replies(), 1)
	assert.Len(t, w.order, 5)
	require.NoError(t, service.Follow(t.Context(), "r1"), "已经结束的任务不再处理")
	assert.Len(t, w.replies(), 1)
}

func TestCancelledRunHasNoReply(t *testing.T) {
	w, service := newWorld()
	w.stream = []run.StreamItem{emit("1", run.EventStarted, nil), emit("2", run.EventFailed, nil)}
	w.result = run.Snapshot{Status: run.StatusCancelled}
	require.NoError(t, service.Follow(t.Context(), "r1"))
	assert.Empty(t, w.replies())
	assert.Equal(t, "cancelled", w.messages["m1"].Status)
	for _, e := range w.events {
		if e.Name == run.EventFailed {
			assert.Equal(t, true, e.Payload["cancelled"])
		}
	}
}

func TestCancelBeforeLaunchNeverStartsTheRun(t *testing.T) {
	w, service := newWorld()
	w.task.CancelRequested = true
	require.NoError(t, service.Follow(t.Context(), "r1"))
	assert.Zero(t, w.launches)
	assert.Equal(t, run.StatusCancelled, w.task.Status)
}

func TestCancelRecordedWhileDisconnectedIsSentAgain(t *testing.T) {
	w, service := newWorld()
	w.task.Launched, w.task.CancelRequested, w.task.Cursor = true, true, "g/2"
	w.stream, w.result = []run.StreamItem{emit("3", run.EventFailed, nil)}, run.Snapshot{Status: run.StatusCancelled}
	require.NoError(t, service.Follow(t.Context(), "r1"))
	assert.Equal(t, 1, w.cancels)
}

func TestLaunchFailure(t *testing.T) {
	w, service := newWorld()
	w.launchErr = fault.New(fault.KindUnavailable, "智能体服务暂时不可用")
	require.Error(t, service.Follow(t.Context(), "r1"), "暂时性错误需要重试")
	assert.True(t, w.task.Status.Active())
	w.task.CreatedAt -= 61
	require.NoError(t, service.Follow(t.Context(), "r1"), "等待太久后结束任务")
	assert.Equal(t, run.StatusFailed, w.task.Status)

	w, service = newWorld()
	w.launchErr = fault.Invalid("智能体不存在")
	require.NoError(t, service.Follow(t.Context(), "r1"))
	assert.Equal(t, "智能体不存在", w.task.Error)
	assert.Equal(t, "failed", w.messages["m1"].Status)
}

func TestQuestionsAreSyncedAndArgumentsStayPrivate(t *testing.T) {
	w, service := newWorld()
	w.stream = []run.StreamItem{
		emit("1", run.EventConfirmation, map[string]any{"kind": run.KindQuestion, "confirmation_id": "q"}),
		emit("2", run.EventConfirmation, map[string]any{"kind": "tool", "confirmation_id": "c", "arguments": "rm"}),
		emit("3", run.EventFinished, nil)}
	w.result = run.Snapshot{Status: run.StatusFinished, Final: "好"}
	require.NoError(t, service.Follow(t.Context(), "r1"))
	assert.Equal(t, 1, w.questions)
	for _, e := range w.events {
		assert.NotContains(t, e.Payload, "arguments")
	}
}
