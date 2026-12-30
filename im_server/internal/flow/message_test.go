package flow_test

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/agent"
	"agenthub/internal/domain/chat"
	"agenthub/internal/flow"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

func (a *app) upload(t *testing.T) string {
	t.Helper()
	file, err := a.Files.Upload(t.Context(), user, "a.txt", "text/plain", strings.NewReader("内容"))
	require.NoError(t, err)
	return file.ID()
}

func (a *app) fileStatus(t *testing.T, id string) string {
	t.Helper()
	record, err := a.w.Files.Get(t.Context(), id)
	require.NoError(t, err)
	return record.Status
}

func TestPostMessageWithFile(t *testing.T) {
	a := newApp(t)
	conversationID, fileID := a.conversation(t, chat.ConversationDraft{}), a.upload(t)
	draft := chat.MessageDraft{ConversationID: conversationID, ClientID: "client", Mentions: []string{"helper"},
		Parts: append(text("看一下"), chat.Part{Type: chat.PartFile, FileID: fileID})}
	saved, err := a.PostMessage(t.Context(), user, draft)
	require.NoError(t, err)
	assert.Equal(t, "a.txt", saved.Parts[1].Name, "附件的名称由服务端填写")
	assert.Equal(t, interfaces.FileAttached, a.fileStatus(t, fileID))
	assert.Len(t, a.w.Links.Items, 1)
	assert.Empty(t, a.dispatched, "只发消息，不启动任务")

	again, err := a.PostMessage(t.Context(), user, draft)
	require.NoError(t, err)
	assert.Equal(t, saved.ID, again.ID, "重复提交返回已有的消息")
	draft.Parts = text("换了内容")
	_, err = a.PostMessage(t.Context(), user, draft)
	assert.True(t, fault.Is(err, fault.KindInvalid))
	assert.Equal(t, []string{"conversation.created", "message.created"}, a.w.Events.Names())
}

func TestTwoSubmissionsAtTheSameTimeReleaseTheFile(t *testing.T) {
	a := newApp(t)
	conversationID, fileID := a.conversation(t, chat.ConversationDraft{}), a.upload(t)
	draft := chat.MessageDraft{ConversationID: conversationID, ClientID: "client",
		Parts: []chat.Part{{Type: chat.PartFile, FileID: fileID}}}
	a.w.Messages.BeforeInsert = func(record interfaces.MessageRecord) {
		record.ID = "winner"
		require.NoError(t, a.w.Messages.Insert(t.Context(), record))
	}
	saved, err := a.PostMessage(t.Context(), user, draft)
	require.NoError(t, err)
	assert.Equal(t, "winner", saved.ID)
	assert.Empty(t, a.w.Links.Items, "没有保存的消息要取消占用")
}

func TestRejectedMessageLeavesNothing(t *testing.T) {
	a := newApp(t)
	conversationID := a.conversation(t, chat.ConversationDraft{})
	cases := map[string]chat.MessageDraft{
		"没有内容":    {ConversationID: conversationID},
		"看不到的智能体": {ConversationID: conversationID, Parts: text("好"), Mentions: []string{"hidden"}},
		"别人的附件":   {ConversationID: conversationID, Parts: []chat.Part{{Type: chat.PartFile, FileID: "none"}}},
	}
	for name, draft := range cases {
		_, err := a.PostMessage(t.Context(), user, draft)
		assert.True(t, fault.Is(err, fault.KindInvalid), name)
	}
	_, err := a.PostMessage(t.Context(), "other", chat.MessageDraft{ConversationID: conversationID, Parts: text("好")})
	assert.True(t, fault.Is(err, fault.KindNotFound))
	assert.Empty(t, a.w.Messages.All())
	assert.Empty(t, a.w.Links.Items)
}

func TestDeletedFileIsMarkedInTheList(t *testing.T) {
	a := newApp(t)
	conversationID, fileID := a.conversation(t, chat.ConversationDraft{}), a.upload(t)
	_, err := a.PostMessage(t.Context(), user, chat.MessageDraft{ConversationID: conversationID,
		Parts: []chat.Part{{Type: chat.PartFile, FileID: fileID}}})
	require.NoError(t, err)
	_, err = a.DeleteFile(t.Context(), user, fileID)
	require.NoError(t, err)
	assert.Contains(t, a.w.Events.Names(), "file.deleted")
	page, err := a.ListMessages(t.Context(), user, conversationID, "", 10)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, interfaces.FileDeleted, page.Items[0].Parts[0].Metadata["file_status"])
	_, err = a.ListMessages(t.Context(), "other", conversationID, "", 10)
	assert.True(t, fault.Is(err, fault.KindNotFound))
}

func TestSweepKeepsFilesOfSavedMessages(t *testing.T) {
	a := newApp(t)
	kept, expired := a.upload(t), a.upload(t)
	require.NoError(t, a.w.Messages.Insert(t.Context(), interfaces.MessageRecord{ID: "m"}))
	require.NoError(t, a.w.Links.Add(t.Context(), []interfaces.LinkRecord{{FileID: kept, MessageID: "m", ConversationID: "c"},
		{FileID: expired, MessageID: "lost", ConversationID: "c"}}))
	a.w.Clock.Advance(48 * 3600e9)
	require.NoError(t, a.SweepFiles(t.Context()))
	assert.Equal(t, interfaces.FileAttached, a.fileStatus(t, kept))
	assert.Equal(t, interfaces.FileDeleted, a.fileStatus(t, expired))
}

