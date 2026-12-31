package agentflow

import (
	"context"
	"math"

	pb "agenthub/gen/agentflow/v1"

	"agenthub/internal/infra/interfaces"
)

// ListMemories 返回一页记忆。
func (c *Client) ListMemories(ctx context.Context, userID string, filter interfaces.MemoryFilter) (map[string]any, error) {
	return result(c.memories.ListMemories(ctx, &pb.ListMemoriesRequest{UserId: userID, Query: filter.Query,
		Status: filter.Status, ConversationId: filter.ConversationID, Page: small(filter.Page), PageSize: small(filter.PageSize)}))
}

// GetMemory 返回一条记忆的详情。
func (c *Client) GetMemory(ctx context.Context, userID, blockID string) (map[string]any, error) {
	return result(c.memories.GetMemory(ctx, &pb.GetMemoryRequest{UserId: userID, BlockId: blockID}))
}

// DeleteMemory 删除一条记忆。
func (c *Client) DeleteMemory(ctx context.Context, userID, blockID string) (map[string]any, error) {
	return result(c.memories.DeleteMemory(ctx, &pb.DeleteMemoryRequest{UserId: userID, BlockId: blockID}))
}

// GetMemorySource 返回记忆来源的内容。
func (c *Client) GetMemorySource(ctx context.Context, userID, sourceID string) (map[string]any, error) {
	return result(c.memories.GetMemorySource(ctx, &pb.GetMemorySourceRequest{UserId: userID, SourceId: sourceID}))
}

// GetMemoryDocument 返回整理后的记忆文档。
func (c *Client) GetMemoryDocument(ctx context.Context, userID string) (map[string]any, error) {
	return result(c.memories.GetMemoryDocument(ctx, &pb.GetMemoryDocumentRequest{UserId: userID}))
}

// ListMemoryConversations 返回产生过记忆的会话编号。
func (c *Client) ListMemoryConversations(ctx context.Context, userID string) ([]string, error) {
	response, err := c.memories.ListMemoryConversations(ctx, &pb.ListMemoryConversationsRequest{UserId: userID})
	if err != nil {
		return nil, err
	}
	return response.GetConversationIds(), nil
}

// GetRetrievalSettings 返回召回设置。
func (c *Client) GetRetrievalSettings(ctx context.Context, userID string) (map[string]any, error) {
	return result(c.memories.GetRetrievalSettings(ctx, &pb.GetRetrievalSettingsRequest{UserId: userID}))
}

// UpdateRetrievalSettings 修改召回设置。
func (c *Client) UpdateRetrievalSettings(ctx context.Context, userID string, settings map[string]any) (map[string]any, error) {
	value, err := toStruct(settings)
	if err != nil {
		return nil, err
	}
	return result(c.memories.UpdateRetrievalSettings(ctx, &pb.UpdateRetrievalSettingsRequest{UserId: userID, Settings: value}))
}

// TestRecall 用一个问题试查记忆。settings 为 nil 时使用已保存的设置。
func (c *Client) TestRecall(ctx context.Context, userID, query string, settings map[string]any) (map[string]any, error) {
	value, err := toStruct(settings)
	if err != nil {
		return nil, err
	}
	return result(c.memories.TestRecall(ctx, &pb.TestRecallRequest{UserId: userID, Query: query, Settings: value}))
}

// GetProcessingSettings 返回整理设置。
func (c *Client) GetProcessingSettings(ctx context.Context, userID string) (map[string]any, error) {
	return result(c.memories.GetProcessingSettings(ctx, &pb.GetProcessingSettingsRequest{UserId: userID}))
}

// UpdateProcessingSettings 修改整理设置。
func (c *Client) UpdateProcessingSettings(ctx context.Context, userID string, settings map[string]any) (map[string]any, error) {
	value, err := toStruct(settings)
	if err != nil {
		return nil, err
	}
	return result(c.memories.UpdateProcessingSettings(ctx, &pb.UpdateProcessingSettingsRequest{UserId: userID, Settings: value}))
}

// ListMemoryBatches 返回一页整理批次。
func (c *Client) ListMemoryBatches(ctx context.Context, userID string, page, pageSize int) (map[string]any, error) {
	return result(c.memories.ListMemoryBatches(ctx, &pb.ListMemoryBatchesRequest{UserId: userID, Page: small(page), PageSize: small(pageSize)}))
}

// GetMemoryBatch 返回整理批次的详情。
func (c *Client) GetMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error) {
	return result(c.memories.GetMemoryBatch(ctx, &pb.GetMemoryBatchRequest{UserId: userID, BatchId: batchID}))
}

// RetryMemoryBatch 重试失败的整理批次。
func (c *Client) RetryMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error) {
	return result(c.memories.RetryMemoryBatch(ctx, &pb.RetryMemoryBatchRequest{UserId: userID, BatchId: batchID}))
}

// DeleteMemoryBatch 删除整理批次。
func (c *Client) DeleteMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error) {
	return result(c.memories.DeleteMemoryBatch(ctx, &pb.DeleteMemoryBatchRequest{UserId: userID, BatchId: batchID}))
}

func small(value int) int32 { return int32(min(max(value, 0), math.MaxInt32)) } //nolint:gosec // 已经限制范围
