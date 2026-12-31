package plugins

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// creationPlugin 把智能体提出的创建方案保存成聊天里的卡片。创建过程见 flow.ConfirmCreation。
type creationPlugin struct{ messages *chat.MessageService }

func (creationPlugin) Name() string { return "creation" }

func (p creationPlugin) Register(r *kernel.Registry) {
	kernel.Add[task.Interaction](r, task.Interactions, p)
}

// creationItem 是 agent_flow 的确认记录里与方案有关的字段。
type creationItem struct {
	ID        string              `json:"confirmation_id"`
	RunID     string              `json:"run_id"`
	AgentID   string              `json:"agent_id"`
	Status    string              `json:"status"`
	Approved  bool                `json:"approved"`
	Reason    string              `json:"reason"`
	CreatedAt clock.Seconds       `json:"created_at"`
	Proposal  task.Plan           `json:"proposal"`
	Result    task.CreationResult `json:"result"`
}

// convert 通过 JSON 在事件内容、消息的附加信息和结构体之间转换。
func convert[T any](value any) (result T, err error) {
	raw, err := json.Marshal(value)
	if err == nil {
		err = json.Unmarshal(raw, &result)
	}
	if err != nil {
		return result, fmt.Errorf("convert creation: %w", err)
	}
	return result, nil
}

func proposalTitle(plan task.Plan) string {
	var parts []string
	if plan.Agent != nil {
		parts = append(parts, "智能体「"+plan.Agent.Name+"」")
	}
	if plan.Conversation != nil {
		parts = append(parts, "会话「"+plan.Conversation.Title+"」")
	}
	return "建议新建" + strings.Join(parts, "和")
}

// Kind 实现 task.Interaction。
func (creationPlugin) Kind() string { return task.KindCreation }

// AnswerID 实现 task.Interaction。用户的决定保存在卡片上，没有单独的消息。
func (creationPlugin) AnswerID(itemID string) string { return ident.Derive("creation-card", itemID) }

// Answered 实现 task.Interaction。决定由 Sync 和 Save 保存。
func (creationPlugin) Answered(*domain.Ctx) error { return nil }

// Sync 实现 task.Interaction：显示方案，并记录用户的决定。
func (p creationPlugin) Sync(c *domain.Ctx) error {
	item, err := convert[creationItem](c.Task.Event.Payload)
	if err != nil {
		return err
	}
	card, creation, err := p.saveCard(c, item)
	if err != nil {
		return err
	}
	// 只允许从等待变成已处理，迟到的事件不会重新打开卡片。
	if creation.Status != task.CreationPending || item.Status == task.CreationPending {
		p.announce(c, card, creation)
		return nil
	}
	if item.Approved {
		creation.Result = item.Result
		creation.Finish()
	} else {
		creation.Status, creation.Reason, creation.Error = task.CreationRejected, item.Reason, ""
	}
	return p.update(c, card, creation)
}

func (p creationPlugin) saveCard(c *domain.Ctx, item creationItem) (*chat.Message, *task.Creation, error) {
	run := c.Task.Run
	creation, err := convert[map[string]any](task.Creation{ItemID: item.ID, RunID: run.ID(), AgentID: item.AgentID,
		Status: task.CreationPending, Proposal: item.Proposal})
	if err != nil {
		return nil, nil, err
	}
	card, _, err := p.messages.SaveSystem(c, chat.SystemDraft{
		ID: p.AnswerID(item.ID), ConversationID: run.ConversationID(), SenderType: chat.SenderAgent, SenderID: item.AgentID,
		RunID: run.ID(), ReplyTo: run.MessageID(), Status: chat.StatusSent, CreatedAt: item.CreatedAt,
		Parts: []chat.Part{{Type: chat.PartText, Text: proposalTitle(item.Proposal)}},
		Metadata: map[string]any{"source": chat.SourceCreation, "creation": creation, "owner_user_id": run.OwnerID(),
			"related_run_id": run.ID()},
	})
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	saved, err := creationOf(card)
	return card, saved, err
}

func creationOf(card *chat.Message) (*task.Creation, error) {
	creation, err := convert[task.Creation](card.Metadata()["creation"])
	return &creation, err
}

func (p creationPlugin) update(c *domain.Ctx, card *chat.Message, creation *task.Creation) error {
	value, err := convert[map[string]any](creation)
	if err != nil {
		return err
	}
	metadata := maps.Clone(card.Metadata())
	metadata["creation"] = value
	if err := p.messages.ReplaceMetadata(c, card, metadata); err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	p.announce(c, card, creation)
	return nil
}

// announce 通知前端。等待期间的进度可能多次变化，每次都要通知；其他情况重复处理时只通知一次。
func (p creationPlugin) announce(c *domain.Ctx, card *chat.Message, creation *task.Creation) {
	eventID := ident.Derive("creation", creation.ItemID, creation.Status)
	if creation.Status == task.CreationPending && creation.Draft != nil {
		eventID = ""
	}
	p.messages.Announce(c, card, eventID)
}

// Open 实现 task.Creator。
func (p creationPlugin) Open(c *domain.Ctx, itemID string) (*task.Creation, error) {
	card, err := p.card(c, itemID)
	if err != nil {
		return nil, err
	}
	return creationOf(card)
}

// card 读取当前任务里的卡片。
func (p creationPlugin) card(c *domain.Ctx, itemID string) (*chat.Message, error) {
	card, err := p.messages.Find(c, p.AnswerID(itemID))
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	if card == nil || card.RunID() != c.Request.RunID {
		return nil, fault.NotFound("创建方案不存在")
	}
	return card, nil
}

// Save 实现 task.Creator。
func (p creationPlugin) Save(c *domain.Ctx, creation *task.Creation) error {
	card, err := p.card(c, creation.ItemID)
	if err != nil {
		return err
	}
	return p.update(c, card, creation)
}

// Close 实现 task.Interaction：关闭还没有处理的方案。
func (p creationPlugin) Close(c *domain.Ctx) error {
	messages, err := p.messages.ListByRun(c, c.Task.Run.ID())
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	for _, card := range messages {
		if card.Source() != chat.SourceCreation {
			continue
		}
		creation, err := creationOf(card)
		if err != nil {
			return err
		}
		if creation.Status != task.CreationPending {
			continue
		}
		creation.Status, creation.Reason, creation.Error = task.CreationRejected, closedReason, ""
		if err := p.update(c, card, creation); err != nil {
			return err
		}
	}
	return nil
}