func TestFavorites(t *testing.T) {
	a := newApp(t)
	conversationID := a.conversation(t, chat.ConversationDraft{})
	message, err := a.PostMessage(t.Context(), user, chat.MessageDraft{ConversationID: conversationID, Parts: text("要点")})
	require.NoError(t, err)
	favorite, err := a.FavoriteMessage(t.Context(), user, message.ID, "")
	require.NoError(t, err)
	assert.Equal(t, "要点", favorite.Content)
	off := false
	favorite, err = a.UpdateFavorite(t.Context(), user, favorite.ID, chat.FavoriteChanges{Enabled: &off})
	require.NoError(t, err)
	assert.False(t, favorite.Enabled)
	assert.True(t, fault.Is(a.DeleteFavorite(t.Context(), "other", favorite.ID), fault.KindNotFound))
	require.NoError(t, a.DeleteFavorite(t.Context(), user, favorite.ID))
	assert.Equal(t, []string{"conversation.created", "message.created", "favorite.created", "favorite.updated", "favorite.deleted"},
		a.w.Events.Names())
}

func TestConversationSettings(t *testing.T) {
	a := newApp(t)
	id := a.conversation(t, chat.ConversationDraft{LeadAgentID: "helper", WorkspacePath: " /work "})
	record := a.w.Conversations.All()[0]
	assert.Equal(t, interfaces.DirectoryRecord{Path: "/work", CustomID: "custom"}, record.Workspace)
	assert.Equal(t, "react", record.Mode)

	_, err := a.CreateFavorite(t.Context(), user, id, "标题", "内容")
	require.NoError(t, err)
	copied := a.conversation(t, chat.ConversationDraft{CopyFrom: id})
	favorites, err := a.Favorites.List(t.Context(), user, copied)
	require.NoError(t, err)
	assert.Len(t, favorites, 1)

	bad, hidden, empty, plan := "none", "hidden", "", "plan"
	for _, changes := range []chat.ConversationChanges{{Mode: &bad}, {LeadAgentID: &hidden}} {
		_, err = a.UpdateConversation(t.Context(), user, id, changes)
		assert.Error(t, err)
	}
	view, err := a.UpdateConversation(t.Context(), user, id, chat.ConversationChanges{Mode: &plan, WorkspacePath: &empty})
	require.NoError(t, err)
	assert.Equal(t, "plan", view.Mode)
	assert.Equal(t, interfaces.DirectoryRecord{}, a.w.Conversations.All()[0].Workspace)

	require.NoError(t, a.DeleteAgent(t.Context(), user, "helper"))
	for _, one := range a.w.Conversations.All() {
		assert.Empty(t, one.LeadAgentID)
	}
}

func TestImportNeverTouchesTheUsersDirectory(t *testing.T) {
	a := newApp(t)
	id := a.conversation(t, chat.ConversationDraft{WorkspacePath: "/work"})
	files := []agent.ImportFile{{Path: "src/a.go", Open: func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("package a")), nil
	}}}
	_, err := a.ImportWorkspace(t.Context(), user, id, files)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"managed/src/a.go": "package a"}, a.w.Flow.Written)
	assert.Equal(t, interfaces.DirectoryRecord{ManagedID: "managed"}, a.w.Conversations.All()[0].Workspace)
}

func TestDeleteConversation(t *testing.T) {
	a := newApp(t)
	id, started := a.start(t, append(text("好"), chat.Part{Type: chat.PartFile, FileID: a.upload(t)}))
	_, err := a.w.Conversations.SetManagedWorkspace(t.Context(), id, "managed")
	require.NoError(t, err)
	a.w.Flow.Workspaces["managed"] = true

	assert.True(t, fault.Is(a.DeleteConversation(t.Context(), "other", id), fault.KindNotFound))
	a.w.Flow.DeleteErr = fault.New(fault.KindUnavailable, "不可用")
	require.Error(t, a.DeleteConversation(t.Context(), user, id), "中途失败")
	_, err = a.StartTask(t.Context(), user, flow.Start{ConversationID: id, MessageID: started.Message.ID})
	assert.True(t, fault.Is(err, fault.KindNotFound), "已经标记删除的会话不再可用")

	a.w.Flow.DeleteErr = nil
	require.NoError(t, a.ResumeDeletions(t.Context()))
	assert.Equal(t, []string{started.Run.ID}, a.w.Flow.Deleted)
	assert.Empty(t, a.w.Conversations.All())
	assert.Empty(t, a.w.Messages.All())
	assert.Empty(t, a.w.Runs.All())
	assert.Empty(t, a.w.Links.Items)
	assert.Empty(t, a.w.Events.Names())
	assert.Empty(t, a.w.Flow.Workspaces)
	assert.Len(t, a.w.Files.All(), 1, "附件本身保留")
	require.NoError(t, a.ResumeDeletions(t.Context()), "重复删除不报错")
}
