package task_test

import (
	"context"
	"iter"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain"
	"agenthub/internal/domain/task"
	"agenthub/internal/infra/fake"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/fault"
)

func newService(w *fake.World) *task.Service {
	return task.NewService(task.Deps{Runs: w.Runs, Gateway: w.Flow, Confirmations: w.Flow, IDs: w.IDs,
		Registry: kernel.NewRegistry(), Now: w.Clock.Now, Logger: w.Logger, LaunchWindow: time.Minute})
}

func save(t *testing.T, w *fake.World, record interfaces.RunRecord) {
	t.Helper()
	record.ID, record.OwnerID = "run", "user"
	require.NoError(t, w.Runs.Insert(t.Context(), record))
}

func watch(t *testing.T, w *fake.World) []task.StreamItem {
	t.Helper()
	stream, err := newService(w).Watch(t.Context(), "user", "run", "", "")
	require.NoError(t, err)
	var items []task.StreamItem
	for item, err := range stream {
		require.NoError(t, err)
		items = append(items, item)
	}
	return items
}

func TestWatchWaitsUntilTheRunIsLaunched(t *testing.T) {
	w := fake.New()
	save(t, w, interfaces.RunRecord{Status: interfaces.RunPending})
	w.Flow.Stream = []interfaces.StreamItem{{Event: interfaces.RunEvent{Name: task.EventStarted}}}
	time.AfterFunc(50*time.Millisecond, func() { _ = w.Runs.MarkLaunched(t.Context(), "run", "w") })
	items := watch(t, w)
	require.Len(t, items, 1)
	assert.Equal(t, task.EventStarted, items[0].Event.Name)
}

// lateGateway 第一次订阅时还不认识这个任务。
type lateGateway struct {
	interfaces.RunGateway
	calls int
}

func (g *lateGateway) WatchRun(ctx context.Context, id, cursor, agentID string) iter.Seq2[interfaces.StreamItem, error] {
	if g.calls++; g.calls == 1 {
		return func(yield func(interfaces.StreamItem, error) bool) {
			yield(interfaces.StreamItem{}, fault.NotFound("Run 不存在"))
		}
	}
	return g.RunGateway.WatchRun(ctx, id, cursor, agentID)
}

func TestWatchRetriesUntilTheStartRequestArrives(t *testing.T) {
	for status, wantCalls := range map[string]int{interfaces.RunRunning: 2, interfaces.RunFailed: 1} {
		w := fake.New()
		save(t, w, interfaces.RunRecord{Status: status, Launched: true})
		w.Flow.Stream = []interfaces.StreamItem{{Event: interfaces.RunEvent{Name: task.EventStarted}}}
		gateway := &lateGateway{RunGateway: w.Flow}
		stream, err := task.NewService(task.Deps{Runs: w.Runs, Gateway: gateway}).Watch(t.Context(), "user", "run", "", "")
		require.NoError(t, err)
		var failures []error
		for _, err := range stream {
			failures = append(failures, err)
		}
		require.Len(t, failures, 1)
		assert.Equal(t, wantCalls == 1, fault.Is(failures[0], fault.KindNotFound), "已经结束的任务直接返回错误")
		assert.Equal(t, wantCalls, gateway.calls)
	}
}

func TestWatchEndsWhenTheRunNeverLaunched(t *testing.T) {
	w := fake.New()
	save(t, w, interfaces.RunRecord{Status: interfaces.RunCancelled})
	w.Flow.Stream = []interfaces.StreamItem{{Event: interfaces.RunEvent{Name: task.EventStarted}}}
	assert.Equal(t, []task.StreamItem{{Kind: task.StreamReady}}, watch(t, w))
}

func TestEventsOfOneAgentIncludeTheEndOfTheRun(t *testing.T) {
	w := fake.New()
	save(t, w, interfaces.RunRecord{})
	for _, e := range []interfaces.RunEvent{{Name: "agent.final", AgentID: "a"}, {Name: "agent.final", AgentID: "b"}, {Name: task.EventFinished}} {
		w.Flow.Stream = append(w.Flow.Stream, interfaces.StreamItem{Event: e})
	}
	events, err := newService(w).Events(t.Context(), "user", "run", "a")
	require.NoError(t, err)
	assert.Equal(t, []domain.RunEvent{{Name: "agent.final", AgentID: "a"}, {Name: task.EventFinished}}, events)
	_, err = newService(w).Events(t.Context(), "other", "run", "")
	assert.True(t, fault.Is(err, fault.KindNotFound))
}

func TestCancelIsRecordedOnlyWhileActive(t *testing.T) {
	w := fake.New()
	save(t, w, interfaces.RunRecord{Status: interfaces.RunRunning})
	run, err := newService(w).Cancel(t.Context(), "user", "run")
	require.NoError(t, err)
	assert.True(t, run.View().CancelRequested)
	assert.Equal(t, []string{"run"}, w.Flow.Cancelled)

	w = fake.New()
	save(t, w, interfaces.RunRecord{Status: interfaces.RunFinished})
	run, err = newService(w).Cancel(t.Context(), "user", "run")
	require.NoError(t, err)
	assert.False(t, run.View().CancelRequested)
	assert.Empty(t, w.Flow.Cancelled)
}

func TestModesComeFromPlugins(t *testing.T) {
	service := newService(fake.New())
	require.NoError(t, service.CheckMode(""))
	require.NoError(t, service.CheckMode("react"))
	assert.Equal(t, "mode 必须是 react", fault.MessageOf(service.CheckMode("plan")))
}

func TestContextSnapshotNeedsOwnership(t *testing.T) {
	w := fake.New()
	save(t, w, interfaces.RunRecord{})
	service := newService(w)
	item, err := service.ContextSnapshot(t.Context(), "user", "run", "a")
	require.NoError(t, err)
	assert.Equal(t, "a", item["agent_id"])
	_, err = service.ContextSnapshot(t.Context(), "other", "run", "a")
	assert.True(t, fault.Is(err, fault.KindNotFound))
}
