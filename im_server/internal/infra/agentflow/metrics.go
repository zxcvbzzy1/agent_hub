package agentflow

import (
	"context"

	pb "agenthub/gen/agentflow/v1"
)

// GetModelPerformance 按模型和时间汇总一个用户的模型调用。
func (c *Client) GetModelPerformance(ctx context.Context, userID, period string, utcOffsetMinutes int) (map[string]any, error) {
	response, err := c.metrics.GetModelPerformance(ctx, &pb.GetModelPerformanceRequest{
		UserId: userID, Range: period, UtcOffsetMinutes: int32(utcOffsetMinutes)}) //nolint:gosec // 接口层已经限制范围
	if err != nil {
		return nil, err
	}
	return object(response.GetItem()), nil
}
