package flow_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/chat"
	"agenthub/internal/infra/interfaces"
)

// family 是一个来源会话和它派发的两个子会话。
type family struct {
	*app
	origin, first, second       string
	originRun, firstRun, secRun string
}

func newFamily(t *testing.T) *family {
	t.Helper()
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.request(t, originRun, "d2", create("写初稿"))
	require.True(t, a.decision(t).Approved, a.decision(t).Reason)
	return &family{app: a, origin: origin, first: childID(requestID), second: childID("d2"),
		originRun: originRun, firstRun: run.ID, secRun: a.decision(t).Result["run_id"].(string)}
}

// tell 让 runID 的智能体给会话 to 发消息，返回处理它的任务。
func (f *family) tell(t *testing.T, runID, id, to string, notifyOnly bool) interfaces.RunRecord {
	t.Helper()
	f.w.Clock.Advance(time.Second)
	f.request(t, runID, id, map[string]any{"operation": "send", "conversation_id": to, "message": "用哪种格式？", "notify_only": notifyOnly})
	require.True(t, f.decision(t).Approved, f.decision(t).Reason)
	return f.run(t, f.decision(t).Result["run_id"].(string))
}

// queued 返回会话里排队的第一条同组消息。
func (f *family) queued(t *testing.T, conversationID string) string {
	t.Helper()
	for _, one := range f.w.Messages.All() {
		if one.ConversationID == conversationID && one.Metadata["source"] == chat.SourcePeer && one.Status == chat.StatusQueued {
			return one.ID
		}
	}
	require.Fail(t, "没有排队的消息")
	return ""
}

// latestRun 返回最后一条送回会话的结果启动的任务。
func (f *family) latestRun(t *testing.T, conversationID string) string {
	t.Helper()
	results := f.results(conversationID)
	require.NotEmpty(t, results)
	require.NotEmpty(t, results[len(results)-1].RunID)
	return results[len(results)-1].RunID
}

func TestChildAsksTheOrigin(t *testing.T) {
	f := newFamily(t)
	f.settle(t, f.originRun, finished("已经派发"))
	question := f.tell(t, f.firstRun, "q", f.origin, false)
	message := f.message(t, question.MessageID)
	assert.Equal(t, chat.SourcePeer, message.Metadata["source"])
	assert.Contains(t, question.Prompt, "【子会话消息】查资料（conversation_id: "+f.first+"），这一轮的最终回复会自动送回给对方\n用哪种格式？")
	f.settle(t, f.firstRun, finished("等答复"))

	f.settle(t, question.ID, finished("用表格"))
	require.Len(t, f.results(f.first), 1)
	answer := f.results(f.first)[0]
	assert.Contains(t, answer.Parts[0].Text, "【主智能体的答复】")
	assert.Contains(t, answer.Parts[0].Text, "用表格")

	// 子会话得到答复后完成任务，结果仍然送给主智能体，然后停止。
	before := len(f.results(f.origin))
	f.settle(t, f.latestRun(t, f.first), finished("表格写好了"))
	require.Len(t, f.results(f.origin), before+1)
	last := f.latestRun(t, f.origin)
	assert.Contains(t, f.results(f.origin)[before].Parts[0].Text, "表格写好了")
	f.settle(t, last, finished("全部完成"))
	assert.Len(t, f.results(f.first), 1, "收到结果不会再送回")
}

func TestAnswerDuringTheRunDoesNotLoop(t *testing.T) {
	f := newFamily(t)
	question := f.tell(t, f.firstRun, "q", f.origin, false)
	assert.Equal(t, f.originRun, question.ID, "来源会话正在运行，排队读取")
	f.settle(t, f.firstRun, finished("等答复"))
	f.w.Clock.Advance(time.Second)
	f.working(t, f.originRun, read(f.queued(t, f.origin)))
	f.w.Clock.Advance(time.Hour)
	f.settle(t, f.originRun, finished("用表格"))
	require.Len(t, f.results(f.first), 1)

	f.settle(t, f.latestRun(t, f.first), finished("写好了"))
	f.settle(t, f.latestRun(t, f.origin), finished("全部完成"))
	assert.Len(t, f.results(f.first), 1, "主智能体交代任务在前，子会话提问在后，不能来回送结果")
}

