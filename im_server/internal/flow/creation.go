package flow

import (
	"context"

	"agenthub/internal/domain"
	"agenthub/internal/domain/agent"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/shared/fault"
)

// ConfirmCreation 按用户确认的内容创建智能体和会话，再把结果交给提出方案的智能体。
//
// 每完成一步就保存进度，编号由方案推导，所以失败后可以直接重试，不会重复创建。已经创建过时返回原来的结果。
func (f *Flows) ConfirmCreation(ctx context.Context, userID, runID, itemID string, plan task.Plan) (*task.Creation, error) {
	creator, err := f.Tasks.Creator()
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误直接返回给用户
	}
	// 用户已经确认，关闭页面也要继续创建。
	c := domain.NewCtx(context.WithoutCancel(ctx), userID, domain.Request{RunID: runID})
	var creation *task.Creation
	err = run(c,
		step("读取任务", f.Tasks.Load),
		step("读取方案", func(c *domain.Ctx) (err error) {
			creation, err = creator.Open(c, itemID)
			if err == nil && creation.Status == task.CreationCreated {
				return domain.ErrDone
			}
			return err
		}),
		step("检查方案", func(c *domain.Ctx) error { return f.Tasks.CheckPending(c, itemID) }),
		step("保存方案", func(c *domain.Ctx) error {
			if err := creation.Confirm(plan); err != nil {
				return err //nolint:wrapcheck // 错误直接返回给用户
			}
			return creator.Save(c, creation)
		}),
	)
	if err != nil || creation.Status == task.CreationCreated {
		return creation, err
	}
	err = run(c,
		f.creationStep(creator, creation, "创建智能体", f.createPlannedAgent),
		f.creationStep(creator, creation, "创建会话", f.createPlannedConversation),
		f.creationStep(creator, creation, "发送消息", f.sendPlannedMessage),
		f.creationStep(creator, creation, "通知智能体", func(c *domain.Ctx, creation *task.Creation) error {
			if err := f.Tasks.ReportCreation(c, creation); err != nil {
				return err //nolint:wrapcheck // 错误里已经写明步骤
			}
			creation.Finish()
			return nil
		}),
		step("发布事件", f.Events.Publish),
	)
	return creation, err
}

// createUnattended 在会话打开完全访问时，按智能体提出的方案直接创建。
// 方案本身有问题时，卡片上会写明原因，留给用户修改或拒绝；暂时性错误由后台重试。
func (t *Tracker) createUnattended(c *domain.Ctx) error {
	creation, err := t.Tasks.UnattendedCreation(c)
	if err != nil || creation == nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	if plan := creation.Proposal.Conversation; plan != nil && plan.Message != "" && creation.Draft == nil {
		origin, err := t.Conversations.Get(c, c.User.ID, c.Task.Run.ConversationID())
		if err != nil {
			return err //nolint:wrapcheck // 错误里已经写明步骤
		}
		if origin.Dispatched() {
			return nil // 子会话不能派发，否则会话可以在没有人确认的情况下一直增加
		}
		if err := t.checkRunning(c, origin.ID()); permanent(err) {
			return t.Tasks.RefuseCreation(c, creation, err) //nolint:wrapcheck // 错误里已经写明步骤
		} else if err != nil {
			return err
		}
	}
	_, err = t.ConfirmCreation(c, c.User.ID, c.Task.Run.ID(), creation.ItemID, creation.Proposal)
	if permanent(err) {
		t.Logger.WarnContext(c, "create without confirmation", "confirmation_id", creation.ItemID, "error", err)
		return nil
	}
	return err
}

// creationStep 执行一步并保存进度。失败时在卡片上写明原因。
func (f *Flows) creationStep(creator task.Creator, creation *task.Creation, name string,
	action func(c *domain.Ctx, creation *task.Creation) error) domain.Step {
	return step(name, func(c *domain.Ctx) error {
		err := action(c, creation)
		if err == nil {
			return creator.Save(c, creation) //nolint:wrapcheck // 错误里已经写明步骤
		}
		creation.Fail(name, err)
		if saveErr := f.saveFailure(c, creator, creation); saveErr != nil {
			f.Logger.WarnContext(c, "save creation failure", "confirmation_id", creation.ItemID, "error", saveErr)
		}
		return err
	})
}

