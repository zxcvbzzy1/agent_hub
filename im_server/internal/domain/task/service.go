package task

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

const (
	listLimit   = 200
	recentLimit = 20
	purgeBatch  = 20
)

// Deps 是任务业务的依赖，全部来自 infra 的统一接口。
type Deps struct {
	Runs          interfaces.RunRepository
	Gateway       interfaces.RunGateway
	Confirmations interfaces.ConfirmationGateway
	Permissions   interfaces.PermissionGateway
	Training      interfaces.TrainingExports
	IDs           interfaces.IDGenerator
	Registry      *kernel.Registry
	Now           func() time.Time
	Logger        *slog.Logger
	// LaunchWindow 是 agent_flow 不可用时，任务最多等待多久。
	LaunchWindow time.Duration
}

// Service 管理任务。
type Service struct{ deps Deps }

// NewService 创建任务服务。
func NewService(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) now() clock.Seconds { return clock.From(s.deps.Now()) }

func wrap(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}

// RunOf 取回流程里的任务。
func RunOf(c *domain.Ctx) (*Run, error) {
	run, ok := c.Task.Run.(*Run)
	if !ok {
		return nil, domain.Missing("Task.Run")
	}
	return run, nil
}

// CheckMode 检查执行方式是否支持，空表示使用默认的。
func (s *Service) CheckMode(mode string) error {
	if mode == "" {
		return nil
	}
	_, err := findMode(s.deps.Registry, mode)
	return err
}

// Get 返回自己的任务。
func (s *Service) Get(ctx context.Context, userID, id string) (*Run, error) {
	record, err := s.deps.Runs.FindOwned(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("find run: %w", err)
	}
	return &Run{data: record}, nil
}

func restoreAll(records []interfaces.RunRecord) []*Run {
	items := make([]*Run, 0, len(records))
	for _, record := range records {
		items = append(items, &Run{data: record})
	}
	return items
}

// List 返回会话里的任务，新的在前。会话的归属由 flow 检查。
func (s *Service) List(ctx context.Context, conversationID string) ([]*Run, error) {
	records, err := s.deps.Runs.ListByConversation(ctx, conversationID, listLimit)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return restoreAll(records), nil
}

// ListActive 返回自己进行中的任务和最近结束的任务。
func (s *Service) ListActive(ctx context.Context, userID string) (running, recent []*Run, err error) {
	active, err := s.deps.Runs.ListByOwner(ctx, userID, true, listLimit)
	if err != nil {
		return nil, nil, fmt.Errorf("list active runs: %w", err)
	}
	ended, err := s.deps.Runs.ListByOwner(ctx, userID, false, recentLimit)
	if err != nil {
		return nil, nil, fmt.Errorf("list recent runs: %w", err)
	}
	return restoreAll(active), restoreAll(ended), nil
}

// Load 读取流程里的任务，只能读取自己的。
func (s *Service) Load(c *domain.Ctx) error {
	run, err := s.Get(c, c.User.ID, c.Request.RunID)
	if err != nil {
		return err
	}
	c.Task.Run = run
	return nil
}

// previous 返回消息现在的任务，没有时返回 nil。
func (s *Service) previous(c *domain.Ctx) (*Run, error) {
	if c.Chat.Message == nil {
		return nil, domain.Missing("Chat.Message")
	}
	if c.Chat.Message.RunID() == "" {
		return nil, nil
	}
	record, err := s.deps.Runs.Get(c, c.Chat.Message.RunID())
	if fault.Is(err, fault.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get current run: %w", err)
	}
	return &Run{data: record}, nil
}

// UseExisting 在消息已经有进行中的任务，或者已经在别的任务里读过时，直接使用那个任务。
func (s *Service) UseExisting(c *domain.Ctx) error {
	run, err := s.previous(c)
	if err != nil || run == nil {
		return err
	}
	if run.Active() || run.MessageID() != c.Chat.Message.ID() {
		c.Task.Run = run
	}
	return nil
}

