// Package memory 查看和管理长期记忆。记忆保存在 agent_flow，这里补上会话名称。
package memory

import (
	"context"
	"fmt"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/memory"
)

// Browser 查询和删除记忆。
type Browser interface {
	ListMemories(ctx context.Context, userID string, filter memory.Filter) (map[string]any, error)
	GetMemory(ctx context.Context, userID, blockID string) (map[string]any, error)
	DeleteMemory(ctx context.Context, userID, blockID string) (map[string]any, error)
	GetMemorySource(ctx context.Context, userID, sourceID string) (map[string]any, error)
	GetMemoryDocument(ctx context.Context, userID string) (map[string]any, error)
	ListMemoryConversations(ctx context.Context, userID string) ([]string, error)
}

// Recaller 按问题试查记忆。
type Recaller interface {
	TestRecall(ctx context.Context, userID, query string, settings map[string]any) (map[string]any, error)
}

// Batches 查询和处理整理批次。
type Batches interface {
	ListMemoryBatches(ctx context.Context, userID string, page, pageSize int) (map[string]any, error)
	GetMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error)
	RetryMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error)
	DeleteMemoryBatch(ctx context.Context, userID, batchID string) (map[string]any, error)
}

// Conversations 列出自己的会话。
type Conversations interface {
	ListOwned(ctx context.Context, ownerID string) ([]conversation.Conversation, error)
}

// Service 实现记忆用例。没有会话名称的内容直接返回 agent_flow 的结果。
type Service struct {
	Batches
	browser       Browser
	recaller      Recaller
	conversations Conversations
}

// New 创建用例。
func New(browser Browser, recaller Recaller, batches Batches, conversations Conversations) *Service {
	return &Service{Batches: batches, browser: browser, recaller: recaller, conversations: conversations}
}

// List 返回一页记忆。
func (s *Service) List(ctx context.Context, userID string, filter memory.Filter) (map[string]any, error) {
	result, err := s.browser.ListMemories(ctx, userID, filter)
	return s.named(ctx, userID, result, err)
}

// Get 返回记忆的详情、来源和相关记忆。
func (s *Service) Get(ctx context.Context, userID, blockID string) (map[string]any, error) {
	result, err := s.browser.GetMemory(ctx, userID, blockID)
	return s.named(ctx, userID, result, err)
}

// Delete 删除记忆。
func (s *Service) Delete(ctx context.Context, userID, blockID string) (map[string]any, error) {
	return s.browser.DeleteMemory(ctx, userID, blockID)
}

// Source 返回记忆来源的内容。
func (s *Service) Source(ctx context.Context, userID, sourceID string) (map[string]any, error) {
	result, err := s.browser.GetMemorySource(ctx, userID, sourceID)
	return s.named(ctx, userID, result, err)
}

// Document 返回整理后的记忆文档。
func (s *Service) Document(ctx context.Context, userID string) (map[string]any, error) {
	return s.browser.GetMemoryDocument(ctx, userID)
}

// Recall 用一个问题试查记忆。
func (s *Service) Recall(ctx context.Context, userID, query string, settings map[string]any) (map[string]any, error) {
	result, err := s.recaller.TestRecall(ctx, userID, query, settings)
	return s.named(ctx, userID, result, err)
}

// Option 是筛选条件里的一个会话。
type Option = map[string]string

// ListConversations 返回产生过记忆的会话。
func (s *Service) ListConversations(ctx context.Context, userID string) ([]Option, error) {
	ids, err := s.browser.ListMemoryConversations(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list memory conversations: %w", err)
	}
	names, err := s.names(ctx, userID)
	if err != nil {
		return nil, err
	}
	options := make([]Option, 0, len(ids))
	for _, id := range ids {
		options = append(options, Option{"value": id, "label": label(names, id)})
	}
	return options, nil
}

func (s *Service) names(ctx context.Context, userID string) (map[string]string, error) {
	items, err := s.conversations.ListOwned(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	names := make(map[string]string, len(items))
	for _, item := range items {
		names[item.ID] = item.Title
	}
	return names, nil
}

func (s *Service) named(ctx context.Context, userID string, result map[string]any, err error) (map[string]any, error) {
	if err != nil {
		return nil, err
	}
	names, err := s.names(ctx, userID)
	if err != nil {
		return nil, err
	}
	fill(result, names)
	return result, nil
}

// fill 给所有带 conversation_id 的内容加上 conversation_name。
func fill(value any, names map[string]string) {
	switch typed := value.(type) {
	case map[string]any:
		if id, ok := typed["conversation_id"].(string); ok {
			typed["conversation_name"] = label(names, id)
		}
		for _, child := range typed {
			fill(child, names)
		}
	case []any:
		for _, child := range typed {
			fill(child, names)
		}
	}
}

func label(names map[string]string, id string) string {
	if name := names[id]; name != "" {
		return name
	}
	return "已删除的会话"
}
