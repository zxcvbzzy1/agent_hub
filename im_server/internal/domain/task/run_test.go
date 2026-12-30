package task

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/infra/interfaces"
)

func apply(t *testing.T, r *Run, name, agentID, execution string, payload map[string]any) {
	t.Helper()
	r.apply(runEvent{Name: name, AgentID: agentID, ExecutionID: execution, Payload: payload})
}

func TestCardsFollowEvents(t *testing.T) {
	r := &Run{data: interfaces.RunRecord{LeadAgentID: "lead", Status: interfaces.RunPending}}
	apply(t, r, EventStarted, "", "", nil)
	assert.Equal(t, interfaces.RunRunning, r.data.Status)
	apply(t, r, EventExecutionStarted, "lead", "e1", map[string]any{"agent_name": "主", "agent_type": "executor"})
	apply(t, r, EventExecutionStarted, "helper", "e2", map[string]any{"agent_name": "帮手", "parent_agent_id": "lead"})
	apply(t, r, EventExecutionStarted, "helper", "e3", nil)
	apply(t, r, "tool.called", "helper", "e2", map[string]any{"tool_name": "bash"})
	apply(t, r, EventConfirmation, "helper", "e2", map[string]any{"confirmation_id": "c1"})
	require.Len(t, r.data.Agents, 2)
	assert.True(t, r.data.Agents[0].Lead)
	helper := r.data.Agents[1]
	assert.Equal(t, "使用工具 bash", helper.Step)
	assert.Equal(t, []string{"c1"}, helper.Confirmations)

	apply(t, r, EventExecutionFinished, "helper", "e2", nil)
	assert.Equal(t, interfaces.RunRunning, r.data.Agents[1].Status, "同一个智能体还有别的步骤在执行")
	apply(t, r, EventExecutionFailed, "helper", "e3", map[string]any{"error": "出错"})
	apply(t, r, EventConfirmed, "helper", "", map[string]any{"confirmation_id": "c1"})
	assert.Equal(t, interfaces.RunFailed, r.data.Agents[1].Status)
	assert.Equal(t, "出错", r.data.Agents[1].Error)
	assert.Empty(t, r.data.Agents[1].Confirmations)
}

func TestSettleClosesOpenCards(t *testing.T) {
	r := &Run{data: interfaces.RunRecord{Status: interfaces.RunRunning, Agents: []interfaces.CardRecord{
		{AgentID: "a", Status: interfaces.RunRunning, Step: "思考中", Confirmations: []string{"c"}},
		{AgentID: "b", Status: interfaces.RunFinished}}}}
	r.settle(interfaces.RunSnapshot{Status: interfaces.RunCancelled}, 9)
	assert.Equal(t, interfaces.CardRecord{AgentID: "a", Status: interfaces.RunCancelled}, r.data.Agents[0])
	assert.Equal(t, interfaces.RunFinished, r.data.Agents[1].Status)
	assert.EqualValues(t, 9, r.data.FinishedAt)
}

func TestSettleKeepsCancelRequest(t *testing.T) {
	r := &Run{data: interfaces.RunRecord{CancelRequested: true, Plan: map[string]any{"steps": 1}}}
	r.settle(interfaces.RunSnapshot{Status: interfaces.RunFinished}, 1)
	assert.True(t, r.data.CancelRequested)
	assert.NotEmpty(t, r.data.Plan)
	r.settle(interfaces.RunSnapshot{Status: interfaces.RunFailed}, 1)
	assert.Equal(t, interfaces.RunCancelled, r.Status(), "取消之后才出现的失败算作取消")
}

func TestJSONNeverContainsNullLists(t *testing.T) {
	data, err := json.Marshal((&Run{data: interfaces.RunRecord{Agents: []interfaces.CardRecord{{AgentID: "lead"}}}}).View())
	require.NoError(t, err)
	require.Contains(t, string(data), `"pending_confirmation_ids":[]`)
	require.Contains(t, string(data), `"required_agent_ids":[]`)

	data, err = json.Marshal((&Run{}).View())
	require.NoError(t, err)
	require.Contains(t, string(data), `"agents":[]`)
}
