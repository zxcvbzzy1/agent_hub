// Package message 定义聊天消息。
package message

import (
	"strings"

	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

// MaxAttachments 是一条消息最多携带的附件数量。
const MaxAttachments = 10

// 发送方的类型。
const (
	SenderUser  = "user"
	SenderAgent = "agent"
)

// 消息的状态。用户消息的状态跟随它启动的任务。
const (
	StatusSent      = "sent"
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusFinished  = "finished"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// 内容的类型。
const (
	PartText     = "text"
	PartCode     = "code"
	PartDiff     = "diff"
	PartFile     = "file"
	PartArtifact = "artifact"
)

// metadata.source 的取值，表示系统写入的消息。
const (
	SourceReply    = "agent_reply"
	SourceQuestion = "human_question"
	SourceAnswer   = "human_answer"
)

// Part 是消息的一段内容。
type Part struct {
	Type        string         `json:"type"`
	Text        string         `json:"text,omitempty"`
	Language    string         `json:"language,omitempty"`
	URL         string         `json:"url,omitempty"`
	Name        string         `json:"name,omitempty"`
	MimeType    string         `json:"mime_type,omitempty"`
	Size        int64          `json:"size,omitempty"`
	ArtifactID  string         `json:"artifact_id,omitempty"`
	FileID      string         `json:"file_id,omitempty"`
	Diff        string         `json:"diff,omitempty"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// Message 是会话里的一条消息。
type Message struct {
	ID             string         `json:"message_id"`
	ConversationID string         `json:"conversation_id"`
	SenderType     string         `json:"sender_type"`
	SenderID       string         `json:"sender_id"`
	Parts          []Part         `json:"content_parts"`
	Mentions       []string       `json:"mentions"`
	ReplyTo        string         `json:"reply_to"`
	QuoteOf        string         `json:"quote_of"`
	RunID          string         `json:"run_id"`
	Status         string         `json:"status"`
	ClientID       string         `json:"client_message_id,omitempty"`
	Metadata       map[string]any `json:"metadata"`
	CreatedAt      clock.Seconds  `json:"created_at"`
	UpdatedAt      clock.Seconds  `json:"updated_at"`
}

// Draft 是用户提交的消息。ClientID 由前端生成，重复提交时返回已有的消息。
type Draft struct {
	ConversationID string
	Parts          []Part
	Mentions       []string
	ReplyTo        string
	QuoteOf        string
	ClientID       string
}

// Window 是向前翻页的一页消息，按时间升序。
type Window struct {
	Items   []Message
	HasMore bool
}

// Validate 检查用户提交的内容。文件的归属由文件用例检查。
func (d Draft) Validate() error {
	files := map[string]bool{}
	empty := true
	for _, part := range d.Parts {
		switch part.Type {
		case PartText, PartCode, PartDiff:
			empty = empty && strings.TrimSpace(part.Text+part.Diff) == ""
		case PartFile:
			if part.FileID == "" {
				return fault.Invalid("附件缺少 file_id")
			}
			if files[part.FileID] {
				return fault.Invalid("同一条消息不能重复引用同一文件")
			}
			files[part.FileID], empty = true, false
		default:
			return fault.Invalid("不支持的内容类型: " + part.Type)
		}
	}
	if empty {
		return fault.Invalid("消息内容不能为空")
	}
	if len(files) > MaxAttachments {
		return fault.Invalid("每条消息最多 10 个附件")
	}
	return nil
}

// SameAs 判断重复提交的内容是否与已保存的消息一致。
func (d Draft) SameAs(m Message) bool {
	if d.ConversationID != m.ConversationID || d.ReplyTo != m.ReplyTo || d.QuoteOf != m.QuoteOf ||
		len(d.Parts) != len(m.Parts) || strings.Join(d.Mentions, "\n") != strings.Join(m.Mentions, "\n") {
		return false
	}
	for i, part := range d.Parts {
		saved := m.Parts[i]
		if part.Type != saved.Type || part.Text != saved.Text || part.Diff != saved.Diff || part.FileID != saved.FileID {
			return false
		}
	}
	return true
}

// Text 返回消息里的文字内容。
func (m Message) Text() string {
	var chunks []string
	for _, part := range m.Parts {
		switch {
		case (part.Type == PartText || part.Type == PartCode) && part.Text != "":
			chunks = append(chunks, part.Text)
		case part.Type == PartDiff && part.Diff != "":
			chunks = append(chunks, part.Diff)
		}
	}
	return strings.TrimSpace(strings.Join(chunks, "\n\n"))
}

// FileIDs 返回附件的编号。
func (m Message) FileIDs() []string {
	var ids []string
	for _, part := range m.Parts {
		if part.Type == PartFile && part.FileID != "" {
			ids = append(ids, part.FileID)
		}
	}
	return ids
}

// Source 返回系统写入的消息来源，用户消息为空。
func (m Message) Source() string {
	source, _ := m.Metadata["source"].(string)
	return source
}

// Runnable 检查这条消息能不能启动任务。
func (m Message) Runnable() error {
	if m.SenderType != SenderUser {
		return fault.Invalid("只能对用户消息启动任务")
	}
	if m.Source() == SourceAnswer {
		return fault.Invalid("问答回答不能作为新任务执行")
	}
	return nil
}

// Action 是用户对消息的操作记录，例如复制和展开。
type Action struct {
	ID        string         `json:"action_id"`
	MessageID string         `json:"message_id"`
	Type      string         `json:"action_type"`
	ActorID   string         `json:"actor_id"`
	Payload   map[string]any `json:"payload"`
	CreatedAt clock.Seconds  `json:"created_at"`
}

// ValidActionType 判断操作类型是否支持。
func ValidActionType(value string) bool {
	switch value {
	case "reply", "quote", "copy", "expand", "apply_diff":
		return true
	}
	return false
}
