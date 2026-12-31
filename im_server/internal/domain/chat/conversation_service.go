package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

// Deps 是会话业务的依赖，全部来自 infra 的统一接口。
type Deps struct {
	Conversations interfaces.ConversationRepository
	Messages      interfaces.MessageRepository
	Favorites     interfaces.FavoriteRepository
	IDs           interfaces.IDGenerator
	Registry      *kernel.Registry
	Now           func() time.Time
	// DefaultMode 是没有指定执行方式时使用的值。
	DefaultMode string
}

func (d Deps) now() clock.Seconds { return clock.From(d.Now()) }

func (d Deps) types() contents { return contents{registry: d.Registry} }

func (d Deps) owned(ctx context.Context, userID, id string) (*Conversation, error) {
	record, err := d.Conversations.FindOwned(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("find conversation: %w", err)
	}
	return &Conversation{data: record}, nil
}

// ConversationService 管理会话。
type ConversationService struct{ deps Deps }

// NewConversationService 创建会话服务。
func NewConversationService(deps Deps) *ConversationService { return &ConversationService{deps: deps} }

// ConversationOf 取回流程里的会话。
func ConversationOf(c *domain.Ctx) (*Conversation, error) {
	conversation, ok := c.Chat.Conversation.(*Conversation)
	if !ok {
		return nil, domain.Missing("Chat.Conversation")
	}
	return conversation, nil
}

// Get 返回自己的会话。
func (s *ConversationService) Get(ctx context.Context, userID, id string) (*Conversation, error) {
	return s.deps.owned(ctx, userID, id)
}

// List 返回自己的全部会话，最近有活动的在前。
func (s *ConversationService) List(ctx context.Context, userID string) ([]Summary, error) {
	records, counts, latest, err := s.stats(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]Summary, 0, len(records))
	for _, record := range records {
		conversation := Conversation{data: record}
		summary := Summary{ConversationView: conversation.View(), MessageCount: counts[record.ID]}
		if last, found := latest[record.ID]; found {
			view := (&Message{data: last, types: s.deps.types()}).View()
			summary.LastMessage = &view
		}
		result = append(result, summary)
	}
	return result, nil
}

// Activity 返回各个会话的消息数，用来计算未读。
func (s *ConversationService) Activity(ctx context.Context, userID string) ([]Activity, error) {
	records, counts, latest, err := s.stats(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]Activity, 0, len(records))
	for _, record := range records {
		result = append(result, Activity{ConversationID: record.ID, MessageCount: counts[record.ID],
			LastMessageAt: latest[record.ID].CreatedAt, UpdatedAt: record.UpdatedAt})
	}
	return result, nil
}

func (s *ConversationService) stats(ctx context.Context, userID string) ([]interfaces.ConversationRecord, map[string]int,
	map[string]interfaces.MessageRecord, error) {
	records, err := s.deps.Conversations.ListOwned(ctx, userID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list conversations: %w", err)
	}
	ids := make([]string, len(records))
	for i, record := range records {
		ids[i] = record.ID
	}
	counts, err := s.deps.Messages.Counts(ctx, ids)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("count messages: %w", err)
	}
	latest, err := s.deps.Messages.Latest(ctx, ids)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("latest messages: %w", err)
	}
	return records, counts, latest, nil
}

