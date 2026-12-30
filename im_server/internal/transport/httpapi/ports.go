// Package httpapi 提供 HTTP 接口：解析请求、鉴权，并把业务错误转成状态码。
package httpapi

import (
	"context"
	"io"
	"iter"

	"agenthub/internal/legacy/domain/agent"
	"agenthub/internal/legacy/domain/artifact"
	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/deployment"
	"agenthub/internal/legacy/domain/favorite"
	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/identity"
	"agenthub/internal/legacy/domain/memory"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/legacy/domain/skill"
	"agenthub/internal/legacy/domain/workspace"
	"agenthub/internal/shared/event"
)

// AuthService 是鉴权接口需要的业务能力。
type AuthService interface {
	Register(ctx context.Context, in identity.Registration) (identity.Login, error)
	Login(ctx context.Context, login, password string) (identity.Login, error)
	Authenticate(ctx context.Context, token string) (identity.User, error)
	Logout(ctx context.Context, token string) error
}

// Pinger 检查一个外部依赖是否可用。
type Pinger interface {
	Ping(ctx context.Context) error
}

// ConversationService 管理会话。
type ConversationService interface {
	Create(ctx context.Context, userID string, draft conversation.Draft) (conversation.Conversation, error)
	Get(ctx context.Context, userID, id string) (conversation.Conversation, error)
	List(ctx context.Context, userID string) ([]conversation.Summary, error)
	Activity(ctx context.Context, userID string) ([]conversation.Activity, error)
	Update(ctx context.Context, userID, id string, changes conversation.Changes) (conversation.Conversation, error)
	Delete(ctx context.Context, userID, id string) error
}

// MessageService 发送和查询消息。
type MessageService interface {
	Post(ctx context.Context, userID string, draft message.Draft) (message.Message, error)
	List(ctx context.Context, userID, conversationID, beforeID string, limit int) (message.Window, error)
	Record(ctx context.Context, userID, messageID, kind string, payload map[string]any) (message.Action, error)
}

// EventService 订阅会话的事件流。
type EventService interface {
	Subscribe(ctx context.Context, userID, conversationID, cursor string) (iter.Seq2[event.Frame, error], error)
}

// TaskService 启动和查询任务。
type TaskService interface {
	Start(ctx context.Context, userID, conversationID, messageID string, mode run.Mode) (run.Run, error)
	Regenerate(ctx context.Context, userID, conversationID, messageID string, mode run.Mode) (run.Run, error)
	Get(ctx context.Context, userID, runID string) (run.Run, error)
	List(ctx context.Context, userID, conversationID string) ([]run.Run, error)
	ListActive(ctx context.Context, userID string) (active, recent []run.Run, err error)
}

// RunService 查看和控制进行中的任务。
type RunService interface {
	Cancel(ctx context.Context, userID, runID string) (run.Run, error)
	Events(ctx context.Context, userID, runID, agentID string) ([]run.Event, error)
	Watch(ctx context.Context, userID, runID, agentID, cursor string) (iter.Seq2[run.StreamItem, error], error)
	ContextUsage(ctx context.Context, userID, runID string) ([]map[string]any, error)
	Confirmations(ctx context.Context, userID, runID string) ([]map[string]any, error)
	Resolve(ctx context.Context, userID, runID, confirmationID string, approved bool, reason string) (map[string]any, error)
}

// QuestionService 提交对智能体提问的回答。
type QuestionService interface {
	Answer(ctx context.Context, userID, runID, questionID string, answers []run.Answer, fileIDs []string) (map[string]any, message.Message, error)
}

// FavoriteService 管理收藏。
type FavoriteService interface {
	List(ctx context.Context, userID, conversationID string) ([]favorite.Favorite, error)
	Create(ctx context.Context, userID, conversationID, title, content string) (favorite.Favorite, error)
	CreateFromMessage(ctx context.Context, userID, messageID, title string) (favorite.Favorite, error)
	Update(ctx context.Context, userID, id string, changes favorite.Changes) (favorite.Favorite, error)
	Delete(ctx context.Context, userID, id string) error
}

// FileService 管理附件。
type FileService interface {
	Upload(ctx context.Context, userID, name, mimeType string, content io.Reader) (file.File, error)
	List(ctx context.Context, userID, before string, limit int) (file.Page, error)
	Download(ctx context.Context, userID, fileID string) (file.File, io.ReadCloser, error)
	Delete(ctx context.Context, userID, fileID string) (file.File, error)
}

