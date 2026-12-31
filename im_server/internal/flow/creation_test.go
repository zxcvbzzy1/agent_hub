package flow_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

const proposalID = "p1"

func proposal() map[string]any {
	return map[string]any{
		"agent": map[string]any{"name": "周报助手", "agent_type": "executor", "model_kind": "llm", "tool_names": []any{"file"},
			"tags": []any{"写作"}},
		"conversation": map[string]any{"title": "周报", "mode": "react", "message": "写本周周报"},
	}
}

// propose 启动任务，并让智能体提出创建方案。
func (a *app) propose(t *testing.T, item map[string]any) (conversationID, runID string) {
	t.Helper()
	conversationID, started := a.start(t, text("帮我建一个写周报的智能体"))
	a.w.Flow.Questions[proposalID] = map[string]any{"confirmation_id": proposalID, "status": "pending"}
	a.sync(t, started.Run.ID, "human.confirmation.requested", item)
	return conversationID, started.Run.ID
}

// sync 让后台收到一条方案事件，然后断开。
func (a *app) sync(t *testing.T, runID, name string, item map[string]any) {
	t.Helper()
	payload := map[string]any{"confirmation_id": proposalID, "run_id": runID, "agent_id": task.AssistantID, "kind": task.KindCreation,
		"status": "pending", "created_at": 1}
	for key, value := range item {
		payload[key] = value
	}
	a.w.Flow.Stream, a.w.Flow.StreamErr = []interfaces.StreamItem{emit("1", task.EventStarted, nil), emit(name, name, payload)},
		errors.New("disconnected")
	require.Error(t, a.tracker.Follow(t.Context(), runID))
}

func (a *app) card(t *testing.T) map[string]any {
	t.Helper()
	card := a.message(t, ident.Derive("creation-card", proposalID))
	assert.Equal(t, chat.SourceCreation, card.Metadata["source"])
	return card.Metadata["creation"].(map[string]any)
}

func plan() task.Plan {
	return task.Plan{Agent: &task.AgentPlan{Name: "日报助手", ToolNames: []string{"file"}, Tags: []string{"写作"}},
		Conversation: &task.ConversationPlan{Title: "日报", Mode: "react", Message: "写今天的日报"}}
}

func TestConfirmCreation(t *testing.T) {
	a := newApp(t)
	origin, runID := a.propose(t, map[string]any{"proposal": proposal()})
	assert.Equal(t, task.CreationPending, a.card(t)["status"])
	assert.Equal(t, "建议新建智能体「周报助手」和会话「周报」", a.message(t, ident.Derive("creation-card", proposalID)).Parts[0].Text)

	created, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, plan())
	require.NoError(t, err)
	assert.Equal(t, task.CreationCreated, created.Status)
	assert.Equal(t, "日报助手", created.Result.Agent.Name)
	agent := a.w.Flow.Agents[len(a.w.Flow.Agents)-1]
	assert.Equal(t, []string{"ask_user", "file"}, agent.ToolNames)
	assert.Equal(t, task.TypeExecutor, agent.Type)

	conversation, err := a.Conversations.Get(t.Context(), user, created.Result.Conversation.ID)
	require.NoError(t, err)
	assert.Equal(t, agent.ID, conversation.LeadAgentID())
	assert.True(t, conversation.Dispatched())
	assert.Equal(t, origin, conversation.OriginID())
	run := a.run(t, created.Result.Conversation.RunID)
	assert.Equal(t, agent.ID, run.LeadAgentID)
	assert.Equal(t, "写今天的日报", run.Prompt)
	assert.Equal(t, chat.SourceLead, a.message(t, run.MessageID).Metadata["source"])
	assert.Contains(t, a.dispatched, run.ID)
	assert.Equal(t, "pending", a.dispatchCard(t, conversation.ID())["status"])

	require.Len(t, a.w.Flow.Decisions, 1)
	assert.Equal(t, "日报助手", a.w.Flow.Decisions[0].Result["agent"].(map[string]any)["name"])
	card := a.card(t)
	assert.Equal(t, task.CreationCreated, card["status"])
	assert.Equal(t, "日报助手", card["draft"].(map[string]any)["agent"].(map[string]any)["name"])

	// 重复确认和迟到的事件都不会再次创建，也不会改变卡片。
	again, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, task.Plan{Agent: &task.AgentPlan{Name: "别的"}})
	require.NoError(t, err)
	assert.Equal(t, created.Result, again.Result)
	a.sync(t, runID, "human.confirmation.requested", map[string]any{"proposal": proposal()})
	assert.Equal(t, card, a.card(t))
	assert.Len(t, a.w.Flow.Decisions, 1)
	assert.Len(t, a.w.Runs.All(), 2)
}

