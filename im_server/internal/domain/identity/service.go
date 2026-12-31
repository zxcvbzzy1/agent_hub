package identity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

// Deps 是用户业务的依赖，全部来自 infra 的统一接口。
type Deps struct {
	Users    interfaces.UserRepository
	Sessions interfaces.SessionRepository
	Hasher   interfaces.PasswordHasher
	Tokens   interfaces.TokenIssuer
	IDs      interfaces.IDGenerator
	Now      func() time.Time
	// TTL 是登录的有效期。
	TTL time.Duration
}

// Service 处理注册、登录和令牌校验。
type Service struct {
	deps      Deps
	decoyHash string
}

// NewService 创建用户服务。decoyHash 让「用户不存在」和「密码错误」的耗时接近。
func NewService(deps Deps) (*Service, error) {
	decoy, err := deps.Hasher.Hash("decoy-password")
	if err != nil {
		return nil, fmt.Errorf("prepare decoy hash: %w", err)
	}
	return &Service{deps: deps, decoyHash: decoy}, nil
}

// Register 创建用户并直接登录。
func (s *Service) Register(ctx context.Context, in Registration) (Login, error) {
	in = in.clean()
	if err := in.validate(); err != nil {
		return Login{}, err
	}
	hash, err := s.deps.Hasher.Hash(in.Password)
	if err != nil {
		return Login{}, fmt.Errorf("hash password: %w", err)
	}
	user := newUser(s.deps.IDs.NewID(), in, hash, s.deps.Now())
	if err := s.deps.Users.Create(ctx, user.data); err != nil {
		return Login{}, fmt.Errorf("create user: %w", err)
	}
	return s.startSession(ctx, user)
}

// Login 用用户名或邮箱登录。
func (s *Service) Login(ctx context.Context, login, password string) (Login, error) {
	record, err := s.deps.Users.FindByLogin(ctx, strings.TrimSpace(login))
	found := err == nil
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return Login{}, fmt.Errorf("find user: %w", err)
	}
	hash := s.decoyHash
	if found {
		hash = record.PasswordHash
	}
	if len(password) > maxPassword {
		return Login{}, ErrInvalidCredentials
	}
	ok, err := s.deps.Hasher.Verify(password, hash)
	if err != nil {
		return Login{}, fmt.Errorf("verify password: %w", err)
	}
	if !found || !ok {
		return Login{}, ErrInvalidCredentials
	}
	return s.startSession(ctx, &User{data: record})
}

func (s *Service) startSession(ctx context.Context, user *User) (Login, error) {
	token, err := s.deps.Tokens.New()
	if err != nil {
		return Login{}, fmt.Errorf("new token: %w", err)
	}
	session := newSession(s.deps.Tokens.Digest(token), user.ID(), s.deps.Now(), s.deps.TTL)
	if err := s.deps.Sessions.Create(ctx, session.data); err != nil {
		return Login{}, fmt.Errorf("create session: %w", err)
	}
	return Login{User: user, Token: token}, nil
}

// Authenticate 根据令牌返回当前用户。
func (s *Service) Authenticate(ctx context.Context, token string) (*User, error) {
	record, err := s.deps.Sessions.Find(ctx, s.deps.Tokens.Digest(token))
	if fault.Is(err, fault.KindNotFound) {
		return nil, ErrSessionInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}
	if !(session{data: record}).active(s.deps.Now()) {
		return nil, ErrSessionInvalid
	}
	user, err := s.deps.Users.FindByID(ctx, record.UserID)
	if fault.Is(err, fault.KindNotFound) {
		return nil, ErrSessionInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("find session user: %w", err)
	}
	return &User{data: user}, nil
}

// Logout 删除登录，令牌立即失效。
func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.deps.Sessions.Delete(ctx, s.deps.Tokens.Digest(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
