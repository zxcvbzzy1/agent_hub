// Package favorite 定义收藏。启用的收藏会作为固定上下文发给智能体。
package favorite

import (
	"strings"

	"agenthub/internal/domain/clock"
	"agenthub/internal/domain/fault"
)

// Favorite 是会话里的一条收藏。
type Favorite struct {
	ID              string        `json:"favorite_id"`
	ConversationID  string        `json:"conversation_id"`
	OwnerID         string        `json:"created_by"`
	Title           string        `json:"title"`
	Content         string        `json:"content"`
	SourceMessageID string        `json:"source_message_id"`
	Enabled         bool          `json:"enabled"`
	CreatedAt       clock.Seconds `json:"created_at"`
	UpdatedAt       clock.Seconds `json:"updated_at"`
}

// Changes 是对收藏的修改，nil 表示不变。
type Changes struct {
	Title   *string
	Content *string
	Enabled *bool
}

// Apply 合并修改。
func (f Favorite) Apply(changes Changes) (Favorite, error) {
	if changes.Title != nil {
		f.Title = strings.TrimSpace(*changes.Title)
	}
	if changes.Content != nil {
		f.Content = strings.TrimSpace(*changes.Content)
	}
	if changes.Enabled != nil {
		f.Enabled = *changes.Enabled
	}
	if f.Content == "" {
		return f, fault.Invalid("收藏内容不能为空")
	}
	return f, nil
}

// Context 返回发给智能体的内容。
func (f Favorite) Context() string {
	if f.Title == "" {
		return f.Content
	}
	return "「" + f.Title + "」" + f.Content
}
