// Package run 定义任务。一条消息启动一个任务，对应 agent_flow 里的一次运行。
package run

import (
	"encoding/json"

	"agenthub/internal/shared/clock"
)

// Mode 是任务的执行方式。
type Mode string

// react 由主智能体边想边做；plan 先列出计划，再逐步执行。
const (
	ModeReact Mode = "react"
	ModePlan  Mode = "plan"
)

// Valid 判断执行方式是否支持。
func (m Mode) Valid() bool { return m == ModeReact || m == ModePlan }

// Status 是任务的状态。
type Status string

// 任务的全部状态，后三种是结束状态。
const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusFinished  Status = "finished"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// Active 判断任务是否还在进行。
func (s Status) Active() bool { return s == StatusPending || s == StatusRunning }

// Run 是一个任务。
type Run struct {
	ID              string         `json:"run_id"`
	ConversationID  string         `json:"conversation_id"`
	MessageID       string         `json:"message_id"`
	OwnerID         string         `json:"-"`
	Mode            Mode           `json:"mode"`
	Prompt          string         `json:"prompt"`
	LeadAgentID     string         `json:"lead_agent_id"`
	AvailableAgents []string       `json:"available_agent_ids"`
	RequiredAgents  []string       `json:"required_agent_ids"`
	WorkspaceID     string         `json:"workspace_id"`
	MemoryWrite     bool           `json:"memory_write_enabled"`
	Status          Status         `json:"status"`
	CancelRequested bool           `json:"cancel_requested"`
	Final           string         `json:"final"`
	Error           string         `json:"error"`
	ErrorCode       string         `json:"error_code"`
	Plan            map[string]any `json:"plan"`
	Health          map[string]any `json:"execution_health"`
	Agents          []Card         `json:"agents"`
	Launched        bool           `json:"-"`
	Cursor          string         `json:"-"`
	CreatedAt       clock.Seconds  `json:"created_at"`
	StartedAt       clock.Seconds  `json:"started_at"`
	FinishedAt      clock.Seconds  `json:"finished_at"`
	UpdatedAt       clock.Seconds  `json:"updated_at"`
}

// Snapshot 是 agent_flow 里保存的运行结果。
type Snapshot struct {
	Status          Status
	Final           string
	Error           string
	ErrorCode       string
	CancelRequested bool
	Plan            map[string]any
	Health          map[string]any
	StartedAt       clock.Seconds
	FinishedAt      clock.Seconds
}

// Merge 用运行结果更新任务。
func (r *Run) Merge(s Snapshot) {
	r.Status, r.Final, r.Error, r.ErrorCode = s.Status, s.Final, s.Error, s.ErrorCode
	r.CancelRequested = r.CancelRequested || s.CancelRequested
	if r.CancelRequested && r.Status == StatusFailed {
		r.Status = StatusCancelled // 取消之后才出现的失败，对用户来说就是已经取消
	}
	if len(s.Plan) > 0 {
		r.Plan = s.Plan
	}
	r.Health, r.StartedAt, r.FinishedAt = s.Health, s.StartedAt, s.FinishedAt
}

// HistoryItem 是发给智能体的一条历史消息。
type HistoryItem struct {
	Role    string
	Content string
}

// InputFile 是发给智能体的文件，内容要先上传。
type InputFile struct {
	FileID string
	SHA256 string
}

// StartRequest 是启动一次运行所需的全部内容。
type StartRequest struct {
	Run           Run
	Prompt        string
	UserQuestion  string
	History       []HistoryItem
	PinnedContext []string
	Files         []InputFile
}

// Event 是运行过程中的一条事件。
type Event struct {
	ID          string         `json:"event_id"`
	RunID       string         `json:"run_id"`
	Name        string         `json:"name"`
	AgentID     string         `json:"agent_id"`
	ExecutionID string         `json:"execution_id"`
	Payload     map[string]any `json:"payload"`
	CreatedAt   clock.Seconds  `json:"created_at"`
}

// StreamKind 是运行事件流里一项的类型。
type StreamKind int

// Reset 表示之前收到的内容作废；Ready 表示历史已经发完；Checkpoint 只更新游标。
const (
	StreamEvent StreamKind = iota
	StreamReset
	StreamReady
	StreamCheckpoint
)

// StreamItem 是运行事件流里的一项。
type StreamItem struct {
	Kind   StreamKind
	Cursor string
	Event  Event
}

// Answer 是用户对一个问题的回答。
type Answer struct {
	QuestionID string   `json:"question_id"`
	Selected   []string `json:"selected_option_ids"`
	Text       string   `json:"text"`
}

// Question 是智能体的提问，字段与 agent_flow 的确认记录一致。
type Question struct {
	ID        string          `json:"confirmation_id"`
	RunID     string          `json:"run_id"`
	Kind      string          `json:"kind"`
	Status    string          `json:"status"`
	AgentID   string          `json:"agent_id"`
	CreatedAt clock.Seconds   `json:"created_at"`
	Questions []QuestionItem  `json:"questions"`
	Answer    *QuestionAnswer `json:"answer"`
}

// QuestionItem 是一次提问里的一个问题。
type QuestionItem struct {
	ID       string `json:"id"`
	Question string `json:"question"`
}

// QuestionAnswer 是 agent_flow 校验后的回答。
type QuestionAnswer struct {
	Answers     []AnswerView   `json:"answers"`
	Attachments []AnsweredFile `json:"attachments"`
}

// AnswerView 是一个问题的回答，选项已经换成文字。
type AnswerView struct {
	Question string   `json:"question"`
	Selected []string `json:"selected_options"`
	Text     string   `json:"text"`
}

// AnsweredFile 是回答里附带的文件。
type AnsweredFile struct {
	FileID string `json:"file_id"`
}

// KindQuestion 是提问的 kind 取值，其他确认是工具审批。
const KindQuestion = "question"

// QuestionPending 是还没有回答的问题的状态。
const QuestionPending = "pending"

// ParseQuestion 解析确认记录。
func ParseQuestion(item map[string]any) (Question, error) {
	var question Question
	raw, err := json.Marshal(item)
	if err == nil {
		err = json.Unmarshal(raw, &question)
	}
	return question, err
}
