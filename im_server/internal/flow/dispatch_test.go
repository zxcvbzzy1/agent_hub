package flow_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/flow"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

const requestID = "d1"

func childID(request string) string { return ident.Derive("dispatch-conversation", request) }

// request 让主智能体登记一个派发请求，由后台处理，然后断开。
func (a *app) request(t *testing.T, runID, id string, request map[string]any) {
	t.Helper()
	a.w.Flow.Questions[id] = map[string]any{"confirmation_id": id, "kind": task.KindConversation}
	a.w.Flow.Stream = []interfaces.StreamItem{emit("1", task.EventStarted, nil),
		emit(id, task.EventDispatch, map[string]any{"confirmation_id": id, "request": request})}
	a.w.Flow.StreamErr = errors.New("disconnected")
	require.Error(t, a.tracker.Follow(t.Context(), runID))
}

// decision 返回最近一次交给智能体的结果。
func (a *app) decision(t *testing.T) interfaces.Decision {
	t.Helper()
	require.NotEmpty(t, a.w.Flow.Decisions)
	return a.w.Flow.Decisions[len(a.w.Flow.Decisions)-1]
}

func create(title string) map[string]any {
	return map[string]any{"operation": "create", "title": title, "message": "查一下资料", "lead_agent_id": "helper", "mode": "react"}
}

// dispatch 在新会话里派发一个子会话，返回来源会话、来源任务和子会话的任务。
func (a *app) dispatch(t *testing.T) (originID, originRun string, child interfaces.RunRecord) {
	t.Helper()
	originID, started := a.start(t, text("分头查资料"))
	a.request(t, started.Run.ID, requestID, create("查资料"))
	require.True(t, a.decision(t).Approved, a.decision(t).Reason)
	return originID, started.Run.ID, a.run(t, a.decision(t).Result["run_id"].(string))
}

func (a *app) settle(t *testing.T, runID string, result interfaces.RunSnapshot) {
	t.Helper()
	a.w.Flow.Stream, a.w.Flow.StreamErr, a.w.Flow.Result = finishedStream(), nil, result
	require.NoError(t, a.tracker.Follow(t.Context(), runID))
}

func (a *app) dispatchCard(t *testing.T, conversationID string) map[string]any {
	t.Helper()
	return a.message(t, ident.Derive("dispatch-card", conversationID)).Metadata["dispatch"].(map[string]any)
}

// results 返回送回会话的结果。
func (a *app) results(conversationID string) []interfaces.MessageRecord {
	var found []interfaces.MessageRecord
	for _, one := range a.w.Messages.All() {
		if one.ConversationID == conversationID && one.Metadata["source"] == chat.SourceResult {
			found = append(found, one)
		}
	}
	return found
}

func TestDispatchCreatesAnIndependentConversation(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	child, err := a.Conversations.Get(t.Context(), user, childID(requestID))
	require.NoError(t, err)
	assert.True(t, child.Dispatched())
	assert.Equal(t, origin, child.OriginID())
	assert.Equal(t, "helper", child.LeadAgentID())
	assert.Equal(t, "managed", child.WorkspaceID(), "和来源会话使用同一个工作目录")
	assert.Equal(t, child.ID(), run.ConversationID)
	assert.Equal(t, chat.SourceLead, a.message(t, run.MessageID).Metadata["source"])
	assert.Contains(t, a.dispatched, run.ID)
	assert.Equal(t, "pending", a.dispatchCard(t, child.ID())["status"])

	// 后台重新处理同一个请求时，不会重复创建。
	a.request(t, originRun, requestID, create("查资料"))
	assert.Equal(t, run.ID, a.decision(t).Result["run_id"])
	assert.Len(t, a.w.Runs.All(), 2)
	assert.Len(t, a.w.Conversations.All(), 2)
}

