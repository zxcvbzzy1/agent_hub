// Package favorite 实现会话收藏的管理。
package favorite

import (
	"context"
	"fmt"
	"time"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/favorite"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
)

// Repository 保存收藏。查不到时返回 NotFound。
type Repository interface {
	List(ctx context.Context, conversationID string) ([]favorite.Favorite, error)
	FindOwned(ctx context.Context, id, ownerID string) (favorite.Favorite, error)
	Insert(ctx context.Context, f favorite.Favorite) error
	Update(ctx context.Context, f favorite.Favorite) error
	Delete(ctx context.Context, id string) error
}

// Conversations 读取自己的会话。
type Conversations interface {
	FindOwned(ctx context.Context, id, ownerID string) (conversation.Conversation, error)
}

// Messages 读取被收藏的消息。
type Messages interface {
	Get(ctx context.Context, id string) (message.Message, error)
}

// Publisher 发布业务事件。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
}

// Deps 是用例的依赖。
type Deps struct {
	Favorites     Repository
	Conversations Conversations
	Messages      Messages
	Events        Publisher
	NewID         func() string
	Now           func() time.Time
}

// Service 实现收藏用例。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

// List 返回会话里的收藏。
func (s *Service) List(ctx context.Context, userID, conversationID string) ([]favorite.Favorite, error) {
	if _, err := s.deps.Conversations.FindOwned(ctx, conversationID, userID); err != nil {
		return nil, fmt.Errorf("find conversation: %w", err)
	}
	items, err := s.deps.Favorites.List(ctx, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}
	return items, nil
}

// Create 收藏一段内容。
func (s *Service) Create(ctx context.Context, userID, conversationID, title, content string) (favorite.Favorite, error) {
	if _, err := s.deps.Conversations.FindOwned(ctx, conversationID, userID); err != nil {
		return favorite.Favorite{}, fmt.Errorf("find conversation: %w", err)
	}
	return s.insert(ctx, favorite.Favorite{ConversationID: conversationID, OwnerID: userID}, title, content)
}

// CreateFromMessage 收藏一条消息的文字内容。
func (s *Service) CreateFromMessage(ctx context.Context, userID, messageID, title string) (favorite.Favorite, error) {
	item, err := s.deps.Messages.Get(ctx, messageID)
	if err != nil {
		return favorite.Favorite{}, fmt.Errorf("get message: %w", err)
	}
	if _, err := s.deps.Conversations.FindOwned(ctx, item.ConversationID, userID); err != nil {
		return favorite.Favorite{}, fmt.Errorf("find conversation: %w", err)
	}
	content := item.Text()
	if content == "" {
		content = "(空消息)"
	}
	return s.insert(ctx, favorite.Favorite{ConversationID: item.ConversationID, OwnerID: userID, SourceMessageID: messageID},
		title, content)
}

func (s *Service) insert(ctx context.Context, item favorite.Favorite, title, content string) (favorite.Favorite, error) {
	now := clock.From(s.deps.Now())
	item.ID, item.Enabled, item.CreatedAt, item.UpdatedAt = s.deps.NewID(), true, now, now
	item, err := item.Apply(favorite.Changes{Title: &title, Content: &content})
	if err != nil {
		return favorite.Favorite{}, err
	}
	if err := s.deps.Favorites.Insert(ctx, item); err != nil {
		return favorite.Favorite{}, fmt.Errorf("insert favorite: %w", err)
	}
	return item, s.publish(ctx, event.FavoriteCreated, item)
}

// Update 修改收藏，或者启用、停用它。
func (s *Service) Update(ctx context.Context, userID, id string, changes favorite.Changes) (favorite.Favorite, error) {
	item, err := s.deps.Favorites.FindOwned(ctx, id, userID)
	if err != nil {
		return favorite.Favorite{}, fmt.Errorf("find favorite: %w", err)
	}
	if item, err = item.Apply(changes); err != nil {
		return favorite.Favorite{}, err
	}
	item.UpdatedAt = clock.From(s.deps.Now())
	if err := s.deps.Favorites.Update(ctx, item); err != nil {
		return favorite.Favorite{}, fmt.Errorf("update favorite: %w", err)
	}
	return item, s.publish(ctx, event.FavoriteUpdated, item)
}

// Delete 删除收藏。
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	item, err := s.deps.Favorites.FindOwned(ctx, id, userID)
	if err != nil {
		return fmt.Errorf("find favorite: %w", err)
	}
	if err := s.deps.Favorites.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete favorite: %w", err)
	}
	return s.publish(ctx, event.FavoriteDeleted, item)
}

func (s *Service) publish(ctx context.Context, name string, item favorite.Favorite) error {
	return s.deps.Events.Publish(ctx, event.Event{Name: name, ConversationID: item.ConversationID,
		Payload: map[string]any{"favorite_id": item.ID, "favorite": item}})
}
