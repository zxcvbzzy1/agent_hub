package agentflow

import (
	"context"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/infra/interfaces"
)

// GetContextLayout 返回上下文来源的顺序和开关。
func (c *Client) GetContextLayout(ctx context.Context, userID, agentID string) (interfaces.ContextLayout, error) {
	response, err := c.catalog.GetContextLayout(ctx, &pb.GetContextLayoutRequest{UserId: userID, AgentId: agentID})
	return contextLayout(response.GetLayout()), err
}

// UpdateContextLayout 保存上下文来源的顺序和开关。
func (c *Client) UpdateContextLayout(ctx context.Context, userID, agentID string, items []interfaces.ContextSource) (interfaces.ContextLayout, error) {
	request := &pb.UpdateContextLayoutRequest{UserId: userID, AgentId: agentID}
	for _, item := range items {
		request.Items = append(request.Items, &pb.ContextSource{ProviderId: item.ProviderID, Enabled: item.Enabled})
	}
	response, err := c.catalog.UpdateContextLayout(ctx, request)
	return contextLayout(response.GetLayout()), err
}

// ResetContextLayout 恢复默认的顺序和开关。
func (c *Client) ResetContextLayout(ctx context.Context, userID, agentID string) (interfaces.ContextLayout, error) {
	response, err := c.catalog.ResetContextLayout(ctx, &pb.ResetContextLayoutRequest{UserId: userID, AgentId: agentID})
	return contextLayout(response.GetLayout()), err
}

func contextLayout(value *pb.ContextLayout) interfaces.ContextLayout {
	layout := interfaces.ContextLayout{Customized: value.GetCustomized()}
	for _, item := range value.GetItems() {
		layout.Items = append(layout.Items, interfaces.ContextSource{ProviderID: item.GetProviderId(), Enabled: item.GetEnabled(),
			Required: item.GetRequired(), Stable: item.GetStable()})
	}
	return layout
}
