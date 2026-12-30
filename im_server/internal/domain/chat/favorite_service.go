package chat

import (
	"context"
	"fmt"

	"agenthub/internal/domain"
	"agenthub/internal/shared/event"
)

// FavoriteService 管理收藏。
type FavoriteService struct{ deps Deps }

// NewFavoriteService 创建收藏服务。
func NewFavoriteService(deps Deps) *FavoriteService { return &FavoriteService{deps: deps} }

// List 返回自己会话里的收藏。
func (s *FavoriteService) List(ctx context.Context, userID, conversationID string) ([]*Favorite, error) {
	if _, err := s.deps.owned(ctx, userID, conversationID); err != nil {
		return nil, err
	}
	records, err := s.deps.Favorites.List(ctx, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}
	items := make([]*Favorite, 0, len(records))
	for _, record := range records {
		items = append(items, &Favorite{data: record})
	}
	return items, nil
}

// Create 收藏一段内容。
func (s *FavoriteService) Create(c *domain.Ctx, title, content string) (*Favorite, error) {
	conversation, err := s.deps.owned(c, c.User.ID, c.Request.ConversationID)
	if err != nil {
		return nil, err
	}
	return s.insert(c, conversation, "", title, content)
}

// CreateFromMessage 收藏一条消息的文字内容。
func (s *FavoriteService) CreateFromMessage(c *domain.Ctx, title string) (*Favorite, error) {
	record, err := s.deps.Messages.Get(c, c.Request.MessageID)
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}
	conversation, err := s.deps.owned(c, c.User.ID, record.ConversationID)
	if err != nil {
		return nil, err
	}
	content := (&Message{data: record, types: s.deps.types()}).Text()
	if content == "" {
		content = emptyMessage
	}
	return s.insert(c, conversation, record.ID, title, content)
}

func (s *FavoriteService) insert(c *domain.Ctx, conversation *Conversation, messageID, title, content string) (*Favorite, error) {
	favorite, err := newFavorite(s.deps.IDs.NewID(), conversation.ID(), c.User.ID, title, content, s.deps.now())
	if err != nil {
		return nil, err
	}
	favorite.data.SourceMessageID = messageID
	if err := s.deps.Favorites.Insert(c, favorite.data); err != nil {
		return nil, fmt.Errorf("insert favorite: %w", err)
	}
	announce(c, event.FavoriteCreated, favorite)
	return favorite, nil
}

// Update 修改收藏，或者启用、停用它。
func (s *FavoriteService) Update(c *domain.Ctx, id string, changes FavoriteChanges) (*Favorite, error) {
	favorite, err := s.owned(c, c.User.ID, id)
	if err != nil {
		return nil, err
	}
	if err := favorite.change(changes, s.deps.now()); err != nil {
		return nil, err
	}
	if err := s.deps.Favorites.Update(c, favorite.data); err != nil {
		return nil, fmt.Errorf("update favorite: %w", err)
	}
	announce(c, event.FavoriteUpdated, favorite)
	return favorite, nil
}

// Delete 删除收藏。
func (s *FavoriteService) Delete(c *domain.Ctx, id string) error {
	favorite, err := s.owned(c, c.User.ID, id)
	if err != nil {
		return err
	}
	if err := s.deps.Favorites.Delete(c, id); err != nil {
		return fmt.Errorf("delete favorite: %w", err)
	}
	announce(c, event.FavoriteDeleted, favorite)
	return nil
}

func (s *FavoriteService) owned(ctx context.Context, userID, id string) (*Favorite, error) {
	record, err := s.deps.Favorites.FindOwned(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("find favorite: %w", err)
	}
	return &Favorite{data: record}, nil
}

func announce(c *domain.Ctx, name string, favorite *Favorite) {
	view := favorite.View()
	c.Emit(event.Event{Name: name, ConversationID: view.ConversationID,
		Payload: map[string]any{"favorite_id": view.ID, "favorite": view}})
}

// Pinned 返回启用的收藏，作为固定上下文发给智能体。
func (s *FavoriteService) Pinned(ctx context.Context, conversationID string) ([]string, error) {
	records, err := s.deps.Favorites.List(ctx, conversationID)
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}
	var pinned []string
	for _, record := range records {
		if favorite := (&Favorite{data: record}); favorite.Enabled() {
			pinned = append(pinned, favorite.Context())
		}
	}
	return pinned, nil
}
