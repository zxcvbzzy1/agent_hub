package task

import (
	"slices"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
)

// 这里是任务业务对外的 JSON 格式，HTTP 接口和推送的事件共用。列表为空时输出 []，而不是 null。

// CardView 是一个智能体的卡片。
type CardView struct {
	AgentID       string   `json:"agent_id"`
	Name          string   `json:"agent_name"`
	Type          string   `json:"agent_type"`
	ParentAgentID string   `json:"parent_agent_id"`
	Temporary     bool     `json:"temporary"`
	Lead          bool     `json:"lead"`
	Status        string   `json:"status"`
	Step          string   `json:"step"`
	Error         string   `json:"error"`
	Executions    []string `json:"-"`
	Confirmations []string `json:"pending_confirmation_ids"`
}

// RunView 是任务。
type RunView struct {
	ID              string         `json:"run_id"`
	ConversationID  string         `json:"conversation_id"`
	MessageID       string         `json:"message_id"`
	Mode            string         `json:"mode"`
	Prompt          string         `json:"prompt"`
	LeadAgentID     string         `json:"lead_agent_id"`
	AvailableAgents []string       `json:"available_agent_ids"`
	RequiredAgents  []string       `json:"required_agent_ids"`
	WorkspaceID     string         `json:"workspace_id"`
	MemoryWrite     bool           `json:"memory_write_enabled"`
	Status          string         `json:"status"`
	CancelRequested bool           `json:"cancel_requested"`
	Final           string         `json:"final"`
	Error           string         `json:"error"`
	ErrorCode       string         `json:"error_code"`
	Plan            map[string]any `json:"plan"`
	Health          map[string]any `json:"execution_health"`
	Agents          []CardView     `json:"agents"`
	CreatedAt       clock.Seconds  `json:"created_at"`
	StartedAt       clock.Seconds  `json:"started_at"`
	FinishedAt      clock.Seconds  `json:"finished_at"`
	UpdatedAt       clock.Seconds  `json:"updated_at"`
}

// View 返回对外的格式。
func (r *Run) View() RunView {
	d := r.data
	cards := make([]CardView, 0, len(d.Agents))
	for _, item := range d.Agents {
		view := CardView(item)
		view.Confirmations = present(view.Confirmations)
		cards = append(cards, view)
	}
	return RunView{ID: d.ID, ConversationID: d.ConversationID, MessageID: d.MessageID, Mode: d.Mode, Prompt: d.Prompt,
		LeadAgentID: d.LeadAgentID, AvailableAgents: present(d.AvailableAgents), RequiredAgents: present(d.RequiredAgents),
		WorkspaceID: d.WorkspaceID, MemoryWrite: d.MemoryWrite, Status: d.Status, CancelRequested: d.CancelRequested,
		Final: d.Final, Error: d.Error, ErrorCode: d.ErrorCode, Plan: d.Plan, Health: d.Health, Agents: cards,
		CreatedAt: d.CreatedAt, StartedAt: d.StartedAt, FinishedAt: d.FinishedAt, UpdatedAt: d.UpdatedAt}
}

// Waiting 判断是不是正在等待用户审批或回答。
func (r *Run) Waiting() bool {
	return r.Active() && slices.ContainsFunc(r.data.Agents, func(one interfaces.CardRecord) bool { return len(one.Confirmations) > 0 })
}

// StreamItem 是运行事件流里的一项。
type StreamItem = interfaces.StreamItem

// StreamKind 是一项的类型。
type StreamKind = interfaces.StreamKind

// 运行事件流里一项的类型。
const (
	StreamEvent      = interfaces.StreamEvent
	StreamReset      = interfaces.StreamReset
	StreamReady      = interfaces.StreamReady
	StreamCheckpoint = interfaces.StreamCheckpoint
)

// Answer 是用户对一个问题的回答。
type Answer struct {
	QuestionID string   `json:"question_id"`
	Selected   []string `json:"selected_option_ids"`
	Text       string   `json:"text"`
}