func TestHandledRequestIsSkipped(t *testing.T) {
	a := newApp(t)
	_, originRun, _ := a.dispatch(t)
	delete(a.w.Flow.Questions, requestID)
	before := len(a.w.Flow.Decisions)
	require.Error(t, a.tracker.Follow(t.Context(), originRun))
	assert.Len(t, a.w.Flow.Decisions, before)
}

func TestDispatchPermissionsOfARun(t *testing.T) {
	a := newApp(t)
	origin, _, run := a.dispatch(t)
	a.settle(t, run.ID, finished("查到了"))
	last := a.w.Flow.Started[len(a.w.Flow.Started)-1]
	assert.Equal(t, run.ID, last.Run.ID)
	assert.False(t, last.AllowDispatch, "子会话不能再派发")
	assert.Equal(t, []interfaces.PeerConversation{{ID: origin, Title: chat.DefaultTitle, Lead: true, Running: true}}, last.Peers)

	started, err := a.StartTask(t.Context(), user, flow.Start{ConversationID: origin,
		Draft: chat.MessageDraft{ConversationID: origin, Parts: text("继续")}})
	require.NoError(t, err)
	a.settle(t, started.Run.ID, finished("好"))
	last = a.w.Flow.Started[len(a.w.Flow.Started)-1]
	assert.True(t, last.AllowDispatch)
	assert.Equal(t, []interfaces.PeerConversation{{ID: childID(requestID), Title: "查资料"}}, last.Peers)
}

func TestResultWakesTheLeadAgent(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, originRun, finished("已经派发"))
	a.settle(t, run.ID, finished(strings.Repeat("长", 9000)))

	results := a.results(origin)
	require.Len(t, results, 1)
	body := results[0].Parts[0].Text
	assert.Contains(t, body, "【子会话结果】查资料（conversation_id: "+childID(requestID)+"）")
	assert.Contains(t, body, "已截断")
	assert.Less(t, len([]rune(body)), 8300)
	assert.Equal(t, "finished", results[0].Metadata["result"].(map[string]any)["status"])
	require.NotEmpty(t, results[0].RunID, "唤醒主智能体")
	assert.Equal(t, origin, a.run(t, results[0].RunID).ConversationID)
	assert.Equal(t, "finished", a.dispatchCard(t, childID(requestID))["status"])
	assert.Equal(t, run.ID, a.dispatchCard(t, childID(requestID))["run_id"])
}

func TestFailedChildReportsTheReason(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, originRun, finished("已经派发"))
	a.settle(t, run.ID, interfaces.RunSnapshot{Status: interfaces.RunFailed, Error: "模型服务不可用"})
	require.Len(t, a.results(origin), 1)
	assert.Contains(t, a.results(origin)[0].Parts[0].Text, "没有完成：模型服务不可用")
}

func TestResultIsNotReturned(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, originRun, finished("已经派发"))
	a.settle(t, run.ID, interfaces.RunSnapshot{Status: interfaces.RunCancelled})
	assert.Equal(t, "cancelled", a.dispatchCard(t, childID(requestID))["status"])

	// 用户自己在子会话里发的消息，结果只留在子会话。
	started, err := a.StartTask(t.Context(), user, flow.Start{ConversationID: childID(requestID),
		Draft: chat.MessageDraft{ConversationID: childID(requestID), Parts: text("我来问一句")}})
	require.NoError(t, err)
	a.settle(t, started.Run.ID, finished("好"))
	assert.Equal(t, "finished", a.dispatchCard(t, childID(requestID))["status"])
	assert.Empty(t, a.results(origin))
}

func TestResultIsHeldAfterTheUserStops(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	_, err := a.Tasks.Cancel(t.Context(), user, originRun)
	require.NoError(t, err)
	a.settle(t, originRun, interfaces.RunSnapshot{Status: interfaces.RunCancelled})
	a.settle(t, run.ID, finished("查到了"))
	require.Len(t, a.results(origin), 1)
	assert.Empty(t, a.results(origin)[0].RunID, "用户停止以后不自动继续")
}

