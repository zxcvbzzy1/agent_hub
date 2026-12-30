// Package conversation 定义会话，以及会话里智能体的设置。
package conversation

import (
	"strings"

	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

// DefaultTitle 是没有填写标题时使用的名称。
const DefaultTitle = "新对话"

const maxTitle = 200

// Conversation 是一个用户的会话。没有指定主智能体时使用默认主智能体；
// 没有指定成员时，主智能体可以请用户能看到的全部智能体。
type Conversation struct {
	ID             string        `json:"conversation_id"`
	Title          string        `json:"title"`
	OwnerID        string        `json:"created_by"`
	LeadAgentID    string        `json:"lead_agent_id"`
	MemberAgentIDs []string      `json:"member_agent_ids"`
	Mode           run.Mode      `json:"mode"`
	Workspace      Workspace     `json:"workspace"`
	MemoryWrite    bool          `json:"memory_write_enabled"`
	AvatarURL      string        `json:"avatar_url"`
	Pinned         bool          `json:"pinned"`
	PinnedAt       clock.Seconds `json:"pinned_at"`
	Archived       bool          `json:"archived"`
	ArchivedAt     clock.Seconds `json:"archived_at"`
	Deleting       bool          `json:"-"`
	CreatedAt      clock.Seconds `json:"created_at"`
	UpdatedAt      clock.Seconds `json:"updated_at"`
}

// Workspace 是会话的工作目录。没有指定已有目录时，使用系统为会话创建的目录。
type Workspace struct {
	// Path 是 agent_flow 所在机器上的已有目录，由用户指定。
	Path string `json:"path"`
	// CustomID 是 Path 登记后的编号；ManagedID 是系统创建的目录，第一次使用时才创建。
	CustomID  string `json:"-"`
	ManagedID string `json:"-"`
}

// ID 返回当前使用的目录编号，还没有创建时为空。
func (w Workspace) ID() string {
	if w.CustomID != "" {
		return w.CustomID
	}
	return w.ManagedID
}

// Draft 是新建会话的内容。CopyFrom 不为空时，没有填写的设置和收藏从那个会话复制。
type Draft struct {
	Title          string
	LeadAgentID    string
	MemberAgentIDs []string
	Mode           run.Mode
	WorkspacePath  string
	MemoryWrite    *bool
	AvatarURL      string
	CopyFrom       string
}

// Changes 是对会话的修改，nil 表示不变。
type Changes struct {
	Title          *string
	LeadAgentID    *string
	MemberAgentIDs *[]string
	Mode           *run.Mode
	WorkspacePath  *string
	MemoryWrite    *bool
	AvatarURL      *string
	Pinned         *bool
	Archived       *bool
}

// Summary 是会话列表里的一项。
type Summary struct {
	Conversation
	LastMessage  *message.Message `json:"last_message"`
	MessageCount int              `json:"message_count"`
}

// Activity 是用来计算未读数的摘要。
type Activity struct {
	ConversationID string        `json:"conversation_id"`
	MessageCount   int           `json:"message_count"`
	LastMessageAt  clock.Seconds `json:"last_message_at"`
	UpdatedAt      clock.Seconds `json:"updated_at"`
}

// CleanTitle 去掉多余空白并检查长度。
func CleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return DefaultTitle, nil
	}
	if len([]rune(title)) > maxTitle {
		return "", fault.Invalid("标题不能超过 200 个字")
	}
	return title, nil
}

// Apply 把修改合并到会话。归档时自动取消置顶。工作目录和智能体的检查由用例完成。
func (c Conversation) Apply(changes Changes, now clock.Seconds) (Conversation, error) {
	if changes.Title != nil {
		title, err := CleanTitle(*changes.Title)
		if err != nil {
			return c, err
		}
		c.Title = title
	}
	if changes.Mode != nil {
		if !changes.Mode.Valid() {
			return c, fault.Invalid("mode 必须是 react 或 plan")
		}
		c.Mode = *changes.Mode
	}
	if changes.LeadAgentID != nil {
		c.LeadAgentID = *changes.LeadAgentID
	}
	if changes.MemberAgentIDs != nil {
		c.MemberAgentIDs = *changes.MemberAgentIDs
	}
	if changes.MemoryWrite != nil {
		c.MemoryWrite = *changes.MemoryWrite
	}
	if changes.AvatarURL != nil {
		c.AvatarURL = *changes.AvatarURL
	}
	if changes.Archived != nil {
		c.Archived, c.ArchivedAt = *changes.Archived, stamp(*changes.Archived, now)
		if c.Archived && changes.Pinned == nil {
			c.Pinned, c.PinnedAt = false, 0
		}
	}
	if changes.Pinned != nil {
		c.Pinned, c.PinnedAt = *changes.Pinned, stamp(*changes.Pinned, now)
	}
	return c, nil
}

func stamp(on bool, now clock.Seconds) clock.Seconds {
	if on {
		return now
	}
	return 0
}
