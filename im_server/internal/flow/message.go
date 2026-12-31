package flow

import (
	"context"

	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
)

// PostMessage 保存用户的消息，不启动任务。重复提交时返回已有的消息。
func (f *Flows) PostMessage(ctx context.Context, userID string, draft chat.MessageDraft) (chat.MessageView, error) {
	return f.postMessage(ctx, userID, draft, nil)
}

// postMessage 保存用户的消息。active 是会话里进行中的任务，不为空时消息直接进入排队状态。
func (f *Flows) postMessage(ctx context.Context, userID string, draft chat.MessageDraft, active *task.Run) (chat.MessageView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: draft.ConversationID})
	var id string // 占用附件时使用的编号。保存时发现重复会换成已有的消息，退回时仍要用原来的
	hold := domain.Step{Name: "占用附件", Run: func(c *domain.Ctx) error {
		id = c.Chat.Message.ID()
		return f.Files.Hold(c, id, draft.ConversationID, c.Chat.FileIDs)
	}, Undo: func(c *domain.Ctx) error { return f.Files.Release(c, id) }}
	err := run(c,
		step("检查消息", func(c *domain.Ctx) error { return f.Messages.Draft(c, draft) }),
		step("读取智能体", f.Agents.LoadNamed),
		step("检查点名", f.Messages.CheckMentions),
		hold,
		step("加入队列", func(c *domain.Ctx) error {
			if active == nil {
				return nil
			}
			return f.Messages.QueueDraft(c, active.ReaderID())
		}),
		step("保存消息", f.Messages.Save),
		step("确认附件", func(c *domain.Ctx) error { f.Files.Commit(c, c.Chat.FileIDs); return nil }),
		step("更新会话", f.Messages.Posted),
		step("发布事件", f.Events.Publish),
	)
	if err != nil {
		return chat.MessageView{}, err
	}
	return messageView(c)
}

func messageView(c *domain.Ctx) (chat.MessageView, error) {
	message, err := chat.MessageOf(c)
	if err != nil {
		return chat.MessageView{}, err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	return message.View(), nil
}

// MessagePage 是一页消息，HasMore 表示前面还有。
type MessagePage struct {
	Items   []chat.MessageView
	HasMore bool
}

// ListMessages 返回一页消息，附件显示当前状态。beforeID 为空时返回最新的一页。
func (f *Flows) ListMessages(ctx context.Context, userID, conversationID, beforeID string, limit int) (MessagePage, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: conversationID})
	var items []*chat.Message
	var page MessagePage
	err := run(c,
		step("读取会话", f.Conversations.Load),
		step("读取消息", func(c *domain.Ctx) (err error) {
			items, page.HasMore, err = f.Messages.List(c, beforeID, limit)
			return err
		}),
		step("读取附件", func(c *domain.Ctx) error { return f.Files.Describe(c, c.Chat.FileIDs) }),
	)
	f.Messages.FillFiles(c, items...)
	for _, item := range items {
		page.Items = append(page.Items, item.View())
	}
	return page, err
}

// RecordAction 保存用户对消息的操作。
func (f *Flows) RecordAction(ctx context.Context, userID, messageID, kind string, payload map[string]any) (view chat.ActionView, err error) {
	c := domain.NewCtx(ctx, userID, domain.Request{MessageID: messageID})
	err = f.act(c, "保存操作", func(c *domain.Ctx) (err error) {
		view, err = f.Messages.Record(c, kind, payload)
		return err
	})
	return view, err
}

// act 执行一个步骤并发布它记录的事件。
func (f *Flows) act(c *domain.Ctx, name string, action func(c *domain.Ctx) error) error {
	return run(c, step(name, action), step("发布事件", f.Events.Publish))
}

func (f *Flows) favorite(c *domain.Ctx, action func(c *domain.Ctx) (*chat.Favorite, error)) (view chat.FavoriteView, err error) {
	err = f.act(c, "保存收藏", func(c *domain.Ctx) error {
		saved, err := action(c)
		if err == nil {
			view = saved.View()
		}
		return err
	})
	return view, err
}

// CreateFavorite 收藏一段内容。
func (f *Flows) CreateFavorite(ctx context.Context, userID, conversationID, title, content string) (chat.FavoriteView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: conversationID})
	return f.favorite(c, func(c *domain.Ctx) (*chat.Favorite, error) { return f.Favorites.Create(c, title, content) })
}

// FavoriteMessage 收藏一条消息。
func (f *Flows) FavoriteMessage(ctx context.Context, userID, messageID, title string) (chat.FavoriteView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{MessageID: messageID})
	return f.favorite(c, func(c *domain.Ctx) (*chat.Favorite, error) { return f.Favorites.CreateFromMessage(c, title) })
}

// UpdateFavorite 修改收藏。
func (f *Flows) UpdateFavorite(ctx context.Context, userID, id string, changes chat.FavoriteChanges) (chat.FavoriteView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{})
	return f.favorite(c, func(c *domain.Ctx) (*chat.Favorite, error) { return f.Favorites.Update(c, id, changes) })
}

// DeleteFavorite 删除收藏。
func (f *Flows) DeleteFavorite(ctx context.Context, userID, id string) error {
	c := domain.NewCtx(ctx, userID, domain.Request{})
	return f.act(c, "删除收藏", func(c *domain.Ctx) error { return f.Favorites.Delete(c, id) })
}
