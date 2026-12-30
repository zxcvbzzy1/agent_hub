package agent

import (
	"fmt"
	"io"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

// Limits 是目录导入的上限。
type Limits struct {
	FileBytes  int64 `json:"file_bytes"`
	TotalBytes int64 `json:"total_bytes"`
	Files      int   `json:"files"`
}

// ImportLimits 是当前使用的上限。
var ImportLimits = Limits{FileBytes: 20 << 20, TotalBytes: 200 << 20, Files: 5000}

// ImportFile 是要导入的一个文件，Path 是目录里的相对路径。
type ImportFile struct {
	Path string
	Size int64
	Open func() (io.ReadCloser, error)
}

// CheckImport 检查文件清单。
func CheckImport(files []ImportFile) error {
	if len(files) == 0 {
		return fault.Invalid("目录里没有文件")
	}
	if len(files) > ImportLimits.Files {
		return fault.New(fault.KindTooLarge, "目录里的文件数量超过上限")
	}
	seen := make(map[string]bool, len(files))
	var total int64
	for _, file := range files {
		if !validPath(file.Path) {
			return fault.Invalid("导入路径必须是目录内的相对路径: " + file.Path)
		}
		if seen[file.Path] {
			return fault.Invalid("导入路径重复: " + file.Path)
		}
		seen[file.Path] = true
		total += file.Size
		if file.Size > ImportLimits.FileBytes || total > ImportLimits.TotalBytes {
			return fault.New(fault.KindTooLarge, "目录导入超过文件大小或总大小限制")
		}
	}
	return nil
}

func validPath(path string) bool {
	if path == "" || strings.ContainsAny(path, "\\:\x00") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// WorkspaceService 管理工作目录和里面的文件。文件都在 agent_flow 所在的机器上。
type WorkspaceService struct{ gateway interfaces.WorkspaceGateway }

// NewWorkspaceService 创建工作目录服务。
func NewWorkspaceService(gateway interfaces.WorkspaceGateway) *WorkspaceService {
	return &WorkspaceService{gateway: gateway}
}

// Register 登记用户指定的已有目录，没有指定时跳过。
func (s *WorkspaceService) Register(c *domain.Ctx) error {
	if c.Chat.Directory == "" {
		return nil
	}
	id, err := s.gateway.CreateWorkspace(c, c.User.ID, c.Chat.Directory)
	if err != nil {
		return fmt.Errorf("register directory: %w", err)
	}
	c.Agent.DirectoryID = id
	return nil
}

func (s *WorkspaceService) create(c *domain.Ctx) error {
	id, err := s.gateway.CreateWorkspace(c, c.User.ID, "")
	if err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}
	c.Agent.WorkspaceID = id
	return nil
}

// CreateForRun 在启动任务之前，为还没有工作目录的会话创建一个。
func (s *WorkspaceService) CreateForRun(c *domain.Ctx) error {
	if c.Chat.Conversation == nil || c.Task.Run == nil {
		return domain.Missing("Chat.Conversation 或 Task.Run")
	}
	if c.Task.Run.WorkspaceID() != "" || c.Chat.Conversation.WorkspaceID() != "" {
		return nil
	}
	return s.create(c)
}

// CreateForImport 在导入之前，为还没有系统目录的会话创建一个。导入不会修改用户指定的目录。
func (s *WorkspaceService) CreateForImport(c *domain.Ctx) error {
	if c.Chat.Conversation == nil {
		return domain.Missing("Chat.Conversation")
	}
	if c.Chat.Conversation.ManagedID() != "" {
		return nil
	}
	return s.create(c)
}

// Import 把文件写进系统为会话创建的目录，同名文件会被替换。
func (s *WorkspaceService) Import(c *domain.Ctx, files []ImportFile) error {
	if c.Chat.Conversation == nil {
		return domain.Missing("Chat.Conversation")
	}
	ref := interfaces.WorkspaceRef{ID: c.Chat.Conversation.ManagedID(), OwnerID: c.User.ID}
	for _, file := range files {
		if err := s.write(c, ref, file); err != nil {
			return err
		}
	}
	return nil
}

func (s *WorkspaceService) write(c *domain.Ctx, ref interfaces.WorkspaceRef, file ImportFile) error {
	content, err := file.Open()
	if err != nil {
		return fmt.Errorf("open import file: %w", err)
	}
	defer func() { _ = content.Close() }()
	return wrap("write import file", s.gateway.WriteFile(c, ref, file.Path, content))
}

// Remove 删除系统为会话创建的目录。用户指定的已有目录不删除。
func (s *WorkspaceService) Remove(c *domain.Ctx) error {
	if c.Chat.Conversation == nil {
		return domain.Missing("Chat.Conversation")
	}
	id := c.Chat.Conversation.ManagedID()
	if id == "" {
		return nil
	}
	if err := s.gateway.DeleteWorkspace(c, c.Chat.Conversation.OwnerID(), id); err != nil && !notFound(err) {
		return fmt.Errorf("delete workspace: %w", err)
	}
	return nil
}

// ref 返回任务产物所在的目录。
func ref(c *domain.Ctx) (interfaces.WorkspaceRef, error) {
	if c.Task.Run == nil {
		return interfaces.WorkspaceRef{}, domain.Missing("Task.Run")
	}
	return interfaces.WorkspaceRef{ID: c.Task.Run.WorkspaceID(), OwnerID: c.User.ID}, nil
}

// ApplyEdit 确认并写入智能体提出的修改。
func (s *WorkspaceService) ApplyEdit(c *domain.Ctx, editID string) (map[string]any, error) {
	target, err := ref(c)
	if err != nil {
		return nil, err
	}
	value, err := s.gateway.ApplyEdit(c, target, editID)
	return value, wrap("apply edit", err)
}

// SaveText 保存用户在文档卡片里的修改。文件已被改过时返回冲突。
func (s *WorkspaceService) SaveText(c *domain.Ctx, path, content, baseSHA string) (map[string]any, error) {
	target, err := ref(c)
	if err != nil {
		return nil, err
	}
	value, err := s.gateway.SaveText(c, target, path, content, baseSHA)
	return value, wrap("save text", err)
}

// FileHistory 返回文件的历史版本。
func (s *WorkspaceService) FileHistory(c *domain.Ctx, path string) (map[string]any, error) {
	target, err := ref(c)
	if err != nil {
		return nil, err
	}
	value, err := s.gateway.FileHistory(c, target, path)
	return value, wrap("get file history", err)
}

// RevertFile 把文件恢复到指定版本。
func (s *WorkspaceService) RevertFile(c *domain.Ctx, path string, version int) (map[string]any, error) {
	target, err := ref(c)
	if err != nil {
		return nil, err
	}
	value, err := s.gateway.RevertFile(c, target, path, version)
	return value, wrap("revert file", err)
}
