package flow

import (
	"log/slog"

	"agenthub/internal/domain/agent"
	"agenthub/internal/domain/asset"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/notification"
	"agenthub/internal/domain/task"
)

// Services 是流程要用到的各个业务。
type Services struct {
	Conversations *chat.ConversationService
	Messages      *chat.MessageService
	Favorites     *chat.FavoriteService
	Tasks         *task.Service
	Files         *asset.FileService
	Agents        *agent.Service
	Workspaces    *agent.WorkspaceService
	Memories      *agent.MemoryService
	Events        *notification.Service
	Leases        Leases
	Logger        *slog.Logger
}

// Dispatcher 让后台开始跟踪任务。
type Dispatcher interface{ Dispatch(runID string) }

// DispatchFunc 让普通函数可以作为 Dispatcher。
type DispatchFunc func(runID string)

// Dispatch 实现 Dispatcher。
func (f DispatchFunc) Dispatch(runID string) { f(runID) }

// Flows 是用户请求触发的流程。
type Flows struct {
	Services
	dispatcher Dispatcher
}

// New 创建流程。
func New(services Services, dispatcher Dispatcher) *Flows {
	return &Flows{Services: services, dispatcher: dispatcher}
}
