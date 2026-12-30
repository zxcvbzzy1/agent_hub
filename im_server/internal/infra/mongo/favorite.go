package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
)

type favoriteDoc struct {
	ID              string        `bson:"_id"`
	ConversationID  string        `bson:"conversation_id"`
	OwnerID         string        `bson:"owner_id"`
	Title           string        `bson:"title"`
	Content         string        `bson:"content"`
	SourceMessageID string        `bson:"source_message_id"`
	Enabled         bool          `bson:"enabled"`
	CreatedAt       clock.Seconds `bson:"created_at"`
	UpdatedAt       clock.Seconds `bson:"updated_at"`
}

// Favorites 实现收藏仓储。
type Favorites struct {
	collection[favoriteDoc, interfaces.FavoriteRecord]
}

// NewFavorites 创建收藏仓储。
func NewFavorites(c *Client) *Favorites {
	return &Favorites{collection[favoriteDoc, interfaces.FavoriteRecord]{col: c.db.Collection(favoritesCollection), missing: "收藏不存在",
		toItem: func(d favoriteDoc) interfaces.FavoriteRecord { return interfaces.FavoriteRecord(d) }}}
}

// Insert 保存收藏。
func (r *Favorites) Insert(ctx context.Context, f interfaces.FavoriteRecord) error {
	return r.insert(ctx, favoriteDoc(f))
}

// List 返回会话的收藏，旧的在前。
func (r *Favorites) List(ctx context.Context, conversationID string) ([]interfaces.FavoriteRecord, error) {
	return r.find(ctx, bson.M{"conversation_id": conversationID}, oldestFirst, 0)
}

// FindOwned 返回自己的收藏。
func (r *Favorites) FindOwned(ctx context.Context, id, ownerID string) (interfaces.FavoriteRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id, "owner_id": ownerID})
}

// Update 保存对收藏的修改。
func (r *Favorites) Update(ctx context.Context, f interfaces.FavoriteRecord) error {
	_, err := r.updateOne(ctx, bson.M{"_id": f.ID},
		bson.M{"title": f.Title, "content": f.Content, "enabled": f.Enabled, "updated_at": f.UpdatedAt})
	return err
}

// Delete 删除收藏。
func (r *Favorites) Delete(ctx context.Context, id string) error {
	return r.deleteMany(ctx, bson.M{"_id": id})
}

// RemoveByConversation 删除会话的收藏。
func (r *Favorites) RemoveByConversation(ctx context.Context, conversationID string) error {
	return r.deleteMany(ctx, bson.M{"conversation_id": conversationID})
}
