package task

import (
	"slices"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
)

// 会改变任务或卡片的运行事件，名称与 agent_flow 一致。
const (
	EventStarted           = "workflow.started"
	EventFinished          = "workflow.finished"
	EventFailed            = "workflow.failed"
	EventExecutionStarted  = "agent.execution.started"
	EventExecutionFinished = "agent.execution.finished"
	EventExecutionFailed   = "agent.execution.failed"
	EventExecutionStopped  = "agent.execution.cancelled"
	EventConfirmation      = "human.confirmation.requested"
	EventConfirmed         = "human.confirmation.resolved"
	eventTaskUpdated       = "task.updated"
	eventStepStarted       = "plan.step.started"
	eventToolReasoning     = "agent.tool.reasoning"
	eventModelStarted      = "llm.started"
)

const maxStep = 120

// runEvent 给运行事件加上读取方法。
type runEvent domain.RunEvent

// terminal 判断事件是否表示运行结束。
func (e runEvent) terminal() bool { return e.Name == EventFinished || e.Name == EventFailed }

// confirmation 判断事件是否与需要用户处理的事项有关。
func (e runEvent) confirmation() bool { return e.Name == EventConfirmation || e.Name == EventConfirmed }

func (e runEvent) isPlan() bool { return strings.HasPrefix(e.Name, "plan.") }

func (e runEvent) text(key string) string {
	value, _ := e.Payload[key].(string)
	return value
}

// visible 判断事件是否进入会话的事件流。模型输出和工具细节只在查看单个智能体时读取。
func (e runEvent) visible() bool {
	if e.Name == EventStarted || e.Name == "llm.call.updated" {
		return true
	}
	return slices.ContainsFunc([]string{"agent.execution.", "plan.", "human.confirmation.", "artifacts.", "context."},
		func(prefix string) bool { return strings.HasPrefix(e.Name, prefix) })
}

// card 是一个智能体在任务里的状态。
type card interfaces.CardRecord

// card 返回指定智能体的卡片，没有时新建。
func (r *Run) card(agentID string) *card {
	for i := range r.data.Agents {
		if r.data.Agents[i].AgentID == agentID {
			return (*card)(&r.data.Agents[i])
		}
	}
	r.data.Agents = append(r.data.Agents, interfaces.CardRecord{AgentID: agentID, Name: agentID, Status: interfaces.RunPending})
	return (*card)(&r.data.Agents[len(r.data.Agents)-1])
}

func (r *Run) applyCard(e runEvent) bool {
	switch e.Name {
	case EventExecutionStarted:
		r.card(e.AgentID).start(e, r.data.LeadAgentID)
	case EventExecutionFinished, EventExecutionFailed, EventExecutionStopped:
		r.card(e.AgentID).finish(e)
	case EventConfirmation:
		r.card(e.AgentID).wait(e.text("confirmation_id"))
	case EventConfirmed:
		r.card(e.AgentID).resolve(e.text("confirmation_id"))
	case eventToolReasoning, eventModelStarted:
		return r.card(e.AgentID).think(e.text("reasoning"))
	default:
		if !strings.HasSuffix(e.Name, ".called") {
			return false
		}
		r.card(e.AgentID).Step = clip(strings.TrimSpace("使用工具 "+e.text("tool_name")), maxStep)
	}
	return true
}

func (c *card) start(e runEvent, leadID string) {
	if name := e.text("agent_name"); name != "" {
		c.Name = name
	}
	c.Type, c.ParentAgentID = e.text("agent_type"), e.text("parent_agent_id")
	c.Temporary, _ = e.Payload["temporary"].(bool)
	c.Lead = c.AgentID == leadID
	c.Status, c.Error = interfaces.RunRunning, ""
	if !slices.Contains(c.Executions, e.ExecutionID) {
		c.Executions = append(c.Executions, e.ExecutionID)
	}
}

// finish 结束一次执行。同一个智能体还有别的步骤在执行时，卡片保持进行中。
func (c *card) finish(e runEvent) {
	c.Executions = slices.DeleteFunc(c.Executions, func(id string) bool { return id == e.ExecutionID })
	if len(c.Executions) > 0 {
		return
	}
	switch e.Name {
	case EventExecutionFinished:
		c.Status = interfaces.RunFinished
	case EventExecutionFailed:
		c.Status, c.Error = interfaces.RunFailed, e.text("error")
	default:
		c.Status = interfaces.RunCancelled
	}
	c.Step = ""
}

func (c *card) wait(id string) {
	if !slices.Contains(c.Confirmations, id) {
		c.Confirmations = append(c.Confirmations, id)
	}
}

func (c *card) resolve(id string) {
	c.Confirmations = slices.DeleteFunc(c.Confirmations, func(item string) bool { return item == id })
}

func (c *card) think(reason string) bool {
	step := "思考中"
	if reason != "" {
		step = clip(strings.TrimSpace(reason), maxStep)
	}
	changed := c.Step != step
	c.Step = step
	return changed
}

// settle 在任务结束后关闭卡片。
func (c *card) settle(status string) {
	c.Executions, c.Confirmations, c.Step = nil, nil, ""
	if active(c.Status) {
		c.Status = status
	}
}