func TestCreatedConversationReturnsTheResult(t *testing.T) {
	a := newApp(t)
	origin, runID := a.propose(t, map[string]any{"proposal": proposal()})
	created, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, plan())
	require.NoError(t, err)
	assert.Equal(t, true, a.decision(t).Result["conversation"].(map[string]any)["dispatched"])
	a.settle(t, runID, finished("已经创建"))
	a.settle(t, created.Result.Conversation.RunID, finished("日报写好了"))

	results := a.results(origin)
	require.Len(t, results, 1)
	assert.Contains(t, results[0].Parts[0].Text, "日报写好了")
	assert.Equal(t, origin, a.run(t, results[0].RunID).ConversationID, "唤醒主智能体")
}

func TestFullAccessCreatesWithoutConfirmation(t *testing.T) {
	a := newApp(t)
	origin, started := a.start(t, text("帮我建一个写周报的智能体"))
	a.w.Flow.Questions[proposalID] = map[string]any{"confirmation_id": proposalID, "status": "pending"}
	propose := func() {
		a.sync(t, started.Run.ID, "human.confirmation.requested", map[string]any{"proposal": proposal()})
	}
	a.w.Flow.Permissions[origin] = interfaces.Permissions{FullAccess: true}
	propose()
	card := a.card(t)
	require.Equal(t, task.CreationCreated, card["status"], card["error"])
	assert.Equal(t, "周报助手", a.decision(t).Result["agent"].(map[string]any)["name"])
	child := card["result"].(map[string]any)["conversation"].(map[string]any)
	assert.Equal(t, "写本周周报", a.run(t, child["run_id"].(string)).Prompt)

	// 后台重新处理同一个事件时不会重复创建。
	propose()
	assert.Len(t, a.w.Flow.Decisions, 1)
	assert.Len(t, a.w.Runs.All(), 2)
}

func TestFullAccessKeepsTheCardWhenItFails(t *testing.T) {
	a := newApp(t)
	origin, started := a.start(t, text("帮我建一个写周报的智能体"))
	a.w.Flow.Permissions[origin] = interfaces.Permissions{FullAccess: true}
	a.w.Flow.Questions[proposalID] = map[string]any{"confirmation_id": proposalID, "status": "pending"}
	a.w.Flow.CreateErr = fault.Invalid("名称不能使用")
	a.sync(t, started.Run.ID, "human.confirmation.requested", map[string]any{"proposal": proposal()})
	assert.Equal(t, task.CreationPending, a.card(t)["status"])
	assert.Equal(t, "创建智能体失败：名称不能使用", a.card(t)["error"])

	a.w.Flow.CreateErr = nil
	created, err := a.ConfirmCreation(t.Context(), user, started.Run.ID, proposalID, plan())
	require.NoError(t, err, "用户修改后可以继续")
	assert.Equal(t, task.CreationCreated, created.Status)
}

func TestFullAccessRespectsTheLimits(t *testing.T) {
	a := newApp(t)
	origin, originRun, child := a.dispatch(t)
	for i := range 4 {
		a.request(t, originRun, fmt.Sprint("more", i), create(fmt.Sprint("任务", i)))
	}
	a.w.Flow.Permissions[origin] = interfaces.Permissions{FullAccess: true}
	a.w.Flow.Permissions[child.ConversationID] = interfaces.Permissions{FullAccess: true}
	a.w.Flow.Questions[proposalID] = map[string]any{"confirmation_id": proposalID, "status": "pending"}
	agents, decisions := len(a.w.Flow.Agents), len(a.w.Flow.Decisions)

	// 子会话不能再开会话，仍然由用户确认。
	a.sync(t, child.ID, "human.confirmation.requested", map[string]any{"proposal": proposal()})
	assert.Equal(t, task.CreationPending, a.card(t)["status"])
	assert.Len(t, a.w.Flow.Decisions, decisions)

	require.NoError(t, a.w.Messages.Delete(t.Context(), ident.Derive("creation-card", proposalID)))
	a.sync(t, originRun, "human.confirmation.requested", map[string]any{"proposal": proposal()})
	assert.False(t, a.decision(t).Approved)
	assert.Contains(t, a.decision(t).Reason, "不能超过 5 个")
	assert.Len(t, a.w.Flow.Agents, agents, "超过数量时什么都不创建")
}