func TestResultsStopWakingAfterManyRounds(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, originRun, finished("已经派发"))
	for i := range 20 {
		_, err := a.PostMessage(t.Context(), user, chat.MessageDraft{ConversationID: origin, Parts: text("结果"),
			ClientID: fmt.Sprint(i), Source: chat.SourceResult})
		require.NoError(t, err)
	}
	a.settle(t, run.ID, finished("查到了"))
	assert.Empty(t, a.results(origin)[20].RunID)
}

func TestLeadAgentContinuesTheConversation(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, run.ID, finished(strings.Repeat("长", 9000)))
	a.request(t, originRun, "d2", map[string]any{"operation": "send", "conversation_id": childID(requestID), "message": "补充例子"})
	require.True(t, a.decision(t).Approved, a.decision(t).Reason)
	assert.Equal(t, false, a.decision(t).Result["queued"])
	next := a.run(t, a.decision(t).Result["run_id"].(string))
	assert.Equal(t, "补充例子", next.Prompt)
	a.settle(t, next.ID, finished("补充好了"))
	assert.Len(t, a.results(origin), 2)

	a.request(t, originRun, "d3", map[string]any{"operation": "read", "conversation_id": childID(requestID), "count": 4})
	result := a.decision(t).Result
	assert.Equal(t, "idle", result["status"])
	messages := result["messages"].([]any)
	require.Len(t, messages, 4)
	assert.Equal(t, "主智能体", messages[0].(map[string]any)["from"])
	assert.Equal(t, true, messages[1].(map[string]any)["truncated"])

	a.request(t, originRun, "d4", map[string]any{"operation": "read", "conversation_id": childID(requestID),
		"message_id": messages[1].(map[string]any)["message_id"], "offset": 8500})
	assert.Equal(t, strings.Repeat("长", 500), a.decision(t).Result["content"])
}

func TestResultIsQueuedWhileTheLeadAgentWorks(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, run.ID, finished("查到了"))
	results := a.results(origin)
	require.Len(t, results, 1)
	assert.Equal(t, []string{chat.StatusQueued, originRun}, []string{results[0].Status, results[0].RunID})
	assert.Equal(t, chat.SourceResult, a.w.Flow.Sent[len(a.w.Flow.Sent)-1].Source)
	_, err := a.WithdrawMessage(t.Context(), user, results[0].ID)
	require.ErrorContains(t, err, "不能撤回")

	// 没有读到时，任务结束后成为下一轮。
	a.settle(t, originRun, finished("已经派发"))
	next := a.results(origin)[0].RunID
	require.NotEqual(t, originRun, next)
	assert.Contains(t, a.run(t, next).Prompt, "【子会话结果】查资料")
}

func TestUnreadResultStaysInHistory(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, run.ID, finished("查到了"))
	a.settle(t, originRun, interfaces.RunSnapshot{Status: interfaces.RunFailed, Error: "模型服务不可用"})
	require.Equal(t, chat.StatusUndelivered, a.results(origin)[0].Status)
	started := a.say(t, origin, "继续")
	a.settle(t, started.Run.ID, finished("好"))
	last := a.w.Flow.Started[len(a.w.Flow.Started)-1]
	assert.Contains(t, fmt.Sprint(last.History), "查到了")
}

func TestUnreadLeadMessage(t *testing.T) {
	for status, want := range map[string]int{interfaces.RunFinished: 0, interfaces.RunFailed: 1} {
		t.Run(status, func(t *testing.T) {
			a := newApp(t)
			origin, originRun, run := a.dispatch(t)
			a.settle(t, run.ID, finished("查到了"))
			before := len(a.results(origin))
			mine := a.say(t, childID(requestID), "我来问一句")
			a.request(t, originRun, "d2", map[string]any{"operation": "send", "conversation_id": childID(requestID), "message": "补充例子"})
			require.True(t, a.decision(t).Approved, a.decision(t).Reason)
			assert.Equal(t, true, a.decision(t).Result["queued"])
			assert.Equal(t, mine.Run.ID, a.decision(t).Result["run_id"])

			// 完成时由下一轮处理，结果到时再送回；失败时要让主智能体知道。
			a.settle(t, mine.Run.ID, interfaces.RunSnapshot{Status: status, Final: "好", Error: "出错"})
			assert.Len(t, a.results(origin), before+want)
		})
	}
}

