package flow_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/agent"
	"agenthub/internal/domain/asset"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/notification"
	"agenthub/internal/domain/task"
	"agenthub/internal/flow"
	"agenthub/internal/infra/fake"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/kernel"
	"agenthub/internal/plugins"
)

const user = "user"

// app 是用内存数据装配好的全部流程。
type app struct {
	*flow.Flows
	w          *fake.World
	tracker    *flow.Tracker
	dispatched []string
}

func (a *app) Dispatch(runID string) { a.dispatched = append(a.dispatched, runID) }

func newApp(t *testing.T) *app {
	t.Helper()
	w, registry := fake.New(), kernel.NewRegistry()
	chats := chat.Deps{Conversations: w.Conversations, Messages: w.Messages, Favorites: w.Favorites, IDs: w.IDs,
		Registry: registry, Now: w.Clock.Now, DefaultMode: task.ModeReact}
	services := flow.Services{
		Conversations: chat.NewConversationService(chats), Messages: chat.NewMessageService(chats),
		Favorites: chat.NewFavoriteService(chats),
		Tasks: task.NewService(task.Deps{Runs: w.Runs, Gateway: w.Flow, Confirmations: w.Flow, Permissions: w.Flow,
			Training: w.Flow, IDs: w.IDs, Registry: registry, Now: w.Clock.Now, Logger: w.Logger, LaunchWindow: time.Minute}),
		Files: asset.NewFileService(asset.FileDeps{Files: w.Files, Links: w.Links, Blobs: w.Blobs, Remote: w.Flow, IDs: w.IDs,
			Now: w.Clock.Now, Logger: w.Logger}),
		Agents: agent.NewService(w.Flow, nil), Workspaces: agent.NewWorkspaceService(w.Flow),
		Events: notification.NewService(notification.Deps{Events: w.Events, Stream: w.Stream, IDs: w.IDs, Now: w.Clock.Now,
			Logger: w.Logger}),
		Leases: &fake.Leases{}, Logger: w.Logger,
	}
	require.NoError(t, registry.Load(plugins.Builtin(plugins.Deps{Messages: services.Messages, Favorites: services.Favorites,
		Files: services.Files}), nil))
	a := &app{w: w}
	a.Flows = flow.New(services, a)
	a.tracker = flow.NewTracker(a.Flows)
	return a
}

func (a *app) conversation(t *testing.T, draft chat.ConversationDraft) string {
	t.Helper()
	view, err := a.CreateConversation(t.Context(), user, draft)
	require.NoError(t, err)
	return view.ID
}

func text(value string) []chat.Part { return []chat.Part{{Type: chat.PartText, Text: value}} }

// start 新建会话，发送一条消息并启动任务。
func (a *app) start(t *testing.T, parts []chat.Part) (conversationID string, started flow.Started) {
	t.Helper()
	conversationID = a.conversation(t, chat.ConversationDraft{})
	started, err := a.StartTask(t.Context(), user, flow.Start{ConversationID: conversationID,
		Draft: chat.MessageDraft{ConversationID: conversationID, Parts: parts}})
	require.NoError(t, err)
	return conversationID, started
}

// finish 执行任务直到完成，返回发给 agent_flow 的启动请求。
func (a *app) finish(t *testing.T, runID, final string) {
	t.Helper()
	a.w.Flow.Stream, a.w.Flow.Result = finishedStream(), finished(final)
	require.NoError(t, a.tracker.Follow(t.Context(), runID))
}

func emit(id, name string, payload map[string]any) interfaces.StreamItem {
	return interfaces.StreamItem{Cursor: "g/" + id, Event: interfaces.RunEvent{ID: id, Name: name,
		AgentID: task.DefaultLeadID, ExecutionID: "e1", Payload: payload}}
}

func finishedStream() []interfaces.StreamItem {
	return []interfaces.StreamItem{
		emit("1", task.EventStarted, nil), emit("2", task.EventExecutionStarted, map[string]any{"agent_name": "主"}),
		emit("3", "llm.delta", nil), emit("4", task.EventExecutionFinished, nil),
		{Kind: interfaces.StreamReady, Cursor: "g/4"}, emit("5", task.EventFinished, nil),
	}
}

func (a *app) run(t *testing.T, id string) interfaces.RunRecord {
	t.Helper()
	record, err := a.w.Runs.Get(t.Context(), id)
	require.NoError(t, err)
	return record
}

func (a *app) message(t *testing.T, id string) interfaces.MessageRecord {
	t.Helper()
	record, err := a.w.Messages.Get(t.Context(), id)
	require.NoError(t, err)
	return record
}

// from 返回指定发送方的消息。
func (a *app) from(sender string) []interfaces.MessageRecord {
	var found []interfaces.MessageRecord
	for _, one := range a.w.Messages.All() {
		if one.SenderType == sender {
			found = append(found, one)
		}
	}
	return found
}
