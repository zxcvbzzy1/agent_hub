// Package chat 是会话业务：会话、消息和收藏。
package chat

import (
	"slices"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

// DefaultTitle 是没有填写标题时使用的名称。
const DefaultTitle = "新对话"

const (
	maxTitle          = 200
	maxKnowledgeBases = 100
)

// Conversation 是一个用户的会话。没有指定主智能体时使用默认主智能体；
// 没有指定成员时，主智能体可以请用户能看到的全部智能体。
type Conversation struct{ data interfaces.ConversationRecord }

// KnowledgeScope 是智能体可以查的知识库。Mode 是 all、selected 或 off，BaseIDs 只在 selected 时使用。
type KnowledgeScope struct {
	Mode    string   `json:"mode"`
	BaseIDs []string `json:"base_ids"`
}

// clean 检查范围。编号不属于用户，或者知识库已经删除时，由 agent_flow 忽略。
func (k KnowledgeScope) clean() (interfaces.KnowledgeScope, error) {
	switch k.Mode {
	case interfaces.KnowledgeAll, interfaces.KnowledgeOff:
		return interfaces.KnowledgeScope{Mode: k.Mode, BaseIDs: []string{}}, nil
	case interfaces.KnowledgeSelected:
		if len(k.BaseIDs) == 0 || len(k.BaseIDs) > maxKnowledgeBases {
			return interfaces.KnowledgeScope{}, fault.Invalid("请选择 1～100 个知识库")
		}
		return interfaces.KnowledgeScope{Mode: k.Mode, BaseIDs: slices.Clone(k.BaseIDs)}, nil
	default:
		return interfaces.KnowledgeScope{}, fault.Invalid("knowledge.mode 必须是 all、selected 或 off")
	}
}

// ConversationDraft 是新建会话的内容。CopyFrom 不为空时，没有填写的设置和收藏从那个会话复制。
// ID 为空时自动生成；OriginID 是通过对话创建时的来源会话。
// DispatchedBy 是派发这个子会话的来源会话，没有填写的设置和它一样，并且使用同一个工作目录。
type ConversationDraft struct {
	ID             string
	OriginID       string
	Title          string
	LeadAgentID    string
	MemberAgentIDs []string
	Mode           string
	WorkspacePath  string
	MemoryWrite    *bool
	Knowledge      *KnowledgeScope
	AvatarURL      string
	CopyFrom       string
	DispatchedBy   string
}

// ConversationChanges 是对会话的修改，nil 表示不变。WorkspacePath 为空字符串时恢复成系统创建的目录。
type ConversationChanges struct {
	Title          *string
	LeadAgentID    *string
	MemberAgentIDs *[]string
	Mode           *string
	WorkspacePath  *string
	MemoryWrite    *bool
	Knowledge      *KnowledgeScope
	AvatarURL      *string
	Pinned         *bool
	Archived       *bool
}

// newConversation 新建会话。source 是被复制的会话，可以为空；它的工作目录只有用户指定的会沿用。
func newConversation(id, ownerID string, draft ConversationDraft, source *Conversation, defaultMode string,
	now clock.Seconds) (*Conversation, error) {
	title, err := cleanTitle(draft.Title)
	if err != nil {
		return nil, err
	}
	c := &Conversation{data: interfaces.ConversationRecord{
		ID: id, OwnerID: ownerID, Title: title, LeadAgentID: draft.LeadAgentID, MemberAgentIDs: draft.MemberAgentIDs,
		Mode: draft.Mode, AvatarURL: draft.AvatarURL, OriginID: draft.OriginID, CreatedAt: now, UpdatedAt: now,
	}}
	if source != nil {
		c.inherit(source)
	}
	if draft.MemoryWrite != nil {
		c.data.MemoryWrite = *draft.MemoryWrite
	}
	if err := c.setKnowledge(draft.Knowledge); err != nil {
		return nil, err
	}
	if c.data.MemberAgentIDs == nil {
		c.data.MemberAgentIDs = []string{}
	}
	if c.data.Mode == "" {
		c.data.Mode = defaultMode
	}
	return c, nil
}

func (c *Conversation) inherit(source *Conversation) {
	if c.data.LeadAgentID == "" {
		c.data.LeadAgentID = source.data.LeadAgentID
	}
	if c.data.MemberAgentIDs == nil {
		c.data.MemberAgentIDs = slices.Clone(source.data.MemberAgentIDs)
	}
	if c.data.Mode == "" {
		c.data.Mode = source.data.Mode
	}
	c.data.MemoryWrite = source.data.MemoryWrite
	c.data.Knowledge = source.data.Knowledge
	c.useDirectory(source.data.Workspace.Path, source.data.Workspace.CustomID)
}

// attach 标记为来源会话派发的子会话，并使用同一个工作目录，包括系统为来源会话创建的目录。
func (c *Conversation) attach(origin *Conversation) {
	c.data.OriginID, c.data.Dispatched = origin.ID(), true
	c.useDirectory(origin.data.Workspace.Path, origin.WorkspaceID())
}

func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return DefaultTitle, nil
	}
	if len([]rune(title)) > maxTitle {
		return "", fault.Invalid("标题不能超过 200 个字")
	}
	return title, nil
}

// ID 返回编号。
func (c *Conversation) ID() string { return c.data.ID }

