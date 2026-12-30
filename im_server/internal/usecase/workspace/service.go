// Package workspace 实现目录导入和文件修改。文件都在 agent_flow 所在的机器上。
package workspace

import (
	"context"
	"fmt"
	"io"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/legacy/domain/workspace"
	"agenthub/internal/shared/event"
)

// Conversations 读取自己的会话，并更新工作目录。
type Conversations interface {
	FindOwned(ctx context.Context, id, ownerID string) (conversation.Conversation, error)
	SetManagedWorkspace(ctx context.Context, id, workspaceID string) (string, error)
	SetDirectory(ctx context.Context, id, path, workspaceID string) error
}

// Runs 读取自己的任务，任务记录了产物所在的目录。
type Runs interface {
	FindOwned(ctx context.Context, id, ownerID string) (run.Run, error)
}

// RemoteFiles 创建目录并写入文件。
type RemoteFiles interface {
	CreateWorkspace(ctx context.Context, ownerID, path string) (string, error)
	WriteFile(ctx context.Context, ref workspace.Ref, path string, content io.Reader) error
}

// Editor 应用、保存和回退文件修改。
type Editor interface {
	ApplyEdit(ctx context.Context, ref workspace.Ref, editID string) (map[string]any, error)
	SaveText(ctx context.Context, ref workspace.Ref, path, content, baseSHA string) (map[string]any, error)
	FileHistory(ctx context.Context, ref workspace.Ref, path string) (map[string]any, error)
	RevertFile(ctx context.Context, ref workspace.Ref, path string, version int) (map[string]any, error)
}

// Publisher 发布业务事件。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
}

// Service 实现工作目录用例。
type Service struct {
	conversations Conversations
	runs          Runs
	files         RemoteFiles
	editor        Editor
	events        Publisher
}

// New 创建用例。
func New(conversations Conversations, runs Runs, files RemoteFiles, editor Editor, events Publisher) *Service {
	return &Service{conversations: conversations, runs: runs, files: files, editor: editor, events: events}
}

// Import 把目录里的文件写进系统为会话创建的目录，同名文件会被替换，然后让会话使用这个目录。
func (s *Service) Import(ctx context.Context, userID, conversationID string, files []workspace.ImportFile) (conversation.Conversation, error) {
	item, err := s.conversations.FindOwned(ctx, conversationID, userID)
	if err != nil {
		return conversation.Conversation{}, fmt.Errorf("find conversation: %w", err)
	}
	if err := workspace.ValidateImport(files); err != nil {
		return conversation.Conversation{}, err
	}
	if item.Workspace.ManagedID == "" {
		id, err := s.files.CreateWorkspace(ctx, userID, "")
		if err != nil {
			return conversation.Conversation{}, fmt.Errorf("create workspace: %w", err)
		}
		if item.Workspace.ManagedID, err = s.conversations.SetManagedWorkspace(ctx, conversationID, id); err != nil {
			return conversation.Conversation{}, fmt.Errorf("save workspace: %w", err)
		}
	}
	ref := workspace.Ref{ID: item.Workspace.ManagedID, OwnerID: userID}
	for _, one := range files {
		if err := s.write(ctx, ref, one); err != nil {
			return conversation.Conversation{}, err
		}
	}
	item.Workspace.Path, item.Workspace.CustomID = "", ""
	if err := s.conversations.SetDirectory(ctx, conversationID, "", ""); err != nil {
		return conversation.Conversation{}, fmt.Errorf("use workspace: %w", err)
	}
	return item, s.events.Publish(ctx, event.Event{Name: event.ConversationUpdated, ConversationID: item.ID,
		Payload: map[string]any{"conversation": item}})
}

func (s *Service) write(ctx context.Context, ref workspace.Ref, item workspace.ImportFile) error {
	content, err := item.Open()
	if err != nil {
		return fmt.Errorf("open import file: %w", err)
	}
	defer func() { _ = content.Close() }()
	if err := s.files.WriteFile(ctx, ref, item.Path, content); err != nil {
		return fmt.Errorf("write import file: %w", err)
	}
	return nil
}

// ref 用任务找到产物所在的目录。
func (s *Service) ref(ctx context.Context, userID, runID string) (workspace.Ref, error) {
	task, err := s.runs.FindOwned(ctx, runID, userID)
	if err != nil {
		return workspace.Ref{}, fmt.Errorf("find run: %w", err)
	}
	return workspace.Ref{ID: task.WorkspaceID, OwnerID: userID}, nil
}

// ApplyEdit 确认并写入智能体提出的修改。
func (s *Service) ApplyEdit(ctx context.Context, userID, runID, editID string) (map[string]any, error) {
	ref, err := s.ref(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	return s.editor.ApplyEdit(ctx, ref, editID)
}

// SaveText 保存用户在文档卡片里的修改。文件已被改过时返回冲突。
func (s *Service) SaveText(ctx context.Context, userID, runID, path, content, baseSHA string) (map[string]any, error) {
	ref, err := s.ref(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	return s.editor.SaveText(ctx, ref, path, content, baseSHA)
}

// History 返回文件的历史版本。
func (s *Service) History(ctx context.Context, userID, runID, path string) (map[string]any, error) {
	ref, err := s.ref(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	return s.editor.FileHistory(ctx, ref, path)
}

// Revert 把文件恢复到指定版本。
func (s *Service) Revert(ctx context.Context, userID, runID, path string, version int) (map[string]any, error) {
	ref, err := s.ref(ctx, userID, runID)
	if err != nil {
		return nil, err
	}
	return s.editor.RevertFile(ctx, ref, path, version)
}