// CheckIdle 确认会话里没有进行中的任务，才能重新生成。
func (s *Service) CheckIdle(c *domain.Ctx) error {
	run, err := s.Active(c, c.Request.ConversationID)
	if err == nil && run != nil {
		return fault.Conflict("任务还在进行，请先取消")
	}
	return err
}

// Discard 删除上一次任务。
func (s *Service) Discard(c *domain.Ctx) error {
	if c.Chat.Message == nil {
		return domain.Missing("Chat.Message")
	}
	if id := c.Chat.Message.RunID(); id != "" {
		return s.remove(c, id)
	}
	return nil
}

func (s *Service) remove(ctx context.Context, id string) error {
	if err := s.deps.Gateway.DeleteRun(ctx, id); err != nil && !fault.Is(err, fault.KindNotFound) {
		return fmt.Errorf("delete remote run: %w", err)
	}
	return wrap("delete run", s.deps.Runs.Delete(ctx, id))
}

// Create 选择智能体并保存新任务。它还没有关联到消息，也没有启动。
func (s *Service) Create(c *domain.Ctx) error {
	conversation, message := c.Chat.Conversation, c.Chat.Message
	if conversation == nil || message == nil {
		return domain.Missing("Chat.Conversation 或 Chat.Message")
	}
	name := c.Request.Mode
	if name == "" {
		name = conversation.Mode()
	}
	mode, err := findMode(s.deps.Registry, name)
	if err != nil {
		return err
	}
	scope, bases := conversation.Knowledge()
	run := newRun(draft{
		id: s.deps.IDs.NewID(), conversationID: conversation.ID(), messageID: message.ID(), ownerID: conversation.OwnerID(),
		mode: name, text: message.Text(), memoryWrite: conversation.MemoryWrite(),
		knowledge: interfaces.KnowledgeScope{Mode: scope, BaseIDs: bases},
		lineup:    selectLineup(mode, conversation.LeadAgentID(), conversation.MemberAgentIDs(), message.Mentions(), c.Agent.Visible),
	}, s.now())
	run.replaces = message.RunID()
	if err := s.deps.Runs.Insert(c, run.data); err != nil {
		return fmt.Errorf("insert run: %w", err)
	}
	c.Task.Run = run
	return nil
}

// UseWinner 是 Create 的退回：同一条消息被同时启动两次时，删除没有用上的任务，改用先关联的那一个。
// 其他失败保留任务，由后台继续启动。
func (s *Service) UseWinner(c *domain.Ctx) error {
	run, err := RunOf(c)
	if err != nil {
		return err
	}
	if c.Chat.Message == nil || c.Chat.Message.RunID() == run.replaces {
		return nil
	}
	if err := s.deps.Runs.Delete(c, run.ID()); err != nil {
		return fmt.Errorf("delete unused run: %w", err)
	}
	record, err := s.deps.Runs.Get(c, c.Chat.Message.RunID())
	if err != nil {
		return fmt.Errorf("get winning run: %w", err)
	}
	c.Task.Run = &Run{data: record}
	return nil
}

// Created 通知前端任务已经创建。
func (s *Service) Created(c *domain.Ctx) error {
	run, err := RunOf(c)
	if err != nil {
		return err
	}
	c.Emit(event.Event{Name: event.RunCreated, ConversationID: run.ConversationID(), RunID: run.ID(), MessageID: run.MessageID(),
		Payload: map[string]any{"message_id": run.MessageID(), "run": run.View()}})
	return nil
}

// RemoveAll 停止并删除会话的全部任务，可以重复执行。
func (s *Service) RemoveAll(c *domain.Ctx) error {
	for {
		records, err := s.deps.Runs.ListByConversation(c, c.Request.ConversationID, purgeBatch)
		if err != nil {
			return fmt.Errorf("list runs: %w", err)
		}
		if len(records) == 0 {
			return nil
		}
		for _, record := range records {
			if active(record.Status) {
				if err := s.deps.Runs.RequestCancel(c, record.ID); err != nil {
					return fmt.Errorf("request cancel: %w", err)
				}
			}
			if err := s.remove(c, record.ID); err != nil {
				return err
			}
		}
	}
}