// OwnerID 返回创建者。
func (c *Conversation) OwnerID() string { return c.data.OwnerID }

// Title 返回标题。
func (c *Conversation) Title() string { return c.data.Title }

// OriginID 返回来源会话，用户自己新建的为空。
func (c *Conversation) OriginID() string { return c.data.OriginID }

// Dispatched 表示由来源会话的主智能体派发。
func (c *Conversation) Dispatched() bool { return c.data.Dispatched }

// LeadAgentID 返回主智能体，空表示使用默认的。
func (c *Conversation) LeadAgentID() string { return c.data.LeadAgentID }

// MemberAgentIDs 返回可以参与的智能体，空表示不限制。
func (c *Conversation) MemberAgentIDs() []string { return slices.Clone(c.data.MemberAgentIDs) }

// Mode 返回默认的执行方式。
func (c *Conversation) Mode() string { return c.data.Mode }

// MemoryWrite 表示是否把内容写入长期记忆。
func (c *Conversation) MemoryWrite() bool { return c.data.MemoryWrite }

// Knowledge 返回可以查的知识库。没有设置过的会话可以查全部。
func (c *Conversation) Knowledge() (string, []string) {
	if c.data.Knowledge.Mode == "" {
		return interfaces.KnowledgeAll, []string{}
	}
	return c.data.Knowledge.Mode, slices.Clone(c.data.Knowledge.BaseIDs)
}

func (c *Conversation) setKnowledge(scope *KnowledgeScope) error {
	if scope == nil {
		return nil
	}
	cleaned, err := scope.clean()
	if err == nil {
		c.data.Knowledge = cleaned
	}
	return err
}

// WorkspacePath 返回用户指定的已有目录。
func (c *Conversation) WorkspacePath() string { return c.data.Workspace.Path }

// ManagedID 返回系统创建的工作目录，没有创建时为空。
func (c *Conversation) ManagedID() string { return c.data.Workspace.ManagedID }

// WorkspaceID 返回当前使用的工作目录，用户指定的优先。
func (c *Conversation) WorkspaceID() string {
	if c.data.Workspace.CustomID != "" {
		return c.data.Workspace.CustomID
	}
	return c.data.Workspace.ManagedID
}

// systemDirectories 返回会话用到的由系统创建的目录，包括来源会话共享的。用户指定的目录不包括在内。
func (c *Conversation) systemDirectories() []string {
	var ids []string
	if c.data.Workspace.ManagedID != "" {
		ids = append(ids, c.data.Workspace.ManagedID)
	}
	if c.data.Workspace.Path == "" && c.data.Workspace.CustomID != "" {
		ids = append(ids, c.data.Workspace.CustomID)
	}
	return ids
}

// change 合并修改。归档时自动取消置顶。工作目录要先登记，由 useDirectory 修改。
func (c *Conversation) change(changes ConversationChanges, now clock.Seconds) error {
	if changes.Title != nil {
		title, err := cleanTitle(*changes.Title)
		if err != nil {
			return err
		}
		c.data.Title = title
	}
	if err := c.setKnowledge(changes.Knowledge); err != nil {
		return err
	}
	set(&c.data.Mode, changes.Mode)
	set(&c.data.LeadAgentID, changes.LeadAgentID)
	set(&c.data.MemberAgentIDs, changes.MemberAgentIDs)
	set(&c.data.MemoryWrite, changes.MemoryWrite)
	set(&c.data.AvatarURL, changes.AvatarURL)
	if changes.Archived != nil {
		c.archive(*changes.Archived, now)
	}
	if changes.Pinned != nil {
		c.pin(*changes.Pinned, now)
	}
	return nil
}

func set[T any](target, value *T) {
	if value != nil {
		*target = *value
	}
}

func (c *Conversation) archive(on bool, now clock.Seconds) {
	c.data.Archived, c.data.ArchivedAt = on, stamp(on, now)
	if on {
		c.pin(false, now)
	}
}

func (c *Conversation) pin(on bool, now clock.Seconds) {
	c.data.Pinned, c.data.PinnedAt = on, stamp(on, now)
}

func stamp(on bool, now clock.Seconds) clock.Seconds {
	if on {
		return now
	}
	return 0
}

// useDirectory 改用用户指定的目录，path 为空时恢复成系统创建的目录。
func (c *Conversation) useDirectory(path, id string) {
	c.data.Workspace.Path, c.data.Workspace.CustomID = path, id
}

// agentIDs 返回设置里用到的智能体。
func (c *Conversation) agentIDs() []string {
	ids := c.MemberAgentIDs()
	if c.data.LeadAgentID != "" {
		ids = append(ids, c.data.LeadAgentID)
	}
	return ids
}

// checkAgents 确认设置里的智能体用户都能使用。
func (c *Conversation) checkAgents(visible []domain.VisibleAgent) error {
	if id := firstHidden(c.agentIDs(), visible); id != "" {
		return fault.NotFound("智能体不存在: " + id)
	}
	return nil
}

// firstHidden 返回第一个用户看不到的智能体。
func firstHidden(ids []string, visible []domain.VisibleAgent) string {
	for _, id := range ids {
		if !slices.ContainsFunc(visible, func(one domain.VisibleAgent) bool { return one.ID == id }) {
			return id
		}
	}
	return ""
}