// Titles 返回自己全部会话的标题。
func (s *ConversationService) Titles(ctx context.Context, userID string) (map[string]string, error) {
	records, err := s.deps.Conversations.ListOwned(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	titles := make(map[string]string, len(records))
	for _, record := range records {
		titles[record.ID] = record.Title
	}
	return titles, nil
}

// Load 读取流程里的会话。
func (s *ConversationService) Load(c *domain.Ctx) error {
	conversation, err := s.deps.owned(c, c.User.ID, c.Request.ConversationID)
	if err != nil {
		return err
	}
	c.Chat.Conversation = conversation
	return nil
}

// Draft 准备新会话。智能体和工作目录检查完以后由 Create 保存。
func (s *ConversationService) Draft(c *domain.Ctx, draft ConversationDraft) error {
	var source *Conversation
	if id := draft.CopyFrom + draft.DispatchedBy; id != "" { // 两者不会同时使用
		found, err := s.deps.owned(c, c.User.ID, id)
		if err != nil {
			return fmt.Errorf("copy settings: %w", err)
		}
		source = found
	}
	id := draft.ID
	if id == "" {
		id = s.deps.IDs.NewID()
	}
	conversation, err := newConversation(id, c.User.ID, draft, source, s.deps.DefaultMode, s.deps.now())
	if err != nil {
		return err
	}
	if draft.DispatchedBy != "" {
		conversation.attach(source)
	}
	c.Chat.Conversation, c.Chat.AgentIDs = conversation, conversation.agentIDs()
	c.Chat.Directory = strings.TrimSpace(draft.WorkspacePath)
	return nil
}

// CheckAgents 确认会话设置里的智能体用户都能使用。
func (s *ConversationService) CheckAgents(c *domain.Ctx) error {
	conversation, err := ConversationOf(c)
	if err != nil || len(c.Chat.AgentIDs) == 0 {
		return err
	}
	return conversation.checkAgents(c.Agent.Visible)
}

// Create 保存新会话，并复制收藏。
func (s *ConversationService) Create(c *domain.Ctx, draft ConversationDraft) error {
	conversation, err := ConversationOf(c)
	if err != nil {
		return err
	}
	if c.Chat.Directory != "" {
		conversation.useDirectory(c.Chat.Directory, c.Agent.DirectoryID)
	}
	if err := s.deps.Conversations.Insert(c, conversation.data); err != nil {
		return fmt.Errorf("insert conversation: %w", err)
	}
	if err := s.copyFavorites(c, draft.CopyFrom, conversation.ID()); err != nil {
		return err
	}
	s.announce(c, event.ConversationCreated, conversation)
	return nil
}

func (s *ConversationService) copyFavorites(ctx context.Context, sourceID, targetID string) error {
	if sourceID == "" {
		return nil
	}
	records, err := s.deps.Favorites.List(ctx, sourceID)
	if err != nil {
		return fmt.Errorf("list favorites: %w", err)
	}
	for _, record := range records {
		copied := (&Favorite{data: record}).copyTo(s.deps.IDs.NewID(), targetID)
		if err := s.deps.Favorites.Insert(ctx, copied.data); err != nil {
			return fmt.Errorf("copy favorite: %w", err)
		}
	}
	return nil
}

// Change 读取会话并合并修改。智能体和工作目录检查完以后由 Update 保存。
func (s *ConversationService) Change(c *domain.Ctx, changes ConversationChanges) error {
	if err := s.Load(c); err != nil {
		return err
	}
	conversation, err := ConversationOf(c)
	if err != nil {
		return err
	}
	if err := conversation.change(changes, s.deps.now()); err != nil {
		return err
	}
	if changes.LeadAgentID != nil || changes.MemberAgentIDs != nil {
		c.Chat.AgentIDs = conversation.agentIDs()
	}
	if path, changed := changedPath(conversation, changes); changed {
		c.Chat.Directory = path
	}
	return nil
}

func changedPath(conversation *Conversation, changes ConversationChanges) (string, bool) {
	if changes.WorkspacePath == nil {
		return "", false
	}
	path := strings.TrimSpace(*changes.WorkspacePath)
	return path, path != conversation.WorkspacePath()
}

// Update 保存修改后的会话。
func (s *ConversationService) Update(c *domain.Ctx, changes ConversationChanges) error {
	conversation, err := ConversationOf(c)
	if err != nil {
		return err
	}
	if path, changed := changedPath(conversation, changes); changed {
		if err := s.setDirectory(c, conversation, path, c.Agent.DirectoryID); err != nil {
			return err
		}
	}
	if err := s.deps.Conversations.Update(c, conversation.data); err != nil {
		return fmt.Errorf("update conversation: %w", err)
	}
	s.announce(c, event.ConversationUpdated, conversation)
	return nil
}

func (s *ConversationService) setDirectory(ctx context.Context, conversation *Conversation, path, id string) error {
	conversation.useDirectory(path, id)
	if err := s.deps.Conversations.SetDirectory(ctx, conversation.ID(), path, id); err != nil {
		return fmt.Errorf("set directory: %w", err)
	}
	return nil
}

// SaveWorkspace 记录刚为会话创建的工作目录。同时创建时使用先保存的那一个。
func (s *ConversationService) SaveWorkspace(c *domain.Ctx) error {
	conversation, err := ConversationOf(c)
	if err != nil || c.Agent.WorkspaceID == "" {
		return err
	}
	used, err := s.deps.Conversations.SetManagedWorkspace(c, conversation.ID(), c.Agent.WorkspaceID)
	if err != nil {
		return fmt.Errorf("save workspace: %w", err)
	}
	conversation.data.Workspace.ManagedID = used
	return nil
}

// UseWorkspace 让会话改用系统创建的目录。用户指定的目录只解除关联。
func (s *ConversationService) UseWorkspace(c *domain.Ctx) error {
	conversation, err := ConversationOf(c)
	if err != nil {
		return err
	}
	if err := s.setDirectory(c, conversation, "", ""); err != nil {
		return err
	}
	s.announce(c, event.ConversationUpdated, conversation)
	return nil
}

func (s *ConversationService) announce(c *domain.Ctx, name string, conversation *Conversation) {
	c.Emit(event.Event{Name: name, ConversationID: conversation.ID(),
		Payload: map[string]any{"conversation": conversation.View()}})
}

// ForgetAgent 在智能体删除后，把它从会话设置里去掉。历史消息保留。
func (s *ConversationService) ForgetAgent(ctx context.Context, ownerID, agentID string) error {
	if err := s.deps.Conversations.RemoveAgent(ctx, ownerID, agentID); err != nil {
		return fmt.Errorf("remove agent from conversations: %w", err)
	}
	return nil
}

// MarkDeleting 标记会话正在删除，之后用户不再看到它。
func (s *ConversationService) MarkDeleting(c *domain.Ctx) error {
	if err := s.Load(c); err != nil {
		return err
	}
	if err := s.deps.Conversations.MarkDeleting(c, c.Request.ConversationID); err != nil {
		return fmt.Errorf("mark conversation deleting: %w", err)
	}
	return nil
}

// Deleting 返回没有删除完的会话。
func (s *ConversationService) Deleting(ctx context.Context, limit int) ([]*Conversation, error) {
	records, err := s.deps.Conversations.ListDeleting(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list deleting conversations: %w", err)
	}
	items := make([]*Conversation, 0, len(records))
	for _, record := range records {
		items = append(items, &Conversation{data: record})
	}
	return items, nil
}

// LoadDeleting 读取正在删除的会话，已经删除完时结束流程。
func (s *ConversationService) LoadDeleting(c *domain.Ctx) error {
	record, err := s.deps.Conversations.GetDeleting(c, c.Request.ConversationID)
	if fault.Is(err, fault.KindNotFound) {
		return domain.ErrDone
	}
	if err != nil {
		return fmt.Errorf("get conversation: %w", err)
	}
	c.Chat.Conversation = &Conversation{data: record}
	return nil
}

// RemoveContent 删除会话的消息和收藏，可以重复执行。
func (s *ConversationService) RemoveContent(c *domain.Ctx) error {
	if err := s.deps.Messages.RemoveByConversation(c, c.Request.ConversationID); err != nil {
		return fmt.Errorf("remove messages: %w", err)
	}
	if err := s.deps.Favorites.RemoveByConversation(c, c.Request.ConversationID); err != nil {
		return fmt.Errorf("remove favorites: %w", err)
	}
	return nil
}

// Delete 删除会话本身，在其他数据都删除以后执行。
func (s *ConversationService) Delete(c *domain.Ctx) error {
	if err := s.deps.Conversations.Delete(c, c.Request.ConversationID); err != nil {
		return fmt.Errorf("delete conversation: %w", err)
	}
	return nil
}
