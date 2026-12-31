package flow

import (
	"context"
	"iter"

	"agenthub/internal/domain"
	"agenthub/internal/domain/agent"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/notification"
)

const resumeBatch = 20

// CreateConversation 新建会话。
func (f *Flows) CreateConversation(ctx context.Context, userID string, draft chat.ConversationDraft) (chat.ConversationView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{})
	return conversationView(c, run(c,
		step("检查执行方式", func(*domain.Ctx) error { return f.Tasks.CheckMode(draft.Mode) }),
		step("准备会话", func(c *domain.Ctx) error { return f.Conversations.Draft(c, draft) }),
		step("读取智能体", f.Agents.LoadNamed),
		step("检查智能体", f.Conversations.CheckAgents),
		step("登记目录", f.Workspaces.Register),
		step("保存会话", func(c *domain.Ctx) error { return f.Conversations.Create(c, draft) }),
		step("发布事件", f.Events.Publish),
	))
}

// UpdateConversation 修改会话设置。
func (f *Flows) UpdateConversation(ctx context.Context, userID, id string, changes chat.ConversationChanges) (chat.ConversationView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: id})
	return conversationView(c, run(c,
		step("检查执行方式", func(*domain.Ctx) error {
			if changes.Mode == nil {
				return nil
			}
			return f.Tasks.CheckMode(*changes.Mode)
		}),
		step("合并修改", func(c *domain.Ctx) error { return f.Conversations.Change(c, changes) }),
		step("读取智能体", f.Agents.LoadNamed),
		step("检查智能体", f.Conversations.CheckAgents),
		step("登记目录", f.Workspaces.Register),
		step("保存会话", func(c *domain.Ctx) error { return f.Conversations.Update(c, changes) }),
		step("发布事件", f.Events.Publish),
	))
}

func conversationView(c *domain.Ctx, err error) (chat.ConversationView, error) {
	if err != nil {
		return chat.ConversationView{}, err
	}
	conversation, err := chat.ConversationOf(c)
	if err != nil {
		return chat.ConversationView{}, err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	return conversation.View(), nil
}

// DeleteConversation 删除会话和它的全部数据。中途失败时由 ResumeDeletions 继续。
func (f *Flows) DeleteConversation(ctx context.Context, userID, id string) error {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: id})
	if err := run(c, step("标记删除", f.Conversations.MarkDeleting)); err != nil {
		return err
	}
	return f.purge(ctx, id)
}

// purge 删除已经标记的会话。每一步都可以重复执行，最后才删除会话本身。
// 新增会话数据时，在这里加上对应的步骤。
func (f *Flows) purge(ctx context.Context, id string) error {
	c := domain.NewCtx(ctx, "", domain.Request{ConversationID: id})
	return run(c,
		step("读取会话", f.Conversations.LoadDeleting),
		step("删除任务", f.Tasks.RemoveAll),
		step("删除权限", f.Tasks.RemovePermissions),
		step("删除消息和收藏", f.Conversations.RemoveContent),
		step("删除附件关系", f.Files.Unlink),
		step("删除事件", f.Events.RemoveAll),
		step("保留子会话", f.Conversations.DetachChildren),
		step("检查工作目录", f.Conversations.FindUnusedDirectories),
		step("删除工作目录", f.Workspaces.Remove),
		step("删除会话", f.Conversations.Delete),
	)
}

// ResumeDeletions 继续之前没有完成的删除，由后台定时执行。
func (f *Flows) ResumeDeletions(ctx context.Context) error {
	items, err := f.Conversations.Deleting(ctx, resumeBatch)
	if err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	for _, item := range items {
		if err := f.purge(ctx, item.ID()); err != nil {
			f.Logger.WarnContext(ctx, "delete conversation failed, will retry", "conversation_id", item.ID(), "error", err)
		}
	}
	return nil
}

// Subscribe 订阅自己会话的事件。
func (f *Flows) Subscribe(ctx context.Context, userID, conversationID, cursor string) (iter.Seq2[notification.Frame, error], error) {
	if _, err := f.Conversations.Get(ctx, userID, conversationID); err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	return f.Events.Subscribe(ctx, conversationID, cursor) //nolint:wrapcheck // 同上
}

// ImportWorkspace 把目录里的文件写进系统为会话创建的目录，然后让会话使用这个目录。
func (f *Flows) ImportWorkspace(ctx context.Context, userID, conversationID string, files []agent.ImportFile) (chat.ConversationView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: conversationID})
	return conversationView(c, run(c,
		step("读取会话", f.Conversations.Load),
		step("检查文件", func(*domain.Ctx) error { return agent.CheckImport(files) }),
		step("创建目录", f.Workspaces.CreateForImport),
		step("保存目录", f.Conversations.SaveWorkspace),
		step("写入文件", func(c *domain.Ctx) error { return f.Workspaces.Import(c, files) }),
		step("使用目录", f.Conversations.UseWorkspace),
		step("发布事件", f.Events.Publish),
	))
}

// DeleteAgent 删除智能体，并把它从会话设置里去掉。
func (f *Flows) DeleteAgent(ctx context.Context, userID, agentID string) error {
	return run(domain.NewCtx(ctx, userID, domain.Request{}),
		step("删除智能体", func(c *domain.Ctx) error { return f.Agents.Delete(c, userID, agentID) }),
		step("更新会话", func(c *domain.Ctx) error { return f.Conversations.ForgetAgent(c, userID, agentID) }),
	)
}
