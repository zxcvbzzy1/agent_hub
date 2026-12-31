// Package identity 是用户业务：注册、登录、校验令牌和退出。
package identity

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

const (
	minUsername = 2
	minPassword = 6
	maxPassword = 1024
)

var (
	// ErrInvalidCredentials 表示用户名或密码不正确。
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	// ErrSessionInvalid 表示令牌不存在、已过期或已退出。
	ErrSessionInvalid = errors.New("登录已失效")
)

// Registration 是注册时提交的内容。
type Registration struct {
	Username    string
	Email       string
	Password    string
	DisplayName string
	AvatarURL   string
}

// clean 去掉多余空白。邮箱不区分大小写。
func (r Registration) clean() Registration {
	r.Username = strings.TrimSpace(r.Username)
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	r.DisplayName = strings.TrimSpace(r.DisplayName)
	return r
}

func (r Registration) validate() error {
	switch {
	case utf8.RuneCountInString(r.Username) < minUsername:
		return fault.Invalid("用户名至少 2 个字符")
	case strings.Contains(r.Username, "@"):
		return fault.Invalid("用户名不能包含 @")
	case !strings.Contains(r.Email, "@"):
		return fault.Invalid("邮箱格式不正确")
	case utf8.RuneCountInString(r.Password) < minPassword:
		return fault.Invalid("密码至少 6 个字符")
	case len(r.Password) > maxPassword:
		return fault.Invalid("密码过长")
	}
	return nil
}

// User 是一个注册用户。密码哈希只在这个业务里使用。
type User struct{ data interfaces.UserRecord }

func newUser(id string, r Registration, passwordHash string, now time.Time) *User {
	if r.DisplayName == "" {
		r.DisplayName = r.Username
	}
	return &User{data: interfaces.UserRecord{ID: id, Username: r.Username, Email: r.Email, DisplayName: r.DisplayName,
		AvatarURL: r.AvatarURL, PasswordHash: passwordHash, CreatedAt: now, UpdatedAt: now}}
}

// ID 返回编号。
func (u *User) ID() string { return u.data.ID }

// UserView 是对外的 JSON 格式，不包含密码哈希。
type UserView struct {
	UserID      string  `json:"user_id"`
	Username    string  `json:"username"`
	Email       string  `json:"email"`
	DisplayName string  `json:"display_name"`
	AvatarURL   string  `json:"avatar_url"`
	CreatedAt   float64 `json:"created_at"`
	UpdatedAt   float64 `json:"updated_at"`
}

// View 返回对外的格式。
func (u *User) View() UserView {
	d := u.data
	return UserView{UserID: d.ID, Username: d.Username, Email: d.Email, DisplayName: d.DisplayName, AvatarURL: d.AvatarURL,
		CreatedAt: unixSeconds(d.CreatedAt), UpdatedAt: unixSeconds(d.UpdatedAt)}
}

// unixSeconds 返回带小数的秒数，与前端现在使用的时间格式一致。
func unixSeconds(t time.Time) float64 { return float64(t.UnixMilli()) / 1000 }

// Login 是登录或注册成功后的结果。Token 只在这里出现一次。
type Login struct {
	User  *User
	Token string
}

// session 是一次登录。只保存令牌摘要，不保存令牌本身。
type session struct{ data interfaces.SessionRecord }

func newSession(tokenHash, userID string, now time.Time, ttl time.Duration) session {
	return session{data: interfaces.SessionRecord{TokenHash: tokenHash, UserID: userID, CreatedAt: now, ExpiresAt: now.Add(ttl)}}
}

// active 判断登录在 now 时是否仍然有效。
func (s session) active(now time.Time) bool { return now.Before(s.data.ExpiresAt) }
