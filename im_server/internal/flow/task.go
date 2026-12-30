package flow

import (
	"context"

	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/shared/fault"
)

const maxAnswerFiles = 10

// Start 是启动任务的请求。MessageID 为空时先发送 Draft 里的消息。
type Start struct {
	ConversationID string
	MessageID      string
	Mode           string
	Draft          chat.MessageDraft
}

// Started 是启动的任务，以及刚发送的消息。
type Started struct {
	Run     task.RunView
	Message *chat.MessageView
}

// StartTask 为一条消息启动任务。消息已经有进行中的任务时，直接返回那个任务。
func (f *Flows) StartTask(ctx context.Context, userID string, start Start) (Started, error) {
	var started Started
	if err := f.Tasks.CheckMode(start.Mode); err != nil {
		return started, err //nolint:wrapcheck // 错误直接返回给用户
	}
	if start.MessageID == "" {
		message, err := f.PostMessage(ctx, userID, start.Draft)
		if err != nil {
			return started, err
		}
		start.MessageID, started.Message = message.ID, &message
	}
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: start.ConversationID, MessageID: start.MessageID, Mode: start.Mode})
	steps := append([]domain.Step{
		step("读取会话", f.Conversations.Load),
		step("读取消息", f.Messages.Load),
		step("使用进行中的任务", f.Tasks.UseActive),
	}, f.launchSteps()...)
	view, err := runView(c, run(c, steps...))
	if err != nil {
		return Started{}, err
	}
	started.Run = view
	if started.Message != nil {
		started.Message.RunID, started.Message.Status = view.ID, view.Status
	}
	return started, nil
}

// launchSteps 创建任务并交给后台。会话和消息要先读取。
func (f *Flows) launchSteps() []domain.Step {
	return []domain.Step{
		step("读取智能体", f.Agents.LoadVisible),
		{Name: "创建任务", Run: f.Tasks.Create, Undo: f.Tasks.UseExisting},
		step("关联消息", f.Messages.Assign),
		step("通知任务创建", f.Tasks.Created),
		step("发布事件", f.Events.Publish),
		step("交给后台", func(c *domain.Ctx) error { f.dispatcher.Dispatch(c.Task.Run.ID()); return nil }),
	}
}

func runView(c *domain.Ctx, err error) (task.RunView, error) {
	if err != nil {
		return task.RunView{}, err
	}
	current, err := task.RunOf(c)
	if err != nil {
		return task.RunView{}, err //nolint:wrapcheck // 错误里已经写明缺少的数据
	}
	return current.View(), nil
}

// Regenerate 删除上一次的回复，用同一条消息重新启动任务。
func (f *Flows) Regenerate(ctx context.Context, userID, conversationID, messageID, mode string) (task.RunView, error) {
	c := domain.NewCtx(ctx, userID, domain.Request{ConversationID: conversationID, MessageID: messageID, Mode: mode})
	steps := append([]domain.Step{
		step("检查执行方式", func(*domain.Ctx) error { return f.Tasks.CheckMode(mode) }),
		step("读取会话", f.Conversations.Load),
		step("读取消息", f.Messages.Load),
		step("检查上一次任务", f.Tasks.CheckIdle),
		step("删除回复", f.Messages.RemoveReplies),
		step("删除上一次任务", f.Tasks.Discard),
		step("删除事件", f.Events.ForgetRun),
		step("通知重新生成", f.Messages.Regenerated),
	}, f.launchSteps()...)
	return runView(c, run(c, steps...))
}

// ListTasks 返回会话里的任务。
func (f *Flows) ListTasks(ctx context.Context, userID, conversationID string) ([]*task.Run, error) {
	if _, err := f.Conversations.Get(ctx, userID, conversationID); err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return f.Tasks.List(ctx, conversationID) //nolint:wrapcheck // 同上
}

// Answered 是 agent_flow 保存的提问记录，以及聊天里的回答。
type Answered struct {
	Item    map[string]any
	Message *chat.MessageView
}

// AnswerQuestion 提交对智能体提问的回答。
func (f *Flows) AnswerQuestion(ctx context.Context, userID, runID, questionID string, answers []task.Answer, fileIDs []string) (Answered, error) {
	if len(fileIDs) > maxAnswerFiles {
		return Answered{}, fault.Invalid("每次最多 10 个附件")
	}
	question, err := f.Tasks.Question()
	if err != nil {
		return Answered{}, err //nolint:wrapcheck // 错误直接返回给用户
	}
	c := domain.NewCtx(ctx, userID, domain.Request{RunID: runID})
	answerID := question.AnswerID(questionID)
	err = run(c,
		step("读取任务", f.Tasks.Load),
		// 提交超时也可能已经被接受，所以失败时不取消占用，由定时清理判断。
		step("占用附件", func(c *domain.Ctx) error { return f.Files.Hold(c, answerID, c.Task.Run.ConversationID(), fileIDs) }),
		step("上传附件", func(c *domain.Ctx) error { return f.Files.Send(c, fileIDs) }),
		step("提交回答", func(c *domain.Ctx) error { return f.Tasks.Answer(c, questionID, answers) }),
		step("保存回答", question.Answered),
		step("发布事件", f.Events.Publish),
	)
	if err != nil {
		return Answered{}, err
	}
	view, err := f.currentMessage(c, answerID)
	return Answered{Item: c.Task.Item, Message: view}, err
}

// currentMessage 返回消息和它附件的当前状态。
func (f *Flows) currentMessage(c *domain.Ctx, id string) (*chat.MessageView, error) {
	message, err := f.Messages.Find(c, id)
	if err != nil || message == nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	if err := f.Files.Describe(c, message.FileIDs()); err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	f.Messages.FillFiles(c, message)
	view := message.View()
	return &view, nil
}

// edit 读取任务，再处理它的工作目录里的文件。
func (f *Flows) edit(ctx context.Context, userID, runID string, action func(c *domain.Ctx) (map[string]any, error)) (value map[string]any, err error) {
	c := domain.NewCtx(ctx, userID, domain.Request{RunID: runID})
	err = run(c, step("读取任务", f.Tasks.Load), step("处理文件", func(c *domain.Ctx) (err error) {
		value, err = action(c)
		return err
	}))
	return value, err
}

// ApplyEdit 确认并写入智能体提出的修改。
func (f *Flows) ApplyEdit(ctx context.Context, userID, runID, editID string) (map[string]any, error) {
	return f.edit(ctx, userID, runID, func(c *domain.Ctx) (map[string]any, error) { return f.Workspaces.ApplyEdit(c, editID) })
}

// SaveText 保存用户在文档卡片里的修改。
func (f *Flows) SaveText(ctx context.Context, userID, runID, path, content, baseSHA string) (map[string]any, error) {
	return f.edit(ctx, userID, runID, func(c *domain.Ctx) (map[string]any, error) {
		return f.Workspaces.SaveText(c, path, content, baseSHA)
	})
}

// FileHistory 返回文件的历史版本。
func (f *Flows) FileHistory(ctx context.Context, userID, runID, path string) (map[string]any, error) {
	return f.edit(ctx, userID, runID, func(c *domain.Ctx) (map[string]any, error) { return f.Workspaces.FileHistory(c, path) })
}

// RevertFile 把文件恢复到指定版本。
func (f *Flows) RevertFile(ctx context.Context, userID, runID, path string, version int) (map[string]any, error) {
	return f.edit(ctx, userID, runID, func(c *domain.Ctx) (map[string]any, error) {
		return f.Workspaces.RevertFile(c, path, version)
	})
}