// saveFailure 只在方案仍然等待时保存失败原因，不覆盖同时进行的另一次确认的结果。
func (f *Flows) saveFailure(c *domain.Ctx, creator task.Creator, creation *task.Creation) error {
	latest, err := creator.Open(c, creation.ItemID)
	if err != nil || latest.Status != task.CreationPending {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return run(c,
		step("保存失败原因", func(c *domain.Ctx) error { return creator.Save(c, creation) }),
		step("发布事件", f.Events.Publish),
	)
}

func (f *Flows) createPlannedAgent(c *domain.Ctx, creation *task.Creation) error {
	plan := creation.Draft.Agent
	if plan == nil || creation.Result.Agent != nil {
		return nil
	}
	created, err := f.Agents.Create(c, c.User.ID, agent.Draft{ID: creation.NewID("agent"), Name: plan.Name, Type: plan.Type,
		RolePrompt: plan.RolePrompt, Metadata: plan.Metadata(), Tools: agent.ToolSelection{Names: plan.ToolNames}})
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	creation.Result.Agent = &task.CreatedAgent{ID: created.ID, Name: created.Name}
	return nil
}

func (f *Flows) createPlannedConversation(c *domain.Ctx, creation *task.Creation) error {
	plan := creation.Draft.Conversation
	if plan == nil || creation.Result.Conversation != nil {
		return nil
	}
	origin, err := f.Conversations.Get(c, c.User.ID, c.Task.Run.ConversationID())
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	id := creation.NewID("conversation")
	draft := chat.ConversationDraft{ID: id, Title: plan.Title, LeadAgentID: creation.LeadAgentID(),
		MemberAgentIDs: plan.MemberAgentIDs, Mode: plan.Mode}
	if origin.Dispatched() { // 子会话不能再派发，创建的是普通会话
		draft.OriginID = origin.ID()
	} else {
		draft.DispatchedBy = origin.ID()
	}
	created, err := f.CreateConversation(c, c.User.ID, draft)
	if fault.Is(err, fault.KindConflict) { // 上一次已经创建，只是没有来得及保存进度
		existing, findErr := f.Conversations.Get(c, c.User.ID, id)
		if findErr != nil {
			return findErr //nolint:wrapcheck // 错误里已经写明步骤
		}
		created, err = existing.View(), nil
	}
	if err != nil {
		return err
	}
	if created.Dispatched {
		if err := f.Tasks.CopyPermissions(c, origin.ID(), id); err != nil {
			return err //nolint:wrapcheck // 错误里已经写明步骤
		}
	}
	creation.Result.Conversation = &task.CreatedConversation{ID: created.ID, Title: created.Title, Dispatched: created.Dispatched}
	return nil
}

// sendPlannedMessage 发出第一条消息并启动任务。子会话由主智能体交代任务，完成后送回结果；普通会话以用户的名义发送。
func (f *Flows) sendPlannedMessage(c *domain.Ctx, creation *task.Creation) error {
	plan, conversation := creation.Draft.Conversation, creation.Result.Conversation
	if plan == nil || plan.Message == "" || conversation.RunID != "" {
		return nil
	}
	target, err := f.Conversations.Get(c, c.User.ID, conversation.ID)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	var started Started
	if target.Dispatched() {
		if err := f.checkCapacity(c, target); err != nil {
			return err
		}
		started, err = f.instruct(c, target, creation.NewID("message"), plan.Message)
	} else {
		started, err = f.deliver(c, chat.MessageDraft{ConversationID: conversation.ID, ClientID: creation.NewID("message"),
			Parts: []chat.Part{{Type: chat.PartText, Text: plan.Message}}, Source: chat.SourceAssistant})
	}
	conversation.RunID = started.Run.ID
	return err
}
