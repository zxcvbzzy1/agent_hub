package run

import (
	"slices"
	"strings"
)

// Card 是一个智能体在任务里的状态，界面用它显示智能体卡片。
type Card struct {
	AgentID       string `json:"agent_id"`
	Name          string `json:"agent_name"`
	Type          string `json:"agent_type"`
	ParentAgentID string `json:"parent_agent_id"`
	Temporary     bool   `json:"temporary"`
	Lead          bool   `json:"lead"`
	Status        Status `json:"status"`
	Step          string `json:"step"`
	Error         string `json:"error"`
	// Executions 是正在进行的执行。同一个智能体可能同时执行多个步骤。
	Executions []string `json:"-"`
	// Confirmations 是等待用户处理的审批和提问。
	Confirmations []string `json:"pending_confirmation_ids"`
}

// 会改变任务或卡片的事件。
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

// Terminal 判断事件是否表示运行结束。
func (e Event) Terminal() bool { return e.Name == EventFinished || e.Name == EventFailed }

func (e Event) text(key string) string {
	value, _ := e.Payload[key].(string)
	return value
}

// Apply 把一条事件合并到任务，返回界面是否需要更新。
func (r *Run) Apply(e Event) bool {
	switch {
	case e.Name == EventStarted:
		r.Status = StatusRunning
		return true
	case e.Name == eventTaskUpdated:
		return r.applyTask(e)
	case strings.HasPrefix(e.Name, "plan."):
		r.applyPlan(e)
		return true
	}
	return e.AgentID != "" && r.applyCard(e)
}

func (r *Run) applyTask(e Event) bool {
	if status := Status(e.text("status")); status == StatusRunning {
		r.Status = status
	}
	if health, ok := e.Payload["execution_health"].(map[string]any); ok {
		r.Health = health
	}
	return true
}

func (r *Run) applyPlan(e Event) {
	if plan, ok := e.Payload["plan"].(map[string]any); ok && len(plan) > 0 {
		r.Plan = plan
	}
	step, _ := e.Payload["step"].(map[string]any)
	executor, _ := step["executor_id"].(string)
	title, _ := step["title"].(string)
	if e.Name == eventStepStarted && executor != "" {
		r.card(executor).Step = clip(title)
	}
}

func (r *Run) applyCard(e Event) bool {
	switch e.Name {
	case EventExecutionStarted:
		card := r.card(e.AgentID)
		card.identify(e, r.LeadAgentID)
		card.Status, card.Error = StatusRunning, ""
		if !slices.Contains(card.Executions, e.ExecutionID) {
			card.Executions = append(card.Executions, e.ExecutionID)
		}
	case EventExecutionFinished, EventExecutionFailed, EventExecutionStopped:
		r.card(e.AgentID).finish(e)
	case EventConfirmation:
		card := r.card(e.AgentID)
		if id := e.text("confirmation_id"); !slices.Contains(card.Confirmations, id) {
			card.Confirmations = append(card.Confirmations, id)
		}
	case EventConfirmed:
		card, id := r.card(e.AgentID), e.text("confirmation_id")
		card.Confirmations = slices.DeleteFunc(card.Confirmations, func(item string) bool { return item == id })
	case eventToolReasoning, eventModelStarted:
		return r.card(e.AgentID).think(e)
	default:
		if !strings.HasSuffix(e.Name, ".called") {
			return false
		}
		r.card(e.AgentID).Step = clip("使用工具 " + e.text("tool_name"))
	}
	return true
}

// card 返回指定智能体的卡片，没有时新建。
func (r *Run) card(agentID string) *Card {
	for i := range r.Agents {
		if r.Agents[i].AgentID == agentID {
			return &r.Agents[i]
		}
	}
	r.Agents = append(r.Agents, Card{AgentID: agentID, Name: agentID, Status: StatusPending})
	return &r.Agents[len(r.Agents)-1]
}

func (c *Card) identify(e Event, leadID string) {
	if name := e.text("agent_name"); name != "" {
		c.Name = name
	}
	c.Type, c.ParentAgentID = e.text("agent_type"), e.text("parent_agent_id")
	c.Temporary, _ = e.Payload["temporary"].(bool)
	c.Lead = c.AgentID == leadID
}

func (c *Card) finish(e Event) {
	c.Executions = slices.DeleteFunc(c.Executions, func(id string) bool { return id == e.ExecutionID })
	if len(c.Executions) > 0 {
		return
	}
	switch e.Name {
	case EventExecutionFinished:
		c.Status = StatusFinished
	case EventExecutionFailed:
		c.Status, c.Error = StatusFailed, e.text("error")
	default:
		c.Status = StatusCancelled
	}
	c.Step = ""
}

func (c *Card) think(e Event) bool {
	step := "思考中"
	if reason := e.text("reasoning"); reason != "" {
		step = clip(reason)
	}
	changed := c.Step != step
	c.Step = step
	return changed
}

// Settle 在任务结束后关闭还显示为进行中的卡片。
func (r *Run) Settle() {
	for i := range r.Agents {
		card := &r.Agents[i]
		card.Executions, card.Confirmations, card.Step = nil, nil, ""
		if card.Status.Active() {
			card.Status = r.Status
		}
	}
}

func clip(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= maxStep {
		return string(runes)
	}
	return string(runes[:maxStep]) + "…"
}
