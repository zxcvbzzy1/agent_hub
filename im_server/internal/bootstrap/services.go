package bootstrap

import (
	"fmt"
	"log/slog"
	"time"

	"agenthub/internal/config"
	"agenthub/internal/infra/agentflow"
	"agenthub/internal/infra/localfs"
	"agenthub/internal/infra/mongostore"
	"agenthub/internal/infra/redisstore"
	"agenthub/internal/infra/security"
	"agenthub/internal/transport/httpapi"
	"agenthub/internal/transport/worker"
	"agenthub/internal/usecase/agent"
	"agenthub/internal/usecase/artifact"
	"agenthub/internal/usecase/auth"
	"agenthub/internal/usecase/cleanup"
	"agenthub/internal/usecase/conversation"
	"agenthub/internal/usecase/favorite"
	"agenthub/internal/usecase/file"
	"agenthub/internal/usecase/memory"
	"agenthub/internal/usecase/message"
	"agenthub/internal/usecase/notify"
	"agenthub/internal/usecase/projection"
	"agenthub/internal/usecase/question"
	"agenthub/internal/usecase/runcontrol"
	"agenthub/internal/usecase/task"
	"agenthub/internal/usecase/workspace"
)

const launchWindow = time.Minute

// resources 是已经打开的外部连接。
type resources struct {
	mongo     *mongostore.Client
	redis     *redisstore.Client
	flow      *agentflow.Client
	files     *localfs.Blobs
	artifacts *localfs.Blobs
}

// repositories 是 MongoDB 里的各个仓储。
type repositories struct {
	conversations *mongostore.Conversations
	messages      *mongostore.Messages
	runs          *mongostore.Runs
	favorites     *mongostore.Favorites
	files         *mongostore.Files
	links         *mongostore.FileLinks
}

// services 是装配好的用例。
type services struct {
	auth          *auth.Service
	events        *notify.Service
	files         *file.Service
	messages      *message.Service
	conversations *conversation.Service
	cleanup       *cleanup.Service
	tasks         *task.Service
	questions     *question.Service
	worker        *worker.Worker
}

// build 创建全部用例。依赖都通过构造函数传入，用例之间只通过各自声明的接口配合。
func build(cfg config.Config, res resources, logger *slog.Logger) (services, httpapi.Deps, error) {
	ids, now := security.UUIDs{}, time.Now
	repos := repositories{
		conversations: mongostore.NewConversations(res.mongo), messages: mongostore.NewMessages(res.mongo),
		runs: mongostore.NewRuns(res.mongo), favorites: mongostore.NewFavorites(res.mongo),
		files: mongostore.NewFiles(res.mongo), links: mongostore.NewFileLinks(res.mongo),
	}
	var s services
	var err error
	s.auth, err = auth.New(auth.Deps{
		Users: mongostore.NewUsers(res.mongo), Sessions: mongostore.NewSessions(res.mongo),
		Hasher: security.Argon2id{}, Tokens: security.Tokens{}, IDs: ids, Now: now, TTL: cfg.Auth.SessionTTL,
	})
	if err != nil {
		return services{}, httpapi.Deps{}, fmt.Errorf("build auth service: %w", err)
	}
	stream := redisstore.NewStream(res.redis)
	s.events = notify.New(notify.Deps{Store: mongostore.NewEvents(res.mongo), Stream: stream, Owners: repos.conversations,
		NewID: ids.NewID, Now: now, Logger: logger})
	s.files = file.New(file.Deps{Files: repos.files, Links: repos.links, Messages: repos.messages, Blobs: res.files,
		Remote: res.flow, Events: s.events, NewID: ids.NewID, Now: now, Logger: logger})
	s.messages = message.New(message.Deps{Messages: repos.messages, Conversations: repos.conversations, Files: s.files,
		Agents: res.flow, Events: s.events, NewID: ids.NewID, Now: now})
	s.cleanup = cleanup.New(cleanup.Deps{Conversations: repos.conversations, Runs: repos.runs, Remote: res.flow, Logger: logger,
		Purgers: []cleanup.Purger{repos.messages, repos.favorites, repos.links, s.events}})
	s.conversations = conversation.New(conversation.Deps{Conversations: repos.conversations, Messages: repos.messages,
		Favorites: repos.favorites, Agents: res.flow, Workspaces: res.flow, Cleaner: s.cleanup, Events: s.events,
		NewID: ids.NewID, Now: now})
	buildTasks(&s, res, repos, logger)
	return s, httpDeps(s, res, repos, logger), nil
}

// buildTasks 装配任务的启动、跟踪和提问。
func buildTasks(s *services, res resources, repos repositories, logger *slog.Logger) {
	ids, now := security.UUIDs{}, time.Now
	uploader := agentflow.NewUploader(res.flow, res.files)
	launcher := task.NewLauncher(task.LauncherDeps{Runs: repos.runs, Conversations: repos.conversations,
		Messages: repos.messages, Files: repos.files, Uploader: uploader, Favorites: repos.favorites,
		Runner: res.flow, Workspaces: res.flow})
	s.questions = question.New(question.Deps{Messages: repos.messages, Runs: repos.runs, Runner: res.flow, Files: repos.files,
		Attachments: s.files, Uploader: uploader, Events: s.events, Now: now})
	follower := projection.New(projection.Deps{Runs: repos.runs, Launcher: launcher, Runner: res.flow, Messages: repos.messages,
		Conversations: repos.conversations, Questions: s.questions, Events: s.events, Now: now, Logger: logger,
		LaunchWindow: launchWindow})
	s.worker = worker.New(worker.Deps{Follower: follower, Unfinished: repos.runs, Leases: redisstore.NewLeases(res.redis),
		Logger: logger, Jobs: []worker.Job{
			{Name: "resend-events", Run: s.events.Resend},
			{Name: "sweep-files", Run: s.files.Sweep},
			{Name: "delete-conversations", Run: s.cleanup.Resume},
		}})
	s.tasks = task.New(task.Deps{Runs: repos.runs, Conversations: repos.conversations, Messages: repos.messages,
		Agents: res.flow, Runner: res.flow, EventLog: s.events, Events: s.events, Dispatcher: s.worker,
		NewID: ids.NewID, Now: now})
}

func httpDeps(s services, res resources, repos repositories, logger *slog.Logger) httpapi.Deps {
	ids, now := security.UUIDs{}, time.Now
	memories := memory.New(res.flow, res.flow, res.flow, repos.conversations)
	return httpapi.Deps{
		Auth: s.auth, Conversations: s.conversations, Messages: s.messages, Events: s.events, Tasks: s.tasks,
		Runs: runcontrol.New(repos.runs, res.flow, res.flow), Questions: s.questions,
		Favorites: favorite.New(favorite.Deps{Favorites: repos.favorites, Conversations: repos.conversations,
			Messages: repos.messages, Events: s.events, NewID: ids.NewID, Now: now}),
		Files: s.files,
		Artifacts: artifact.New(artifact.Deps{Artifacts: mongostore.NewArtifacts(res.mongo), Blobs: res.artifacts,
			Deployments: res.flow, NewID: ids.NewID, Now: now, Logger: logger}),
		Workspaces: workspace.New(repos.conversations, repos.runs, res.flow, res.flow, s.events),
		Agents:     res.flow, AgentRemover: agent.New(res.flow, s.cleanup), Tools: res.flow, Skills: res.flow,
		Deployments: res.flow, Memory: memories, MemoryBatches: memories, MemorySettings: res.flow,
		Checks: map[string]httpapi.Pinger{"mongo": res.mongo, "redis": res.redis, "agent_flow": res.flow},
		Logger: logger,
	}
}
