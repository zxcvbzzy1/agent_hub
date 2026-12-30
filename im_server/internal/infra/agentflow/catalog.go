package agentflow

import (
	"context"

	pb "agenthub/gen/agentflow/v1"

	"agenthub/internal/infra/interfaces"
)

func toAgent(item *pb.Agent) interfaces.AgentRecord {
	return interfaces.AgentRecord{
		ID: item.GetAgentId(), Name: item.GetName(), Type: item.GetAgentType(), ContextID: item.GetContextId(),
		RolePrompt: item.GetRolePrompt(), Metadata: object(item.GetMetadata()), OwnerID: item.GetOwnerUserId(),
		Builtin: item.GetBuiltin(), ToolNames: list(item.GetToolNames()), ToolFields: list(item.GetToolFields()),
		CreatedAt: seconds(item.GetCreatedAt()), UpdatedAt: seconds(item.GetUpdatedAt()),
	}
}

func toSelection(tools *interfaces.ToolSelection) *pb.ToolSelection {
	if tools == nil {
		return nil
	}
	return &pb.ToolSelection{Names: tools.Names, Fields: tools.Fields}
}

// ListAgents 返回内置的和用户自己创建的智能体。
func (c *Client) ListAgents(ctx context.Context, userID string) ([]interfaces.AgentRecord, error) {
	response, err := c.catalog.ListAgents(ctx, &pb.ListAgentsRequest{UserId: userID})
	if err != nil {
		return nil, err
	}
	items := make([]interfaces.AgentRecord, 0, len(response.GetAgents()))
	for _, item := range response.GetAgents() {
		items = append(items, toAgent(item))
	}
	return items, nil
}

// GetAgent 返回一个智能体。
func (c *Client) GetAgent(ctx context.Context, userID, agentID string) (interfaces.AgentRecord, error) {
	response, err := c.catalog.GetAgent(ctx, &pb.GetAgentRequest{UserId: userID, AgentId: agentID})
	if err != nil {
		return interfaces.AgentRecord{}, err
	}
	return toAgent(response.GetAgent()), nil
}

// CreateAgent 新建智能体。
func (c *Client) CreateAgent(ctx context.Context, userID string, draft interfaces.AgentDraft) (interfaces.AgentRecord, error) {
	metadata, err := toStruct(draft.Metadata)
	if err != nil {
		return interfaces.AgentRecord{}, err
	}
	response, err := c.catalog.CreateAgent(ctx, &pb.CreateAgentRequest{UserId: userID, Name: draft.Name,
		AgentType: draft.Type, RolePrompt: draft.RolePrompt, Metadata: metadata, Tools: toSelection(draft.Tools)})
	if err != nil {
		return interfaces.AgentRecord{}, err
	}
	return toAgent(response.GetAgent()), nil
}

// UpdateAgent 修改自己的智能体。
func (c *Client) UpdateAgent(ctx context.Context, userID, agentID string, changes interfaces.AgentChanges) (interfaces.AgentRecord, error) {
	metadata, err := toStruct(changes.Metadata)
	if err != nil {
		return interfaces.AgentRecord{}, err
	}
	response, err := c.catalog.UpdateAgent(ctx, &pb.UpdateAgentRequest{UserId: userID, AgentId: agentID,
		Name: changes.Name, RolePrompt: changes.RolePrompt, Metadata: metadata, Tools: toSelection(changes.Tools)})
	if err != nil {
		return interfaces.AgentRecord{}, err
	}
	return toAgent(response.GetAgent()), nil
}

// DeleteAgent 删除自己的智能体。
func (c *Client) DeleteAgent(ctx context.Context, userID, agentID string) error {
	_, err := c.catalog.DeleteAgent(ctx, &pb.DeleteAgentRequest{UserId: userID, AgentId: agentID})
	return err
}

// ListContexts 返回智能体的上下文设置。
func (c *Client) ListContexts(ctx context.Context, userID string) ([]map[string]any, error) {
	response, err := c.catalog.ListContexts(ctx, &pb.ListContextsRequest{UserId: userID})
	if err != nil {
		return nil, err
	}
	return objects(response.GetItems()), nil
}

// ListTools 返回工具目录。
func (c *Client) ListTools(ctx context.Context) ([]interfaces.ToolRecord, error) {
	response, err := c.catalog.ListTools(ctx, &pb.ListToolsRequest{})
	if err != nil {
		return nil, err
	}
	items := make([]interfaces.ToolRecord, 0, len(response.GetTools()))
	for _, item := range response.GetTools() {
		items = append(items, interfaces.ToolRecord{Name: item.GetName(), Description: item.GetDescription(), Field: item.GetField(),
			InputSchema: object(item.GetInputSchema())})
	}
	return items, nil
}

// GetToolConfig 返回智能体的工具设置。
func (c *Client) GetToolConfig(ctx context.Context, userID, agentID string) (map[string]any, error) {
	response, err := c.catalog.GetToolConfig(ctx, &pb.GetToolConfigRequest{UserId: userID, AgentId: agentID})
	if err != nil {
		return nil, err
	}
	return object(response.GetConfig()), nil
}

// UpdateToolConfig 修改智能体的工具设置，只有创建者可以修改。
func (c *Client) UpdateToolConfig(ctx context.Context, userID, agentID string, config map[string]any) (map[string]any, error) {
	value, err := toStruct(config)
	if err != nil {
		return nil, err
	}
	response, err := c.catalog.UpdateToolConfig(ctx, &pb.UpdateToolConfigRequest{UserId: userID, AgentId: agentID, Config: value})
	if err != nil {
		return nil, err
	}
	return object(response.GetConfig()), nil
}

// BuildAgent 让创建助手继续对话，并更新草稿。
func (c *Client) BuildAgent(ctx context.Context, turns []interfaces.BuilderTurn, draft map[string]any) (interfaces.BuilderReply, error) {
	value, err := toStruct(draft)
	if err != nil {
		return interfaces.BuilderReply{}, err
	}
	request := &pb.BuildAgentRequest{Draft: value}
	for _, turn := range turns {
		request.Messages = append(request.Messages, &pb.BuilderMessage{Role: turn.Role, Content: turn.Content})
	}
	response, err := c.catalog.BuildAgent(ctx, request)
	if err != nil {
		return interfaces.BuilderReply{}, err
	}
	return interfaces.BuilderReply{Reply: response.GetReply(), Draft: object(response.GetDraft()), Ready: response.GetReady()}, nil
}
