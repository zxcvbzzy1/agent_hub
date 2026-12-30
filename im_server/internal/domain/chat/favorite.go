package chat

import (
	"strings"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

const emptyMessage = "(空消息)"

// Favorite 是会话里的一条收藏。启用的收藏会作为固定上下文发给智能体。
type Favorite struct{ data interfaces.FavoriteRecord }

// FavoriteChanges 是对收藏的修改，nil 表示不变。
type FavoriteChanges struct {
	Title   *string
	Content *string
	Enabled *bool
}

func newFavorite(id, conversationID, ownerID, title, content string, now clock.Seconds) (*Favorite, error) {
	f := &Favorite{data: interfaces.FavoriteRecord{ID: id, ConversationID: conversationID, OwnerID: ownerID, Enabled: true,
		CreatedAt: now}}
	return f, f.change(FavoriteChanges{Title: &title, Content: &content}, now)
}

// change 合并修改，内容不能为空。
func (f *Favorite) change(changes FavoriteChanges, now clock.Seconds) error {
	if changes.Title != nil {
		f.data.Title = strings.TrimSpace(*changes.Title)
	}
	if changes.Content != nil {
		f.data.Content = strings.TrimSpace(*changes.Content)
	}
	set(&f.data.Enabled, changes.Enabled)
	if f.data.Content == "" {
		return fault.Invalid("收藏内容不能为空")
	}
	f.data.UpdatedAt = now
	return nil
}

// copyTo 复制到另一个会话，不再关联原来的消息。
func (f *Favorite) copyTo(id, conversationID string) *Favorite {
	copied := *f
	copied.data.ID, copied.data.ConversationID, copied.data.SourceMessageID = id, conversationID, ""
	return &copied
}

// Enabled 表示是否发给智能体。
func (f *Favorite) Enabled() bool { return f.data.Enabled }

// Context 返回发给智能体的内容。
func (f *Favorite) Context() string {
	if f.data.Title == "" {
		return f.data.Content
	}
	return "「" + f.data.Title + "」" + f.data.Content
}
