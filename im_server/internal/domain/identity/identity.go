// Package identity 定义用户、登录会话和相关业务错误。
package identity

import (
	"errors"
	"time"
)

var (
	// ErrInvalidCredentials 表示用户名或密码不正确。
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	// ErrSessionInvalid 表示令牌不存在、已过期或已退出。
	ErrSessionInvalid = errors.New("登录已失效")
	// ErrUsernameTaken 表示用户名已被注册。
	ErrUsernameTaken = errors.New("用户名已存在")
	// ErrEmailTaken 表示邮箱已被注册。
	ErrEmailTaken = errors.New("邮箱已存在")
	// ErrNotFound 表示没有找到记录。
	ErrNotFound = errors.New("记录不存在")
)

// ValidationError 表示用户输入不符合规则，内容可以直接展示给用户。
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

// User 是一个注册用户。PasswordHash 只在仓储和登录用例之间传递。
type User struct {
	ID           string
	Username     string
	Email        string
	DisplayName  string
	AvatarURL    string
	PasswordHash string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Session 是一次登录。只保存令牌摘要，不保存令牌本身。
type Session struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// Active 判断会话在 now 时是否仍然有效。
func (s Session) Active(now time.Time) bool { return now.Before(s.ExpiresAt) }

// Registration 是注册时提交的内容。
type Registration struct {
	Username    string
	Email       string
	Password    string
	DisplayName string
	AvatarURL   string
}

// Login 是登录或注册成功后的结果。Token 只在这里出现一次。
type Login struct {
	User  User
	Token string
}
