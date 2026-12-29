// Package agent 实现智能体的删除。查询和修改直接由 agent_flow 处理。
package agent

import (
	"context"
	"fmt"
)

// Catalog 删除 agent_flow 里的智能体。只有创建者可以删除。
type Catalog interface {
	DeleteAgent(ctx context.Context, userID, agentID string) error
}

// Cleaner 把智能体从会话设置里去掉。
type Cleaner interface {
	ForgetAgent(ctx context.Context, ownerID, agentID string) error
}

// Service 实现智能体用例。
type Service struct {
	catalog Catalog
	cleaner Cleaner
}

// New 创建用例。
func New(catalog Catalog, cleaner Cleaner) *Service {
	return &Service{catalog: catalog, cleaner: cleaner}
}

// Delete 删除智能体，并让使用它的会话恢复成默认设置。
func (s *Service) Delete(ctx context.Context, userID, agentID string) error {
	if err := s.catalog.DeleteAgent(ctx, userID, agentID); err != nil {
		return fmt.Errorf("delete agent: %w", err)
	}
	return s.cleaner.ForgetAgent(ctx, userID, agentID)
}
