package plugins

import (
	"agenthub/internal/domain"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/kernel"
)

// favoritePlugin 把启用的收藏作为固定上下文发给智能体。关闭后仍然可以管理收藏，只是不再发送。
type favoritePlugin struct{ favorites *chat.FavoriteService }

func (favoritePlugin) Name() string { return "favorite" }

func (p favoritePlugin) Register(r *kernel.Registry) {
	kernel.Add[task.ContextSource](r, task.ContextSources, p)
}

// Load 实现 task.ContextSource。
func (p favoritePlugin) Load(c *domain.Ctx) error {
	pinned, err := p.favorites.Pinned(c, c.Request.ConversationID)
	if err != nil {
		return err //nolint:wrapcheck // 调用方已经写明来源
	}
	c.Pinned = append(c.Pinned, pinned...)
	return nil
}
