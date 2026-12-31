package task

import (
	"fmt"
	"slices"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// 这里是智能体提出的创建方案。方案由用户确认，智能体和会话由 im_server 创建，再把结果交给智能体。

// KindCreation 是创建智能体和会话的方案。
const KindCreation = "creation"

// 创建方案的状态。没有创建的原因写在 Reason 里，包括用户不同意和任务已经结束。
const (
	CreationPending  = "pending"
	CreationCreated  = "created"
	CreationRejected = "rejected"
)

const (
	toolAskUser     = "ask_user"
	creationRefused = "方案已经处理过，或者任务已经结束"
	creationRetry   = "请稍后重试"
)

// AgentPlan 是要新建的智能体。
type AgentPlan struct {
	Name        string   `json:"name"`
	Type        string   `json:"agent_type"`
	Description string   `json:"description"`
	RolePrompt  string   `json:"role_prompt"`
	ModelKind   string   `json:"model_kind"`
	ToolNames   []string `json:"tool_names"`
	Tags        []string `json:"tags"`
}

// Metadata 返回保存在智能体里的附加信息。工具设置不能由方案决定，用户可以在工具管理里修改。
func (p AgentPlan) Metadata() map[string]any {
	tags := make([]any, 0, len(p.Tags))
	for _, tag := range p.Tags {
		tags = append(tags, tag)
	}
	return map[string]any{"description": p.Description, "model_kind": p.ModelKind, "tags": tags}
}

// ConversationPlan 是要新建的会话。Message 不为空时，创建后以用户的名义发出。
// 同时新建智能体时由新智能体负责，不使用 LeadAgentID。
type ConversationPlan struct {
	Title          string   `json:"title"`
	LeadAgentID    string   `json:"lead_agent_id"`
	MemberAgentIDs []string `json:"member_agent_ids"`
	Mode           string   `json:"mode"`
	Message        string   `json:"message"`
}

// Plan 是创建方案，两部分至少有一个。
type Plan struct {
	Agent        *AgentPlan        `json:"agent"`
	Conversation *ConversationPlan `json:"conversation"`
}

// CreatedAgent 是已经创建的智能体。
type CreatedAgent struct {
	ID   string `json:"agent_id"`
	Name string `json:"name"`
}

// CreatedConversation 是已经创建的会话。没有第一条消息时 RunID 为空；Dispatched 表示它是来源会话的子会话，会送回结果。
type CreatedConversation struct {
	ID         string `json:"conversation_id"`
	Title      string `json:"title"`
	RunID      string `json:"run_id"`
	Dispatched bool   `json:"dispatched"`
}

// CreationResult 是已经创建的内容。
type CreationResult struct {
	Agent        *CreatedAgent        `json:"agent"`
	Conversation *CreatedConversation `json:"conversation"`
}

// Payload 返回交给智能体的格式。
func (r CreationResult) Payload() map[string]any {
	payload := map[string]any{}
	if r.Agent != nil {
		payload["agent"] = map[string]any{"agent_id": r.Agent.ID, "name": r.Agent.Name}
	}
	if r.Conversation != nil {
		payload["conversation"] = map[string]any{"conversation_id": r.Conversation.ID, "title": r.Conversation.Title,
			"run_id": r.Conversation.RunID, "dispatched": r.Conversation.Dispatched}
	}
	return payload
}

// Creation 是一个创建方案和它的进度。Proposal 是智能体提出的内容，Draft 是用户修改并确认的内容。
type Creation struct {
	ItemID   string         `json:"confirmation_id"`
	RunID    string         `json:"run_id"`
	AgentID  string         `json:"agent_id"`
	Status   string         `json:"status"`
	Reason   string         `json:"reason"`
	Error    string         `json:"error"`
	Proposal Plan           `json:"proposal"`
	Draft    *Plan          `json:"draft"`
	Result   CreationResult `json:"result"`
}

// Creator 保存创建方案，在聊天里显示成卡片。
type Creator interface {
	Interaction
	// Open 读取方案，不存在时返回错误。
	Open(c *domain.Ctx, itemID string) (*Creation, error)
	// Save 保存进度并通知前端。
	Save(c *domain.Ctx, creation *Creation) error
}

// NewID 返回要创建的内容的编号。同一个方案得到相同的结果，重试时不会重复创建。
func (x *Creation) NewID(kind string) string { return ident.Derive("creation-"+kind, x.ItemID) }

// Confirm 使用用户确认的内容。重试时已经创建的部分不再改变。
func (x *Creation) Confirm(plan Plan) error {
	if x.Draft != nil {
		if x.Result.Agent != nil {
			plan.Agent = x.Draft.Agent
		}
		if x.Result.Conversation != nil {
			plan.Conversation = x.Draft.Conversation
		}
	}
	if (plan.Agent == nil) != (x.Proposal.Agent == nil) || plan.Agent == nil && plan.Conversation == nil {
		return fault.Invalid("确认的内容与方案不一致")
	}
	if err := plan.clean(); err != nil {
		return err
	}
	x.Draft, x.Error = &plan, ""
	return nil
}

func (p *Plan) clean() error {
	if p.Agent != nil {
		agent := *p.Agent
		agent.Name = strings.TrimSpace(agent.Name)
		if agent.Name == "" {
			return fault.Invalid("请填写智能体名称")
		}
		if agent.Type != TypePlanner {
			agent.Type = TypeExecutor
			// 至少保留提问工具，否则没有选择工具时会得到默认的全部系统工具。
			if !slices.Contains(agent.ToolNames, toolAskUser) {
				agent.ToolNames = append([]string{toolAskUser}, agent.ToolNames...)
			}
		}
		p.Agent = &agent
	}
	if p.Conversation != nil {
		conversation := *p.Conversation
		conversation.Message = strings.TrimSpace(conversation.Message)
		if p.Agent == nil && conversation.LeadAgentID == "" {
			return fault.Invalid("请选择负责会话的智能体")
		}
		p.Conversation = &conversation
	}
	return nil
}

// LeadAgentID 返回负责新会话的智能体。
func (x *Creation) LeadAgentID() string {
	if x.Result.Agent != nil {
		return x.Result.Agent.ID
	}
	return x.Draft.Conversation.LeadAgentID
}

// Finish 标记全部创建完成。
func (x *Creation) Finish() { x.Status, x.Reason, x.Error = CreationCreated, "", "" }

// Fail 记录失败的步骤，用户可以重试。
func (x *Creation) Fail(step string, err error) {
	reason := fault.MessageOf(err)
	if reason == "" {
		reason = creationRetry
	}
	x.Error = step + "失败：" + reason
}

// Creator 返回处理创建方案的能力，没有启用时返回错误。
func (s *Service) Creator() (Creator, error) {
	for _, one := range kernel.All(s.deps.Registry, Interactions) {
		if creator, ok := one.(Creator); ok {
			return creator, nil
		}
	}
	return nil, fault.Invalid("没有启用创建功能")
}

// UnattendedCreation 返回当前事件里不用用户确认的方案，会话打开了完全访问才有。需要确认或已经处理过时返回 nil。
func (s *Service) UnattendedCreation(c *domain.Ctx) (*Creation, error) {
	e := runEvent(c.Task.Event)
	if e.Name != EventConfirmation || e.text("kind") != KindCreation {
		return nil, nil
	}
	creator, err := s.Creator()
	if err != nil {
		return nil, nil //nolint:nilerr // 没有启用创建功能
	}
	creation, err := creator.Open(c, e.text("confirmation_id"))
	if err != nil || creation.Status != CreationPending {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	settings, err := s.Permissions(c, c.Task.Run.ConversationID())
	if err != nil || !settings.FullAccess {
		return nil, err
	}
	return creation, nil
}

// RefuseCreation 不创建方案里的内容，并把原因告诉智能体。
func (s *Service) RefuseCreation(c *domain.Ctx, creation *Creation, cause error) error {
	_, err := s.deps.Confirmations.ResolveConfirmation(c, c.Task.Run.ID(), creation.ItemID,
		interfaces.Decision{Reason: fault.MessageOf(cause)})
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return fmt.Errorf("refuse creation: %w", err)
	}
	return nil
}

// CheckPending 确认事项还在等待用户处理。
func (s *Service) CheckPending(c *domain.Ctx, itemID string) error {
	items, err := s.Confirmations(c, c.User.ID, c.Request.RunID)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item["confirmation_id"] == itemID {
			return nil
		}
	}
	return fault.Conflict(creationRefused)
}

// ReportCreation 把创建的结果交给智能体。任务在创建过程中被取消时不需要再通知。
func (s *Service) ReportCreation(c *domain.Ctx, creation *Creation) error {
	_, err := s.deps.Confirmations.ResolveConfirmation(c, c.Request.RunID, creation.ItemID,
		interfaces.Decision{Approved: true, Result: creation.Result.Payload()})
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return fmt.Errorf("report creation: %w", err)
	}
	return nil
}
