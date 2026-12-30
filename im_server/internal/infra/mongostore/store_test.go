package mongostore

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

// 需要一次性的 MongoDB，没有设置地址时跳过。每个用例使用自己的库，结束后删除。
func connect(t *testing.T) *Client {
	t.Helper()
	url := os.Getenv("IM_TEST_MONGO_URL")
	if url == "" {
		t.Skip("设置 IM_TEST_MONGO_URL 后运行")
	}
	client, err := Connect(t.Context(), url, "im_store_test_"+uuid.NewString()[:8])
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, client.db.Drop(context.Background()))
		assert.NoError(t, client.Close(context.Background()))
	})
	require.NoError(t, client.EnsureIndexes(t.Context()))
	return client
}

func TestMessageRoundTripAndWindow(t *testing.T) {
	store := NewMessages(connect(t))
	metadata := map[string]any{"question": map[string]any{"options": []any{map[string]any{"id": "o1"}}, "ok": true}}
	for _, id := range []string{"a", "b", "c", "d"} {
		// 时间相同时按编号排序。
		require.NoError(t, store.Insert(t.Context(), message.Message{ID: id, ConversationID: "c1", CreatedAt: 5.25, Metadata: metadata,
			Parts: []message.Part{{Type: message.PartText, Text: id}}}))
	}
	saved, err := store.Get(t.Context(), "a")
	require.NoError(t, err)
	assert.Equal(t, metadata, saved.Metadata, "嵌套内容读出来仍是普通的 map 和切片")
	assert.InDelta(t, 5.25, float64(saved.CreatedAt), 0)
	assert.NotNil(t, saved.Mentions)

	window, err := store.ListWindow(t.Context(), "c1", "c", 1)
	require.NoError(t, err)
	assert.True(t, window.HasMore)
	assert.Equal(t, "b", window.Items[0].ID)
	before, err := store.ListBefore(t.Context(), saved, 10)
	require.NoError(t, err)
	assert.Empty(t, before)
	latest, err := store.Latest(t.Context(), []string{"c1", "none"})
	require.NoError(t, err)
	assert.Equal(t, "d", latest["c1"].ID)
	counts, err := store.Counts(t.Context(), []string{"c1"})
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"c1": 4}, counts)
}

func TestClientIDIsUniquePerSender(t *testing.T) {
	store := NewMessages(connect(t))
	insert := func(id, sender, clientID string) error {
		return store.Insert(t.Context(), message.Message{ID: id, SenderID: sender, ClientID: clientID})
	}
	require.NoError(t, insert("1", "u", "x"))
	assert.True(t, fault.Is(insert("2", "u", "x"), fault.KindConflict))
	require.NoError(t, insert("3", "v", "x"))
	require.NoError(t, insert("4", "u", ""))
	require.NoError(t, insert("5", "u", ""), "没有编号的消息不受限制")
}

func TestAssignRunIsAtomic(t *testing.T) {
	store := NewMessages(connect(t))
	require.NoError(t, store.Insert(t.Context(), message.Message{ID: "m"}))
	first, err := store.AssignRun(t.Context(), "m", "", "r1", "pending")
	require.NoError(t, err)
	second, err := store.AssignRun(t.Context(), "m", "", "r2", "pending")
	require.NoError(t, err)
	assert.Equal(t, []bool{true, false}, []bool{first, second})
	require.NoError(t, store.SetRunStatus(t.Context(), "m", "r2", "failed"))
	saved, err := store.Get(t.Context(), "m")
	require.NoError(t, err)
	assert.Equal(t, "pending", saved.Status, "旧任务不能修改已经换了任务的消息")
}

func TestConversationVisibility(t *testing.T) {
	store := NewConversations(connect(t))
	require.NoError(t, store.Insert(t.Context(), conversation.Conversation{ID: "c", OwnerID: "u", LeadAgentID: "a", MemberAgentIDs: []string{"a", "b"}}))
	_, err := store.FindOwned(t.Context(), "c", "other")
	assert.True(t, fault.Is(err, fault.KindNotFound))
	require.NoError(t, store.RemoveAgent(t.Context(), "u", "a"))
	saved, err := store.FindOwned(t.Context(), "c", "u")
	require.NoError(t, err)
	assert.Empty(t, saved.LeadAgentID)
	assert.Equal(t, []string{"b"}, saved.MemberAgentIDs)
	for _, id := range []string{"w1", "w2"} {
		used, err := store.SetManagedWorkspace(t.Context(), "c", id)
		require.NoError(t, err)
		assert.Equal(t, "w1", used, "同时创建时保留先写入的目录")
	}
	require.NoError(t, store.MarkDeleting(t.Context(), "c"))
	assert.True(t, fault.Is(store.CheckOwner(t.Context(), "c", "u"), fault.KindNotFound))
	_, err = store.GetDeleting(t.Context(), "c")
	assert.NoError(t, err)
}

func TestRunProgressKeepsCancelRequest(t *testing.T) {
	store := NewRuns(connect(t))
	task := run.Run{ID: "r", OwnerID: "u", Status: run.StatusRunning, Agents: []run.Card{{AgentID: "a", Executions: []string{"e"}}}}
	require.NoError(t, store.Insert(t.Context(), task))
	require.NoError(t, store.RequestCancel(t.Context(), "r"))
	require.NoError(t, store.SaveProgress(t.Context(), task))
	saved, err := store.Get(t.Context(), "r")
	require.NoError(t, err)
	assert.True(t, saved.CancelRequested)
	assert.Equal(t, []string{"e"}, saved.Agents[0].Executions)
	unfinished, err := store.ListUnfinished(t.Context(), 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"r"}, unfinished)
	task.Status = run.StatusFinished
	require.NoError(t, store.SaveProgress(t.Context(), task))
	recent, err := store.ListByOwner(t.Context(), "u", false, 10)
	require.NoError(t, err)
	assert.Len(t, recent, 1)
}

func TestEventsAreSavedOnce(t *testing.T) {
	store := NewEvents(connect(t))
	record := event.Record{ID: "e", ConversationID: "c", RunID: "r", Body: []byte(`{"a":1}`), CreatedAt: 1}
	created, err := store.Insert(t.Context(), record)
	require.NoError(t, err)
	assert.True(t, created)
	created, err = store.Insert(t.Context(), record)
	require.NoError(t, err)
	assert.False(t, created)
	pending, err := store.ListUnpushed(t.Context(), 2, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.JSONEq(t, `{"a":1}`, string(pending[0].Body))
	require.NoError(t, store.MarkPushed(t.Context(), []string{"e"}))
	pending, err = store.ListUnpushed(t.Context(), 2, 10)
	require.NoError(t, err)
	assert.Empty(t, pending)
}

func TestFileStatusAndLinks(t *testing.T) {
	client := connect(t)
	files, links := NewFiles(client), NewFileLinks(client)
	require.NoError(t, files.Create(t.Context(), file.File{ID: "f", Status: file.StatusPending, ExpiresAt: 10}))
	stale, err := files.ListStale(t.Context(), 9, 10)
	require.NoError(t, err)
	assert.Empty(t, stale)
	changed, err := files.SetStatus(t.Context(), "f", []string{file.StatusAttached}, file.StatusDeleting, 0)
	require.NoError(t, err)
	assert.False(t, changed)
	link := file.Link{FileID: "f", MessageID: "m", ConversationID: "c"}
	require.NoError(t, links.Add(t.Context(), []file.Link{link}))
	require.NoError(t, links.Add(t.Context(), []file.Link{link}))
	found, err := links.ListByFile(t.Context(), "f")
	require.NoError(t, err)
	assert.Len(t, found, 1)
}