// ArtifactService 管理上传的产物。
type ArtifactService interface {
	Upload(ctx context.Context, userID, name, contentType string, content []byte) (artifact.Artifact, error)
	List(ctx context.Context, userID string) ([]artifact.Artifact, error)
	Open(ctx context.Context, userID, id string) (artifact.Artifact, io.ReadCloser, error)
	Bundle(ctx context.Context, userID string, items []artifact.Inline) ([]byte, error)
}

// WorkspaceService 导入目录，并处理任务产生的文件修改。
type WorkspaceService interface {
	Import(ctx context.Context, userID, conversationID string, files []workspace.ImportFile) (conversation.Conversation, error)
	ApplyEdit(ctx context.Context, userID, runID, editID string) (map[string]any, error)
	SaveText(ctx context.Context, userID, runID, path, content, baseSHA string) (map[string]any, error)
	History(ctx context.Context, userID, runID, path string) (map[string]any, error)
	Revert(ctx context.Context, userID, runID, path string, version int) (map[string]any, error)
}

// AgentRemover 删除智能体，并清理会话设置。
type AgentRemover interface {
	Delete(ctx context.Context, userID, agentID string) error
}

// AgentCatalog 查询和修改智能体。
type AgentCatalog interface {
	ListAgents(ctx context.Context, userID string) ([]agent.Agent, error)
	GetAgent(ctx context.Context, userID, agentID string) (agent.Agent, error)
	CreateAgent(ctx context.Context, userID string, draft agent.Draft) (agent.Agent, error)
	UpdateAgent(ctx context.Context, userID, agentID string, changes agent.Changes) (agent.Agent, error)
	ListContexts(ctx context.Context, userID string) ([]map[string]any, error)
	BuildAgent(ctx context.Context, turns []agent.BuilderTurn, draft map[string]any) (agent.BuilderReply, error)
}

// ToolCatalog 查询工具，并按智能体保存工具设置。
type ToolCatalog interface {
	ListTools(ctx context.Context) ([]agent.Tool, error)
	GetToolConfig(ctx context.Context, userID, agentID string) (map[string]any, error)
	UpdateToolConfig(ctx context.Context, userID, agentID string, config map[string]any) (map[string]any, error)
}

// SkillCatalog 管理技能。
type SkillCatalog interface {
	ListSkills(ctx context.Context) ([]skill.Skill, error)
	GetSkill(ctx context.Context, id string) (skill.Skill, error)
	CreateSkill(ctx context.Context, userID string, s skill.Skill) (skill.Skill, error)
	UpdateSkill(ctx context.Context, userID string, s skill.Skill) (skill.Skill, error)
	CopySkill(ctx context.Context, userID, id string) (skill.Skill, error)
	DeleteSkill(ctx context.Context, userID, id string) error
}

// DeploymentService 管理自己的部署。
type DeploymentService interface {
	ListDeployments(ctx context.Context, ownerID string) ([]deployment.Deployment, error)
	StopDeployment(ctx context.Context, ownerID, id string) (deployment.Deployment, error)
	RestartDeployment(ctx context.Context, ownerID, id string) (deployment.Deployment, error)
	KeepAliveDeployment(ctx context.Context, ownerID, id string) error
	DownloadDeployment(ctx context.Context, ownerID, id string) (io.ReadCloser, error)
}

// MemoryService 查看和管理长期记忆。
type MemoryService interface {
	List(ctx context.Context, userID string, filter memory.Filter) (map[string]any, error)
	Get(ctx context.Context, userID, blockID string) (map[string]any, error)
	Delete(ctx context.Context, userID, blockID string) (map[string]any, error)
	Source(ctx context.Context, userID, sourceID string) (map[string]any, error)
	Document(ctx context.Context, userID string) (map[string]any, error)
	Recall(ctx context.Context, userID, query string, settings map[string]any) (map[string]any, error)
	ListConversations(ctx context.Context, userID string) ([]map[string]string, error)
}

// MemoryBatchService 查看和处理整理批次。
type MemoryBatchService interface {
	ListMemoryBatches(ctx context.Context, userID string, page, pageSize int) (map[string]any, error)
	GetMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error)
	RetryMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error)
	DeleteMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error)
}

// MemorySettings 读取和保存记忆的设置。
type MemorySettings interface {
	GetRetrievalSettings(ctx context.Context, userID string) (map[string]any, error)
	UpdateRetrievalSettings(ctx context.Context, userID string, settings map[string]any) (map[string]any, error)
	GetProcessingSettings(ctx context.Context, userID string) (map[string]any, error)
	UpdateProcessingSettings(ctx context.Context, userID string, settings map[string]any) (map[string]any, error)
}