func TestChildCreatesAnOrdinaryConversation(t *testing.T) {
	a := newApp(t)
	_, _, run := a.dispatch(t)
	a.w.Flow.Questions[proposalID] = map[string]any{"confirmation_id": proposalID, "status": "pending"}
	a.sync(t, run.ID, "human.confirmation.requested", map[string]any{"proposal": proposal()})
	created, err := a.ConfirmCreation(t.Context(), user, run.ID, proposalID, plan())
	require.NoError(t, err)
	conversation, err := a.Conversations.Get(t.Context(), user, created.Result.Conversation.ID)
	require.NoError(t, err)
	assert.False(t, conversation.Dispatched())
	assert.Equal(t, run.ConversationID, conversation.OriginID())
	first := a.message(t, a.run(t, created.Result.Conversation.RunID).MessageID)
	assert.Equal(t, chat.SourceAssistant, first.Metadata["source"])
}

func TestCreationContinuesAfterFailure(t *testing.T) {
	a := newApp(t)
	_, runID := a.propose(t, map[string]any{"proposal": proposal()})
	a.w.Flow.CreateErr = fault.Invalid("名称不能使用")
	_, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, plan())
	require.Error(t, err)
	assert.Equal(t, "创建智能体失败：名称不能使用", a.card(t)["error"])

	a.w.Flow.CreateErr, a.w.Flow.ResolveErr = nil, fault.New(fault.KindUnavailable, "智能体服务暂时不可用")
	_, err = a.ConfirmCreation(t.Context(), user, runID, proposalID, plan())
	require.Error(t, err)
	assert.Equal(t, "通知智能体失败：智能体服务暂时不可用", a.card(t)["error"])

	// 已经创建的部分不再改变。
	a.w.Flow.ResolveErr = nil
	changed := plan()
	changed.Agent.Name, changed.Conversation.Message = "改名", "改内容"
	created, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, changed)
	require.NoError(t, err)
	assert.Equal(t, "日报助手", created.Result.Agent.Name)
	assert.Empty(t, created.Error)
	assert.Len(t, a.w.Runs.All(), 2)
}

func TestCreationResumesWithoutSavedProgress(t *testing.T) {
	a := newApp(t)
	_, runID := a.propose(t, map[string]any{"proposal": proposal()})
	id := ident.Derive("creation-conversation", proposalID)
	_, err := a.CreateConversation(t.Context(), user, chat.ConversationDraft{ID: id, Title: "日报"})
	require.NoError(t, err)
	created, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, plan())
	require.NoError(t, err)
	assert.Equal(t, id, created.Result.Conversation.ID)
}

func TestConversationWithExistingAgent(t *testing.T) {
	a := newApp(t)
	_, runID := a.propose(t, map[string]any{"proposal": map[string]any{"agent": nil,
		"conversation": map[string]any{"title": "翻译", "lead_agent_id": "helper"}}})
	only := task.Plan{Conversation: &task.ConversationPlan{Title: "翻译"}}
	_, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, only)
	assert.Equal(t, "请选择负责会话的智能体", fault.MessageOf(err))
	only.Conversation.LeadAgentID = "helper"
	created, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, only)
	require.NoError(t, err)
	assert.Nil(t, created.Result.Agent)
	assert.Empty(t, created.Result.Conversation.RunID, "没有第一条消息时不启动任务")
}

func TestCreationCannotBeConfirmed(t *testing.T) {
	a := newApp(t)
	_, runID := a.propose(t, map[string]any{"proposal": proposal()})
	agents := len(a.w.Flow.Agents)
	for name, attempt := range map[string]func() error{
		"别人的任务": func() error {
			_, err := a.ConfirmCreation(t.Context(), "other", runID, proposalID, plan())
			return err
		},
		"没有的方案": func() error {
			_, err := a.ConfirmCreation(t.Context(), user, runID, "none", plan())
			return err
		},
		"缺少智能体": func() error {
			_, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, task.Plan{Conversation: plan().Conversation})
			return err
		},
	} {
		assert.Error(t, attempt(), name)
	}

	a.sync(t, runID, "human.confirmation.resolved", map[string]any{"proposal": proposal(), "status": "resolved",
		"approved": false, "reason": "不需要"})
	assert.Equal(t, task.CreationRejected, a.card(t)["status"])
	assert.Equal(t, "不需要", a.card(t)["reason"])
	delete(a.w.Flow.Questions, proposalID)
	_, err := a.ConfirmCreation(t.Context(), user, runID, proposalID, plan())
	assert.True(t, fault.Is(err, fault.KindConflict))
	assert.Len(t, a.w.Flow.Agents, agents)
}

func TestCreationIsClosedWithTheRun(t *testing.T) {
	a := newApp(t)
	_, runID := a.propose(t, map[string]any{"proposal": proposal()})
	a.w.Flow.Stream, a.w.Flow.StreamErr = finishedStream(), nil
	a.w.Flow.Result = finished("先不建")
	require.NoError(t, a.tracker.Follow(t.Context(), runID))
	card := a.card(t)
	assert.Equal(t, task.CreationRejected, card["status"])
	assert.Equal(t, "本次执行已结束", card["reason"])
}
