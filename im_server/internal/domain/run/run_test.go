package run

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func apply(t *testing.T, r *Run, name, agentID, execution string, payload map[string]any) {
	t.Helper()
	r.Apply(Event{Name: name, AgentID: agentID, ExecutionID: execution, Payload: payload})
}

func TestCardsFollowEvents(t *testing.T) {
	r := &Run{LeadAgentID: "lead", Status: StatusPending}
	apply(t, r, EventStarted, "", "", nil)
	assert.Equal(t, StatusRunning, r.Status)
	apply(t, r, EventExecutionStarted, "lead", "e1", map[string]any{"agent_name": "主", "agent_type": "executor"})
	apply(t, r, EventExecutionStarted, "helper", "e2", map[string]any{"agent_name": "帮手", "parent_agent_id": "lead"})
	apply(t, r, EventExecutionStarted, "helper", "e3", nil)
	apply(t, r, "tool.called", "helper", "e2", map[string]any{"tool_name": "bash"})
	apply(t, r, EventConfirmation, "helper", "e2", map[string]any{"confirmation_id": "c1"})
	require.Len(t, r.Agents, 2)
	assert.True(t, r.Agents[0].Lead)
	helper := r.Agents[1]
	assert.Equal(t, "使用工具 bash", helper.Step)
	assert.Equal(t, []string{"c1"}, helper.Confirmations)

	apply(t, r, EventExecutionFinished, "helper", "e2", nil)
	assert.Equal(t, StatusRunning, r.Agents[1].Status, "同一个智能体还有别的步骤在执行")
	apply(t, r, EventExecutionFailed, "helper", "e3", map[string]any{"error": "出错"})
	apply(t, r, EventConfirmed, "helper", "", map[string]any{"confirmation_id": "c1"})
	assert.Equal(t, StatusFailed, r.Agents[1].Status)
	assert.Equal(t, "出错", r.Agents[1].Error)
	assert.Empty(t, r.Agents[1].Confirmations)
}

func TestSettleClosesOpenCards(t *testing.T) {
	r := &Run{Status: StatusCancelled, Agents: []Card{
		{AgentID: "a", Status: StatusRunning, Step: "思考中", Confirmations: []string{"c"}}, {AgentID: "b", Status: StatusFinished}}}
	r.Settle()
	assert.Equal(t, Card{AgentID: "a", Status: StatusCancelled}, r.Agents[0])
	assert.Equal(t, StatusFinished, r.Agents[1].Status)
}

func TestMergeKeepsCancelRequest(t *testing.T) {
	r := Run{CancelRequested: true, Plan: map[string]any{"steps": 1}}
	r.Merge(Snapshot{Status: StatusFinished})
	assert.True(t, r.CancelRequested)
	assert.NotEmpty(t, r.Plan)
	r.Merge(Snapshot{Status: StatusFailed})
	assert.Equal(t, StatusCancelled, r.Status)
}
