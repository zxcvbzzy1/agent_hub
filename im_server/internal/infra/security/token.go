package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
)

const tokenBytes = 32

// Tokens 生成 256 位随机令牌，数据库只保存它的 SHA-256 摘要。
type Tokens struct{}

// New 返回一个新的随机令牌。
func (Tokens) New() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Digest 返回令牌的 SHA-256 摘要。
func (Tokens) Digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// UUIDs 生成按时间递增的 UUID（第 7 版），同一时刻的数据也能按编号排序。
type UUIDs struct{}

// NewID 返回一个新的 UUID。
func (UUIDs) NewID() string { return uuid.Must(uuid.NewV7()).String() }
