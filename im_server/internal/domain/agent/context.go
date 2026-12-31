package agent

import (
	"context"

	"agenthub/internal/infra/interfaces"
)

// ContextSource 是一个可以调整的上下文来源。
type ContextSource struct {
	ProviderID string `json:"provider_id"`
	Enabled    bool   `json:"enabled"`
	Required   bool   `json:"required"`
	Stable     bool   `json:"stable"`
}

// ContextLayout 是用户对一个智能体设置的来源顺序和开关，从下一次任务开始生效。
type ContextLayout struct {
	Items      []ContextSource `json:"items"`
	Customized bool            `json:"customized"`
}

// ContextChoice 是用户提交的一项设置，位置就是顺序。
type ContextChoice struct {
	ProviderID string
	Enabled    bool
}

// ContextService 管理上下文来源的顺序和开关。只影响用户自己的任务，所以内置智能体也可以设置。
type ContextService struct{ layouts interfaces.ContextLayouts }

// NewContextService 创建上下文设置服务。
func NewContextService(layouts interfaces.ContextLayouts) *ContextService {
	return &ContextService{layouts: layouts}
}

func contextLayout(value interfaces.ContextLayout) ContextLayout {
	layout := ContextLayout{Items: make([]ContextSource, 0, len(value.Items)), Customized: value.Customized}
	for _, item := range value.Items {
		layout.Items = append(layout.Items, ContextSource(item))
	}
	return layout
}

// Layout 返回当前的顺序和开关。
func (s *ContextService) Layout(ctx context.Context, userID, agentID string) (ContextLayout, error) {
	value, err := s.layouts.GetContextLayout(ctx, userID, agentID)
	return contextLayout(value), wrap("get context layout", err)
}

// SaveLayout 保存顺序和开关。
func (s *ContextService) SaveLayout(ctx context.Context, userID, agentID string, choices []ContextChoice) (ContextLayout, error) {
	items := make([]interfaces.ContextSource, 0, len(choices))
	for _, choice := range choices {
		items = append(items, interfaces.ContextSource{ProviderID: choice.ProviderID, Enabled: choice.Enabled})
	}
	value, err := s.layouts.UpdateContextLayout(ctx, userID, agentID, items)
	return contextLayout(value), wrap("update context layout", err)
}

// ResetLayout 恢复默认设置。
func (s *ContextService) ResetLayout(ctx context.Context, userID, agentID string) (ContextLayout, error) {
	value, err := s.layouts.ResetContextLayout(ctx, userID, agentID)
	return contextLayout(value), wrap("reset context layout", err)
}
