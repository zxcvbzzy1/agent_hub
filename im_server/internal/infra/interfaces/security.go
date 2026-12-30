package interfaces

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

// IDGenerator 生成随时间递增的编号。
type IDGenerator interface{ NewID() string }
