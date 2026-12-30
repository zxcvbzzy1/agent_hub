package flow

import (
	"context"

	"agenthub/internal/domain/agent"
)

// 长期记忆保存在 agent_flow，这里补上会话名称。

// named 给结果里的会话加上名称。
func (f *Flows) named(ctx context.Context, userID string, result map[string]any, err error) (map[string]any, error) {
	if err != nil {
		return nil, err
	}
	titles, err := f.Conversations.Titles(ctx, userID)
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	agent.FillTitles(result, titles)
	return result, nil
}

// ListMemories 返回一页记忆。
func (f *Flows) ListMemories(ctx context.Context, userID string, filter agent.MemoryFilter) (map[string]any, error) {
	result, err := f.Memories.ListMemories(ctx, userID, filter)
	return f.named(ctx, userID, result, err)
}

// GetMemory 返回记忆的详情、来源和相关记忆。
func (f *Flows) GetMemory(ctx context.Context, userID, blockID string) (map[string]any, error) {
	result, err := f.Memories.GetMemory(ctx, userID, blockID)
	return f.named(ctx, userID, result, err)
}

// GetMemorySource 返回记忆来源的内容。
func (f *Flows) GetMemorySource(ctx context.Context, userID, sourceID string) (map[string]any, error) {
	result, err := f.Memories.GetMemorySource(ctx, userID, sourceID)
	return f.named(ctx, userID, result, err)
}

// TestRecall 用一个问题试查记忆。
func (f *Flows) TestRecall(ctx context.Context, userID, query string, settings map[string]any) (map[string]any, error) {
	result, err := f.Memories.TestRecall(ctx, userID, query, settings)
	return f.named(ctx, userID, result, err)
}

// ListMemoryConversations 返回产生过记忆的会话，用作筛选条件。
func (f *Flows) ListMemoryConversations(ctx context.Context, userID string) ([]map[string]string, error) {
	ids, err := f.Memories.ListMemoryConversations(ctx, userID)
	if err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	titles, err := f.Conversations.Titles(ctx, userID)
	if err != nil {
		return nil, err //nolint:wrapcheck // 同上
	}
	options := make([]map[string]string, 0, len(ids))
	for _, id := range ids {
		options = append(options, map[string]string{"value": id, "label": agent.TitleOf(titles, id)})
	}
	return options, nil
}
