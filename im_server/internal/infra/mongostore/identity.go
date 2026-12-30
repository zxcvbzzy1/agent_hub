package mongostore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"agenthub/internal/legacy/domain/identity"
)

type userDoc struct {
	ID           string    `bson:"_id"`
	Username     string    `bson:"username"`
	Email        string    `bson:"email"`
	DisplayName  string    `bson:"display_name"`
	AvatarURL    string    `bson:"avatar_url"`
	PasswordHash string    `bson:"password_hash"`
	CreatedAt    time.Time `bson:"created_at"`
	UpdatedAt    time.Time `bson:"updated_at"`
}

// Users 实现用户仓储。
type Users struct{ col *mongo.Collection }

// NewUsers 创建用户仓储。
func NewUsers(c *Client) *Users { return &Users{col: c.db.Collection(usersCollection)} }

// Create 写入新用户，唯一索引保证用户名和邮箱不重复。
func (r *Users) Create(ctx context.Context, u identity.User) error {
	_, err := r.col.InsertOne(ctx, userDoc(u))
	if mongo.IsDuplicateKeyError(err) {
		switch {
		case strings.Contains(err.Error(), usernameIndex):
			return identity.ErrUsernameTaken
		case strings.Contains(err.Error(), emailIndex):
			return identity.ErrEmailTaken
		}
	}
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

// FindByID 按 ID 查询用户。
func (r *Users) FindByID(ctx context.Context, id string) (identity.User, error) {
	return r.findOne(ctx, bson.D{{Key: "_id", Value: id}})
}

// FindByLogin 按用户名或邮箱查询。用户名不含 @，两者不会混淆。
func (r *Users) FindByLogin(ctx context.Context, login string) (identity.User, error) {
	if strings.Contains(login, "@") {
		return r.findOne(ctx, bson.D{{Key: "email", Value: strings.ToLower(login)}})
	}
	return r.findOne(ctx, bson.D{{Key: "username", Value: login}})
}

func (r *Users) findOne(ctx context.Context, filter bson.D) (identity.User, error) {
	var doc userDoc
	err := r.col.FindOne(ctx, filter).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return identity.User{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.User{}, fmt.Errorf("find user: %w", err)
	}
	return identity.User(doc), nil
}

type sessionDoc struct {
	TokenHash string    `bson:"_id"`
	UserID    string    `bson:"user_id"`
	ExpiresAt time.Time `bson:"expires_at"`
	CreatedAt time.Time `bson:"created_at"`
}

// Sessions 实现登录会话仓储。
type Sessions struct{ col *mongo.Collection }

// NewSessions 创建会话仓储。
func NewSessions(c *Client) *Sessions {
	return &Sessions{col: c.db.Collection(sessionsCollection)}
}

// Create 写入会话。
func (r *Sessions) Create(ctx context.Context, s identity.Session) error {
	if _, err := r.col.InsertOne(ctx, sessionDoc(s)); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// Find 按令牌摘要查询会话。
func (r *Sessions) Find(ctx context.Context, tokenHash string) (identity.Session, error) {
	var doc sessionDoc
	err := r.col.FindOne(ctx, bson.D{{Key: "_id", Value: tokenHash}}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return identity.Session{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Session{}, fmt.Errorf("find session: %w", err)
	}
	return identity.Session(doc), nil
}

// Delete 删除会话；会话不存在时不报错。
func (r *Sessions) Delete(ctx context.Context, tokenHash string) error {
	if _, err := r.col.DeleteOne(ctx, bson.D{{Key: "_id", Value: tokenHash}}); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
