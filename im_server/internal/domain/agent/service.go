package agent

import (
	"context"
	"fmt"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

// Service 管理智能体和它们的工具。
type Service struct {
	catalog interfaces.AgentCatalog
	tools   interfaces.ToolCatalog
}

// NewService 创建智能体服务。
func NewService(catalog interfaces.AgentCatalog, tools interfaces.ToolCatalog) *Service {
	return &Service{catalog: catalog, tools: tools}
}

func wrap(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}

// List 返回内置的和用户自己创建的智能体。
func (s *Service) List(ctx context.Context, userID string) ([]Agent, error) {
	records, err := s.catalog.ListAgents(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list agents: %w", err)
	}
	items := make([]Agent, 0, len(records))
	for _, record := range records {
		items = append(items, Agent(record))
	}
	return items, nil
}

// Get 返回一个智能体。
func (s *Service) Get(ctx context.Context, userID, id string) (Agent, error) {
	record, err := s.catalog.GetAgent(ctx, userID, id)
	return Agent(record), wrap("get agent", err)
}

// Create 新建智能体。
func (s *Service) Create(ctx context.Context, userID string, draft Draft) (Agent, error) {
	tools := interfaces.ToolSelection(draft.Tools)
	record, err := s.catalog.CreateAgent(ctx, userID, interfaces.AgentDraft{Name: draft.Name, Type: draft.Type,
		RolePrompt: draft.RolePrompt, Metadata: draft.Metadata, Tools: &tools})
	return Agent(record), wrap("create agent", err)
}

// Update 修改自己的智能体。
func (s *Service) Update(ctx context.Context, userID, id string, changes Changes) (Agent, error) {
	record, err := s.catalog.UpdateAgent(ctx, userID, id, interfaces.AgentChanges{Name: changes.Name,
		RolePrompt: changes.RolePrompt, Metadata: changes.Metadata, Tools: (*interfaces.ToolSelection)(changes.Tools)})
	return Agent(record), wrap("update agent", err)
}

// Delete 删除自己的智能体。会话设置由 flow 里的下一步清理。
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	return wrap("delete agent", s.catalog.DeleteAgent(ctx, userID, id))
}

// ListContexts 返回智能体的上下文设置。
func (s *Service) ListContexts(ctx context.Context, userID string) ([]map[string]any, error) {
	items, err := s.catalog.ListContexts(ctx, userID)
	return items, wrap("list contexts", err)
}

// Build 让创建助手继续对话，并更新草稿。
func (s *Service) Build(ctx context.Context, turns []BuilderTurn, draft map[string]any) (BuilderReply, error) {
	history := make([]interfaces.BuilderTurn, 0, len(turns))
	for _, turn := range turns {
		history = append(history, interfaces.BuilderTurn(turn))
	}
	reply, err := s.catalog.BuildAgent(ctx, history, draft)
	return BuilderReply(reply), wrap("build agent", err)
}

// ListTools 返回工具目录。
func (s *Service) ListTools(ctx context.Context) ([]Tool, error) {
	records, err := s.tools.ListTools(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tools: %w", err)
	}
	items := make([]Tool, 0, len(records))
	for _, record := range records {
		items = append(items, Tool(record))
	}
	return items, nil
}

// ToolConfig 返回智能体的工具设置。
func (s *Service) ToolConfig(ctx context.Context, userID, agentID string) (map[string]any, error) {
	value, err := s.tools.GetToolConfig(ctx, userID, agentID)
	return value, wrap("get tool config", err)
}

// UpdateToolConfig 修改智能体的工具设置，只有创建者可以修改。
func (s *Service) UpdateToolConfig(ctx context.Context, userID, agentID string, config map[string]any) (map[string]any, error) {
	value, err := s.tools.UpdateToolConfig(ctx, userID, agentID, config)
	return value, wrap("update tool config", err)
}

// LoadVisible 读取用户能使用的智能体。
func (s *Service) LoadVisible(c *domain.Ctx) error {
	records, err := s.catalog.ListAgents(c, c.User.ID)
	if err != nil {
		return fmt.Errorf("list agents: %w", err)
	}
	visible := make([]domain.VisibleAgent, 0, len(records))
	for _, record := range records {
		visible = append(visible, domain.VisibleAgent{ID: record.ID, Type: record.Type})
	}
	c.Agent.Visible = visible
	return nil
}

// LoadNamed 只在流程用到了具体的智能体时，才读取用户能使用的智能体。
func (s *Service) LoadNamed(c *domain.Ctx) error {
	if len(c.Chat.AgentIDs) == 0 {
		return nil
	}
	return s.LoadVisible(c)
}

// SkillService 管理技能。
type SkillService struct{ skills interfaces.SkillCatalog }

// NewSkillService 创建技能服务。
func NewSkillService(skills interfaces.SkillCatalog) *SkillService {
	return &SkillService{skills: skills}
}

// List 返回全部技能。
func (s *SkillService) List(ctx context.Context) ([]Skill, error) {
	records, err := s.skills.ListSkills(ctx)
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	items := make([]Skill, 0, len(records))
	for _, record := range records {
		items = append(items, Skill(record))
	}
	return items, nil
}

// Get 返回一个技能。
func (s *SkillService) Get(ctx context.Context, id string) (Skill, error) {
	record, err := s.skills.GetSkill(ctx, id)
	return Skill(record), wrap("get skill", err)
}

// Create 新建技能。
func (s *SkillService) Create(ctx context.Context, userID string, skill Skill) (Skill, error) {
	record, err := s.skills.CreateSkill(ctx, userID, interfaces.SkillRecord(skill))
	return Skill(record), wrap("create skill", err)
}

// Update 修改自己创建的技能。
func (s *SkillService) Update(ctx context.Context, userID string, skill Skill) (Skill, error) {
	record, err := s.skills.UpdateSkill(ctx, userID, interfaces.SkillRecord(skill))
	return Skill(record), wrap("update skill", err)
}

// Copy 复制技能，复制后的技能属于当前用户。
func (s *SkillService) Copy(ctx context.Context, userID, id string) (Skill, error) {
	record, err := s.skills.CopySkill(ctx, userID, id)
	return Skill(record), wrap("copy skill", err)
}

// Delete 删除自己创建的技能。
func (s *SkillService) Delete(ctx context.Context, userID, id string) error {
	return wrap("delete skill", s.skills.DeleteSkill(ctx, userID, id))
}

func notFound(err error) bool { return fault.Is(err, fault.KindNotFound) }
