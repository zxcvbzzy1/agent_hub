package flow

import (
	"context"
	"io"

	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
)

// export 按会话选择任务时，先确认会话是自己的。
func (f *Flows) export(ctx context.Context, userID, conversationID string, query task.TrainingQuery,
	action func(c *domain.Ctx, query task.TrainingQuery) error) error {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: conversationID})
	var steps []domain.Step
	if conversationID != "" {
		steps = append(steps, step("读取会话", f.Conversations.Load),
			step("选择任务", func(c *domain.Ctx) error { return f.Tasks.SelectConversation(c, &query) }))
	}
	return run(c, append(steps, step("导出训练数据", func(c *domain.Ctx) error { return action(c, query) }))...)
}

// PreviewTrainingExport 统计能导出多少训练数据。conversationID 不为空时导出整个会话。
func (f *Flows) PreviewTrainingExport(ctx context.Context, userID, conversationID string, query task.TrainingQuery) (item map[string]any, err error) {
	err = f.export(ctx, userID, conversationID, query, func(c *domain.Ctx, query task.TrainingQuery) (err error) {
		item, err = f.Tasks.PreviewExport(c, query)
		return err
	})
	return item, err
}

// ExportTrainingData 导出训练数据，返回 ZIP。
func (f *Flows) ExportTrainingData(ctx context.Context, userID, conversationID string, query task.TrainingQuery) (content io.ReadCloser, err error) {
	err = f.export(ctx, userID, conversationID, query, func(c *domain.Ctx, query task.TrainingQuery) (err error) {
		content, err = f.Tasks.Export(c, query)
		return err
	})
	return content, err
}

// RateMessage 保存用户对智能体回复的评价。先保存到任务，失败时页面上的评价不变，可以重试。
func (f *Flows) RateMessage(ctx context.Context, userID, messageID, rating string) (chat.MessageView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{MessageID: messageID})
	err := run(c,
		step("读取回复", func(c *domain.Ctx) error { return f.Messages.LoadReply(c, rating) }),
		step("保存到任务", func(c *domain.Ctx) error { return f.Tasks.Rate(c, c.Chat.Message.RunID(), rating) }),
		step("保存到消息", func(c *domain.Ctx) error { return f.Messages.Rate(c, rating) }),
		step("发布事件", f.Events.Publish),
	)
	if err != nil {
		return chat.MessageView{}, err
	}
	return messageView(c)
}
