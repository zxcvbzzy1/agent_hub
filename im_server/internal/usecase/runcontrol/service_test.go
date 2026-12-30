package runcontrol_test

import (
	"context"
	"iter"
	"testing"

	"github.com/stretchr/testify/require"

	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/usecase/runcontrol"
)

// fakeRuns 依次返回任务的各个状态，最后一个状态保持不变。
type fakeRuns struct {
	runcontrol.Runs
	states []run.Run
}

func (f *fakeRuns) FindOwned(context.Context, string, string) (run.Run, error) {
	current := f.states[0]
	if len(f.states) > 1 {
		f.states = f.states[1:]
	}
	return current, nil
}

type fakeRunner struct {
	runcontrol.Runner
	watched int
	events  []run.Event
}

func (f *fakeRunner) WatchRun(context.Context, string, string, string) iter.Seq2[run.StreamItem, error] {
	f.watched++
	return func(yield func(run.StreamItem, error) bool) {
		yield(run.StreamItem{Kind: run.StreamEvent, Event: run.Event{Name: run.EventStarted}}, nil)
	}
}

func (f *fakeRunner) ListRunEvents(context.Context, string) ([]run.Event, error) {
	return f.events, nil
}

func watch(t *testing.T, runner *fakeRunner, states ...run.Run) []run.StreamItem {
	t.Helper()
	service := runcontrol.New(&fakeRuns{states: states}, runner, nil)
	stream, err := service.Watch(context.Background(), "user", "run", "", "")
	require.NoError(t, err)
	var items []run.StreamItem
	for item, err := range stream {
		require.NoError(t, err)
		items = append(items, item)
	}
	return items
}

func TestWatchWaitsUntilTheRunIsLaunched(t *testing.T) {
	runner := &fakeRunner{}
	items := watch(t, runner, run.Run{Status: run.StatusPending}, run.Run{Status: run.StatusPending},
		run.Run{Status: run.StatusRunning, Launched: true})
	require.Len(t, items, 1)
	require.Equal(t, run.EventStarted, items[0].Event.Name)
}

func TestWatchEndsWhenTheRunNeverLaunched(t *testing.T) {
	runner := &fakeRunner{}
	items := watch(t, runner, run.Run{Status: run.StatusPending}, run.Run{Status: run.StatusCancelled})
	require.Equal(t, []run.StreamItem{{Kind: run.StreamReady}}, items)
	require.Zero(t, runner.watched)
}

func TestEventsOfOneAgentIncludeTheEndOfTheRun(t *testing.T) {
	runner := &fakeRunner{events: []run.Event{{Name: "agent.final", AgentID: "a"}, {Name: "agent.final", AgentID: "b"},
		{Name: run.EventFinished}}}
	service := runcontrol.New(&fakeRuns{states: []run.Run{{}}}, runner, nil)
	events, err := service.Events(context.Background(), "user", "run", "a")
	require.NoError(t, err)
	require.Equal(t, []run.Event{{Name: "agent.final", AgentID: "a"}, {Name: run.EventFinished}}, events)
}