func TestRefusedRequests(t *testing.T) {
	a := newApp(t)
	_, originRun, _ := a.dispatch(t)
	other := a.conversation(t, chat.ConversationDraft{Title: "别的会话"})
	for id, item := range map[string]struct {
		request map[string]any
		reason  string
	}{
		"其他会话":  {map[string]any{"operation": "send", "conversation_id": other, "message": "x"}, "没有这个会话"},
		"不存在":   {map[string]any{"operation": "read", "conversation_id": "none"}, "没有这个会话"},
		"没有智能体": {map[string]any{"operation": "create", "title": "x", "message": "x", "lead_agent_id": "none"}, "智能体不存在"},
		"未知操作":  {map[string]any{"operation": "remove"}, "不支持的操作"},
	} {
		a.request(t, originRun, id, item.request)
		assert.False(t, a.decision(t).Approved, id)
		assert.Contains(t, a.decision(t).Reason, item.reason, id)
	}
	for i := range 5 {
		a.request(t, originRun, fmt.Sprint("more", i), create(fmt.Sprint("任务", i)))
	}
	assert.Contains(t, a.decision(t).Reason, "不能超过 5 个")
	assert.Len(t, a.w.Conversations.All(), 7)
}

func TestUnavailableServiceIsRetried(t *testing.T) {
	a := newApp(t)
	_, originRun, run := a.dispatch(t)
	a.w.Flow.ResolveErr = fault.New(fault.KindUnavailable, "智能体服务暂时不可用")
	a.request(t, originRun, requestID, create("查资料"))
	a.w.Flow.ResolveErr = nil
	a.request(t, originRun, requestID, create("查资料"))
	assert.Equal(t, run.ID, a.decision(t).Result["run_id"])
}

func TestDispatchRequestIsNotShownToTheUser(t *testing.T) {
	a := newApp(t)
	_, started := a.start(t, text("开始"))
	a.w.Flow.Questions["a"] = map[string]any{"confirmation_id": "a", "kind": task.KindConversation}
	a.w.Flow.Questions["b"] = map[string]any{"confirmation_id": "b", "kind": "approval"}
	items, err := a.Tasks.Confirmations(t.Context(), user, started.Run.ID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "b", items[0]["confirmation_id"])
}

func TestCardShowsWaiting(t *testing.T) {
	a := newApp(t)
	_, _, run := a.dispatch(t)
	a.w.Flow.Stream = []interfaces.StreamItem{emit("1", task.EventStarted, nil),
		emit("2", task.EventConfirmation, map[string]any{"confirmation_id": "x", "kind": "approval", "status": "pending"})}
	a.w.Flow.StreamErr = errors.New("disconnected")
	require.Error(t, a.tracker.Follow(t.Context(), run.ID))
	assert.Equal(t, chat.CardWaiting, a.dispatchCard(t, childID(requestID))["status"])
}

func TestSharedDirectoryIsDeletedLast(t *testing.T) {
	a := newApp(t)
	origin, originRun, run := a.dispatch(t)
	a.settle(t, originRun, finished("已经派发"))
	require.NoError(t, a.DeleteConversation(t.Context(), user, origin))
	assert.True(t, a.w.Flow.Workspaces["managed"], "子会话还在使用")
	child, err := a.Conversations.Get(t.Context(), user, childID(requestID))
	require.NoError(t, err)
	assert.False(t, child.Dispatched(), "变成普通会话")
	assert.Empty(t, child.OriginID())

	a.settle(t, run.ID, finished("查到了"))
	require.NoError(t, a.DeleteConversation(t.Context(), user, child.ID()))
	assert.False(t, a.w.Flow.Workspaces["managed"])
}
