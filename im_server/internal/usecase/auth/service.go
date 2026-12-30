// Package auth 实现注册、登录、校验令牌和退出。
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"agenthub/internal/legacy/domain/identity"
)

const (
	minUsername = 2
	minPassword = 6
	maxPassword = 1024
)

// Deps 是 Service 需要的外部能力。
type Deps struct {
	Users    UserRepository
	Sessions SessionRepository
	Hasher   PasswordHasher
	Tokens   TokenIssuer
	IDs      IDGenerator
	Now      func() time.Time
	TTL      time.Duration
}

// Service 是鉴权用例。
type Service struct {
	deps      Deps
	decoyHash string
}

// New 创建鉴权用例。decoyHash 让“用户不存在”和“密码错误”的耗时接近。
func New(deps Deps) (*Service, error) {
	decoy, err := deps.Hasher.Hash("decoy-password")
	if err != nil {
		return nil, fmt.Errorf("prepare decoy hash: %w", err)
	}
	return &Service{deps: deps, decoyHash: decoy}, nil
}

// Register 创建用户并直接登录。
func (s *Service) Register(ctx context.Context, in identity.Registration) (identity.Login, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if err := validate(in); err != nil {
		return identity.Login{}, err
	}
	hash, err := s.deps.Hasher.Hash(in.Password)
	if err != nil {
		return identity.Login{}, fmt.Errorf("hash password: %w", err)
	}
	now := s.deps.Now()
	user := identity.User{
		ID: s.deps.IDs.NewID(), Username: in.Username, Email: in.Email,
		DisplayName: strings.TrimSpace(in.DisplayName), AvatarURL: in.AvatarURL,
		PasswordHash: hash, CreatedAt: now, UpdatedAt: now,
	}
	if user.DisplayName == "" {
		user.DisplayName = user.Username
	}
	if err := s.deps.Users.Create(ctx, user); err != nil {
		return identity.Login{}, fmt.Errorf("create user: %w", err)
	}
	return s.startSession(ctx, user)
}

// Login 用用户名或邮箱登录。
func (s *Service) Login(ctx context.Context, login, password string) (identity.Login, error) {
	user, err := s.deps.Users.FindByLogin(ctx, strings.TrimSpace(login))
	found := err == nil
	if err != nil && !errors.Is(err, identity.ErrNotFound) {
		return identity.Login{}, fmt.Errorf("find user: %w", err)
	}
	hash := s.decoyHash
	if found {
		hash = user.PasswordHash
	}
	if len(password) > maxPassword {
		return identity.Login{}, identity.ErrInvalidCredentials
	}
	ok, err := s.deps.Hasher.Verify(password, hash)
	if err != nil {
		return identity.Login{}, fmt.Errorf("verify password: %w", err)
	}
	if !found || !ok {
		return identity.Login{}, identity.ErrInvalidCredentials
	}
	return s.startSession(ctx, user)
}

// Authenticate 根据令牌返回当前用户。
func (s *Service) Authenticate(ctx context.Context, token string) (identity.User, error) {
	session, err := s.deps.Sessions.Find(ctx, s.deps.Tokens.Digest(token))
	if errors.Is(err, identity.ErrNotFound) {
		return identity.User{}, identity.ErrSessionInvalid
	}
	if err != nil {
		return identity.User{}, fmt.Errorf("find session: %w", err)
	}
	if !session.Active(s.deps.Now()) {
		return identity.User{}, identity.ErrSessionInvalid
	}
	user, err := s.deps.Users.FindByID(ctx, session.UserID)
	if errors.Is(err, identity.ErrNotFound) {
		return identity.User{}, identity.ErrSessionInvalid
	}
	if err != nil {
		return identity.User{}, fmt.Errorf("find session user: %w", err)
	}
	return user, nil
}

// Logout 删除会话，令牌立即失效。
func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.deps.Sessions.Delete(ctx, s.deps.Tokens.Digest(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Service) startSession(ctx context.Context, user identity.User) (identity.Login, error) {
	token, err := s.deps.Tokens.New()
	if err != nil {
		return identity.Login{}, fmt.Errorf("new token: %w", err)
	}
	now := s.deps.Now()
	err = s.deps.Sessions.Create(ctx, identity.Session{
		TokenHash: s.deps.Tokens.Digest(token), UserID: user.ID,
		CreatedAt: now, ExpiresAt: now.Add(s.deps.TTL),
	})
	if err != nil {
		return identity.Login{}, fmt.Errorf("create session: %w", err)
	}
	return identity.Login{User: user, Token: token}, nil
}

func validate(in identity.Registration) error {
	switch {
	case utf8.RuneCountInString(in.Username) < minUsername:
		return &identity.ValidationError{Message: "用户名至少 2 个字符"}
	case strings.Contains(in.Username, "@"):
		return &identity.ValidationError{Message: "用户名不能包含 @"}
	case !strings.Contains(in.Email, "@"):
		return &identity.ValidationError{Message: "邮箱格式不正确"}
	case utf8.RuneCountInString(in.Password) < minPassword:
		return &identity.ValidationError{Message: "密码至少 6 个字符"}
	case len(in.Password) > maxPassword:
		return &identity.ValidationError{Message: "密码过长"}
	}
	return nil
}
