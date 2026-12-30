package task

import (
	"context"
	"fmt"
	"strings"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/fault"
)

const (
	historyLimit   = 100
	referenceLimit = 2000
)

// Launcher 准备一次运行所需的内容，并在 agent_flow 里启动它。
type Launcher struct{ deps LauncherDeps }

// NewLauncher 创建启动器。
func NewLauncher(deps LauncherDeps) *Launcher { return &Launcher{deps: deps} }

// Launch 启动运行。run_id 固定，超时或重启后可以重复调用，不会执行两次。
func (l *Launcher) Launch(ctx context.Context, task run.Run) error {
	conv, err := l.deps.Conversations.FindOwned(ctx, task.ConversationID, task.OwnerID)
	if err != nil {
		return fmt.Errorf("find conversation: %w", err)
	}
	item, err := l.deps.Messages.Get(ctx, task.MessageID)
	if err != nil {
		return fmt.Errorf("get message: %w", err)
	}
	if task.WorkspaceID == "" {
		if task.WorkspaceID, err = l.workspace(ctx, conv); err != nil {
			return err
		}
	}
	request, err := l.request(ctx, task, item)
	if err != nil {
		return err
	}
	if err := l.deps.Runs.MarkLaunched(ctx, task.ID, task.WorkspaceID); err != nil {
		return fmt.Errorf("mark launched: %w", err)
	}
	if err := l.deps.Runner.StartRun(ctx, request); err != nil {
		return fmt.Errorf("start run: %w", err)
	}
	return nil
}

func (l *Launcher) workspace(ctx context.Context, conv conversation.Conversation) (string, error) {
	if id := conv.Workspace.ID(); id != "" {
		return id, nil
	}
	id, err := l.deps.Workspaces.CreateWorkspace(ctx, conv.OwnerID, "")
	if err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}
	if id, err = l.deps.Conversations.SetManagedWorkspace(ctx, conv.ID, id); err != nil {
		return "", fmt.Errorf("save workspace: %w", err)
	}
	return id, nil
}

func (l *Launcher) request(ctx context.Context, task run.Run, item message.Message) (run.StartRequest, error) {
	history, err := l.deps.Messages.ListBefore(ctx, item, historyLimit)
	if err != nil {
		return run.StartRequest{}, fmt.Errorf("list history: %w", err)
	}
	favorites, err := l.deps.Favorites.List(ctx, task.ConversationID)
	if err != nil {
		return run.StartRequest{}, fmt.Errorf("list favorites: %w", err)
	}
	prompt, fileIDs, err := l.compose(ctx, item)
	if err != nil {
		return run.StartRequest{}, err
	}
	files, err := l.upload(ctx, task.OwnerID, fileIDs)
	if err != nil {
		return run.StartRequest{}, err
	}
	request := run.StartRequest{Run: task, Prompt: prompt, UserQuestion: item.Text(), Files: files}
	for _, old := range history {
		if text := contextText(old); text != "" && old.Status != message.StatusCancelled {
			role := "user"
			if old.SenderType == message.SenderAgent {
				role = "assistant"
			}
			request.History = append(request.History, run.HistoryItem{Role: role, Content: text})
		}
	}
	for _, one := range favorites {
		if one.Enabled {
			request.PinnedContext = append(request.PinnedContext, one.Context())
		}
	}
	return request, nil
}

// compose 把被回复和引用的消息放在本条消息前面，附件也一起发送。
func (l *Launcher) compose(ctx context.Context, item message.Message) (string, []string, error) {
	fileIDs := item.FileIDs()
	var blocks []string
	for _, ref := range []struct{ label, id string }{{"回复", item.ReplyTo}, {"引用", item.QuoteOf}} {
		if ref.id == "" {
			continue
		}
		source, err := l.deps.Messages.Get(ctx, ref.id)
		if fault.Is(err, fault.KindNotFound) || err == nil && source.ConversationID != item.ConversationID {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("get referenced message: %w", err)
		}
		fileIDs = append(fileIDs, source.FileIDs()...)
		if text := clip(contextText(source)); text != "" {
			blocks = append(blocks, fmt.Sprintf("【%s %s】\n%s", ref.label, sender(source), text))
		}
	}
	if len(blocks) == 0 {
		return item.Text(), fileIDs, nil
	}
	return strings.Join(blocks, "\n\n") + "\n\n【本条消息】\n" + item.Text(), fileIDs, nil
}

func (l *Launcher) upload(ctx context.Context, ownerID string, ids []string) ([]run.InputFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	records, err := l.deps.Files.GetMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get files: %w", err)
	}
	var usable []file.File
	var inputs []run.InputFile
	for _, record := range records {
		// 已经删除的附件不再发送，其余内容照常执行。
		if record.Status == file.StatusAttached || record.Status == file.StatusPending {
			usable = append(usable, record)
			inputs = append(inputs, run.InputFile{FileID: record.ID, SHA256: record.SHA256})
		}
	}
	if err := l.deps.Uploader.Upload(ctx, ownerID, usable); err != nil {
		return nil, fmt.Errorf("upload files: %w", err)
	}
	return inputs, nil
}

func sender(m message.Message) string {
	if m.SenderType == message.SenderUser {
		return "用户"
	}
	return "智能体 " + m.SenderID
}

// contextText 返回消息的文字，并附上文件和产物的说明。
func contextText(m message.Message) string {
	lines := []string{m.Text()}
	for _, part := range m.Parts {
		switch part.Type {
		case message.PartFile:
			lines = append(lines, fmt.Sprintf("[附件] %s（file_id: %s）", part.Name, part.FileID))
		case message.PartArtifact:
			artifact, _ := part.Metadata["artifact"].(map[string]any)
			where, _ := artifact["file_path"].(string)
			if where == "" {
				where, _ = artifact["url"].(string)
			}
			if strings.HasPrefix(where, "data:") {
				where = ""
			}
			lines = append(lines, strings.TrimSpace(fmt.Sprintf("[产物] %s %s", part.Title, where)))
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func clip(text string) string {
	runes := []rune(text)
	if len(runes) <= referenceLimit {
		return text
	}
	return string(runes[:referenceLimit]) + "\n…（引用内容已截断）"
}
