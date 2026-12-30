package auth

import (
	"context"

	"agenthub/internal/legacy/domain/identity"
)

// UserRepository 保存用户。用户名或邮箱重复时，Create 返回 ErrUsernameTaken 或 ErrEmailTaken；
// 查不到时，两个 Find 方法返回 ErrNotFound。
type UserRepository interface {
	Create(ctx context.Context, user identity.User) error
	FindByID(ctx context.Context, id string) (identity.User, error)
	FindByLogin(ctx context.Context, login string) (identity.User, error)
}

// SessionRepository 按令牌摘要保存登录会话。查不到时，Find 返回 ErrNotFound。
type SessionRepository interface {
	Create(ctx context.Context, session identity.Session) error
	Find(ctx context.Context, tokenHash string) (identity.Session, error)
	Delete(ctx context.Context, tokenHash string) error
}

// PasswordHasher 生成和校验密码哈希。
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, hash string) (bool, error)
}

// TokenIssuer 生成随机令牌，并计算令牌摘要。
type TokenIssuer interface {
	New() (string, error)
	Digest(token string) string
}

// IDGenerator 生成用户 ID。
type IDGenerator interface{ NewID() string }
