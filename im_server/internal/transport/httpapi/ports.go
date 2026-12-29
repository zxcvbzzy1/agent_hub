// Package httpapi 提供 HTTP 接口：解析请求、鉴权，并把业务错误转成状态码。
package httpapi

import (
	"context"

	"agenthub/internal/domain/identity"
)

// AuthService 是鉴权接口需要的业务能力。
type AuthService interface {
	Register(ctx context.Context, in identity.Registration) (identity.Login, error)
	Login(ctx context.Context, login, password string) (identity.Login, error)
	Authenticate(ctx context.Context, token string) (identity.User, error)
	Logout(ctx context.Context, token string) error
}

// Pinger 检查一个外部依赖是否可用。
type Pinger interface {
	Ping(ctx context.Context) error
}
