package mongo

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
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
		require.NoError(t, store.Insert(t.Context(), interfaces.MessageRecord{ID: id, ConversationID: "c1", CreatedAt: 5.25, Metadata: metadata,
			Parts: []interfaces.PartRecord{{Type: "text", Text: id}}}))
	}
	saved, err := store.Get(t.Context(), "a")
	require.NoError(t, err)
	assert.Equal(t, metadata, saved.Metadata, "嵌套内容读出来仍是普通的 map 和切片")
	assert.InDelta(t, 5.25, float64(saved.CreatedAt), 0)
	assert.NotNil(t, saved.Mentions)

	window, more, err := store.ListWindow(t.Context(), "c1", "c", 1)
	require.NoError(t, err)
	assert.True(t, more)
	assert.Equal(t, "b", window[0].ID)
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
		return store.Insert(t.Context(), interfaces.MessageRecord{ID: id, SenderID: sender, ClientID: clientID})
	}
	require.NoError(t, insert("1", "u", "x"))
	assert.True(t, fault.Is(insert("2", "u", "x"), fault.KindConflict))
	require.NoError(t, insert("3", "v", "x"))
	require.NoError(t, insert("4", "u", ""))
	require.NoError(t, insert("5", "u", ""), "没有编号的消息不受限制")
}

func TestAssignRunIsAtomic(t *testing.T) {
	store := NewMessages(connect(t))
	require.NoError(t, store.Insert(t.Context(), interfaces.MessageRecord{ID: "m"}))
	first, err := store.AssignRun(t.Context(), "m", "", interfaces.Placement{RunID: "r1", Status: "pending"})
	require.NoError(t, err)
	second, err := store.AssignRun(t.Context(), "m", "", interfaces.Placement{RunID: "r2", Status: "pending"})
	require.NoError(t, err)
	assert.Equal(t, []bool{true, false}, []bool{first, second})
	require.NoError(t, store.SetRunStatus(t.Context(), "m", "r2", "failed"))
	saved, err := store.Get(t.Context(), "m")
	require.NoError(t, err)
	assert.Equal(t, "pending", saved.Status, "旧任务不能修改已经换了任务的消息")
}

func TestQueuedMessages(t *testing.T) {
	store := NewMessages(connect(t))
	for id, at := range map[string]clock.Seconds{"b": 2, "a": 1, "c": 3} {
		require.NoError(t, store.Insert(t.Context(), interfaces.MessageRecord{ID: id, ConversationID: "c1", RunID: "r",
			Status: interfaces.MessageQueued, CreatedAt: at}))
	}
	moved, err := store.AssignRun(t.Context(), "a", "r", interfaces.Placement{RunID: "r", Status: "delivered", CreatedAt: 9})
	require.NoError(t, err)
	assert.True(t, moved)
	queued, err := store.ListQueued(t.Context(), "c1")
	require.NoError(t, err)
	require.Len(t, queued, 2)
	assert.Equal(t, []string{"b", "c"}, []string{queued[0].ID, queued[1].ID})
	page, _, err := store.ListWindow(t.Context(), "c1", "", 10)
	require.NoError(t, err)
	assert.Equal(t, "a", page[2].ID, "读到的消息按读到的时间排列")
	ids, err := store.QueuedConversations(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"c1"}, ids)
}

func TestFindActiveRun(t *testing.T) {
	store := NewRuns(connect(t))
	for id, status := range map[string]string{"done": interfaces.RunFinished, "now": interfaces.RunRunning} {
		require.NoError(t, store.Insert(t.Context(), interfaces.RunRecord{ID: id, ConversationID: "c", Status: status}))
	}
	found, err := store.FindActive(t.Context(), "c")
	require.NoError(t, err)
	assert.Equal(t, "now", found.ID)
	_, err = store.FindActive(t.Context(), "other")
	assert.True(t, fault.Is(err, fault.KindNotFound))
}

func TestConversationVisibility(t *testing.T) {
	store := NewConversations(connect(t))
	require.NoError(t, store.Insert(t.Context(), interfaces.ConversationRecord{ID: "c", OwnerID: "u", LeadAgentID: "a", MemberAgentIDs: []string{"a", "b"}}))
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
	_, err = store.FindOwned(t.Context(), "c", "u")
	assert.True(t, fault.Is(err, fault.KindNotFound))
	_, err = store.GetDeleting(t.Context(), "c")
	assert.NoError(t, err)
}

func TestDispatchedConversations(t *testing.T) {
	store := NewConversations(connect(t))
	insert := func(id, origin string, dispatched bool, workspace interfaces.DirectoryRecord) {
		require.NoError(t, store.Insert(t.Context(), interfaces.ConversationRecord{ID: id, OwnerID: "u", OriginID: origin,
			Dispatched: dispatched, Workspace: workspace}))
	}
	insert("origin", "", false, interfaces.DirectoryRecord{ManagedID: "w"})
	insert("child", "origin", true, interfaces.DirectoryRecord{CustomID: "w"})
	insert("created", "origin", false, interfaces.DirectoryRecord{})
	inUse := func(id string) bool {
		used, err := store.WorkspaceInUse(t.Context(), "u", "w", id)
		require.NoError(t, err)
		return used
	}
	assert.True(t, inUse("origin"))
	require.NoError(t, store.MarkDeleting(t.Context(), "origin"))
	assert.False(t, inUse("child"), "正在删除的会话不算使用")

	require.NoError(t, store.Detach(t.Context(), "u", "origin"))
	child, err := store.FindOwned(t.Context(), "child", "u")
	require.NoError(t, err)
	assert.False(t, child.Dispatched)
	assert.Empty(t, child.OriginID)
	created, err := store.FindOwned(t.Context(), "created", "u")
	require.NoError(t, err)
	assert.Equal(t, "origin", created.OriginID)
}

func TestRunProgressKeepsCancelRequest(t *testing.T) {
	store := NewRuns(connect(t))
	task := interfaces.RunRecord{ID: "r", OwnerID: "u", Status: interfaces.RunRunning, Agents: []interfaces.CardRecord{{AgentID: "a", Executions: []string{"e"}}}}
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
	task.Status = interfaces.RunFinished
	require.NoError(t, store.SaveProgress(t.Context(), task))
	recent, err := store.ListByOwner(t.Context(), "u", false, 10)
	require.NoError(t, err)
	assert.Len(t, recent, 1)
}

func TestEventsAreSavedOnce(t *testing.T) {
	store := NewEvents(connect(t))
	record := interfaces.EventRecord{ID: "e", ConversationID: "c", RunID: "r", Body: []byte(`{"a":1}`), CreatedAt: 1}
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
	require.NoError(t, files.Create(t.Context(), interfaces.FileRecord{ID: "f", Status: interfaces.FilePending, ExpiresAt: 10}))
	stale, err := files.ListStale(t.Context(), 9, 10)
	require.NoError(t, err)
	assert.Empty(t, stale)
	changed, err := files.SetStatus(t.Context(), "f", []string{interfaces.FileAttached}, interfaces.FileDeleting, 0)
	require.NoError(t, err)
	assert.False(t, changed)
	link := interfaces.LinkRecord{FileID: "f", MessageID: "m", ConversationID: "c"}
	require.NoError(t, links.Add(t.Context(), []interfaces.LinkRecord{link}))
	require.NoError(t, links.Add(t.Context(), []interfaces.LinkRecord{link}))
	found, err := links.ListByFile(t.Context(), "f")
	require.NoError(t, err)
	assert.Len(t, found, 1)
}