func TestSiblingsTalkToEachOther(t *testing.T) {
	f := newFamily(t)
	f.settle(t, f.originRun, finished("已经派发"))
	f.settle(t, f.secRun, finished("初稿好了"))
	f.settle(t, f.latestRun(t, f.origin), finished("收到"))
	question := f.tell(t, f.firstRun, "q", f.second, false)
	assert.Equal(t, f.second, question.ConversationID)
	f.settle(t, f.firstRun, finished("等答复"))

	before := len(f.results(f.origin))
	f.settle(t, question.ID, finished("初稿在 draft.md"))
	assert.Equal(t, question.ID, f.dispatchCard(t, f.second)["run_id"], "卡片显示新的任务")
	assert.Len(t, f.results(f.origin), before, "答复送给提问的会话，不送给来源会话")
	require.Len(t, f.results(f.first), 1)
	assert.Contains(t, f.results(f.first)[0].Parts[0].Text, "【子会话结果】写初稿")
	f.settle(t, f.latestRun(t, f.first), finished("都完成了"))
	assert.Len(t, f.results(f.origin), before+1)
	assert.Empty(t, f.results(f.second))
}

func TestNotificationNeedsNoAnswer(t *testing.T) {
	f := newFamily(t)
	f.settle(t, f.originRun, finished("已经派发"))
	notice := f.tell(t, f.firstRun, "q", f.origin, true)
	assert.Contains(t, notice.Prompt, "只是通知，不需要答复")
	f.settle(t, notice.ID, finished("知道了"))
	assert.Empty(t, f.results(f.first))
}

func TestPeersCanBeRead(t *testing.T) {
	f := newFamily(t)
	f.request(t, f.firstRun, "r", map[string]any{"operation": "read", "conversation_id": f.origin, "count": 5})
	require.True(t, f.decision(t).Approved, f.decision(t).Reason)
	assert.Equal(t, interfaces.RunRunning, f.decision(t).Result["status"])
	assert.Equal(t, "用户", f.decision(t).Result["messages"].([]any)[0].(map[string]any)["from"])

	f.tell(t, f.firstRun, "q", f.second, true)
	f.request(t, f.secRun, "r2", map[string]any{"operation": "read", "conversation_id": f.first, "count": 5})
	assert.Equal(t, "主智能体", f.decision(t).Result["messages"].([]any)[0].(map[string]any)["from"])
	f.request(t, f.originRun, "r3", map[string]any{"operation": "read", "conversation_id": f.second, "count": 5})
	assert.Contains(t, fmt.Sprint(f.decision(t).Result["messages"]), "子会话 查资料")
}

func TestPeerRequestsAreRefused(t *testing.T) {
	f := newFamily(t)
	outside := f.conversation(t, chat.ConversationDraft{Title: "别的会话"})
	refused := func(runID, id, to, reason string) {
		t.Helper()
		f.request(t, runID, id, map[string]any{"operation": "send", "conversation_id": to, "message": "你好"})
		assert.False(t, f.decision(t).Approved)
		assert.Contains(t, f.decision(t).Reason, reason)
	}
	refused(f.firstRun, "a", outside, "没有这个会话")
	refused(f.firstRun, "b", f.first, "这是当前会话")
	_, err := f.Tasks.Cancel(t.Context(), user, f.originRun)
	require.NoError(t, err)
	f.settle(t, f.originRun, interfaces.RunSnapshot{Status: interfaces.RunCancelled})
	refused(f.firstRun, "c", f.origin, "用户停止了对方的任务")
}

func TestConversationsStopWakingEachOther(t *testing.T) {
	f := newFamily(t)
	for i := range 20 {
		_, err := f.PostMessage(t.Context(), user, chat.MessageDraft{ConversationID: f.second, Parts: text("消息"),
			ClientID: fmt.Sprint(i), Source: chat.SourcePeer})
		require.NoError(t, err)
	}
	f.request(t, f.firstRun, "a", map[string]any{"operation": "send", "conversation_id": f.second, "message": "你好"})
	assert.Contains(t, f.decision(t).Reason, "连续发了很多条消息")

	// 用户在这一组的任何一个会话里发消息以后可以继续。
	f.say(t, f.origin, "继续")
	f.request(t, f.firstRun, "b", map[string]any{"operation": "send", "conversation_id": f.second, "message": "你好"})
	assert.True(t, f.decision(t).Approved, f.decision(t).Reason)
}

func TestPeerMessageCannotBeWithdrawn(t *testing.T) {
	f := newFamily(t)
	f.tell(t, f.firstRun, "q", f.origin, false)
	_, err := f.WithdrawMessage(t.Context(), user, f.queued(t, f.origin))
	require.ErrorContains(t, err, "不能撤回")
}
