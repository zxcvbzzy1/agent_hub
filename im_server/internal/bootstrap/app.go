// Package bootstrap 创建具体对象并注入到各层，是唯一能看到所有实现的包。
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"

	"agenthub/internal/config"
	"agenthub/internal/infra/mongostore"
	"agenthub/internal/infra/redisstore"
	"agenthub/internal/infra/security"
	"agenthub/internal/transport/httpapi"
	"agenthub/internal/usecase/auth"
)

const (
	startupTimeout    = 15 * time.Second
	shutdownTimeout   = 15 * time.Second
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
)

type closer interface {
	Close(ctx context.Context) error
}

// App 是装配好的服务。
type App struct {
	server  *http.Server
	logger  *slog.Logger
	closers []closer
}

// New 连接外部依赖并组装服务。失败时会关闭已经打开的连接。
func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (_ *App, err error) {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	app := &App{logger: logger}
	defer func() {
		if err != nil {
			err = errors.Join(err, app.close(context.WithoutCancel(ctx)))
		}
	}()

	mongo, err := mongostore.Connect(ctx, cfg.Mongo.URL, cfg.Mongo.Database)
	if err != nil {
		return nil, err
	}
	app.closers = append(app.closers, mongo)
	if err := mongo.EnsureIndexes(ctx); err != nil {
		return nil, err
	}
	redis, err := redisstore.Connect(ctx, cfg.Redis.URL, cfg.Redis.KeyPrefix)
	if err != nil {
		return nil, err
	}
	app.closers = append(app.closers, redis)

	authService, err := auth.New(auth.Deps{
		Users: mongostore.NewUsers(mongo), Sessions: mongostore.NewSessions(mongo),
		Hasher: security.Argon2id{}, Tokens: security.Tokens{}, IDs: security.UUIDs{},
		Now: time.Now, TTL: cfg.Auth.SessionTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("build auth service: %w", err)
	}
	router := httpapi.NewRouter(httpapi.Deps{
		Auth: authService, Logger: logger, AllowedOrigins: cfg.HTTP.AllowedOrigins,
		Checks: map[string]httpapi.Pinger{"mongo": mongo, "redis": redis},
	})
	// 不设置 WriteTimeout：SSE 连接会保持很久。
	app.server = &http.Server{
		Addr: cfg.HTTP.Listen, Handler: router,
		ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout,
	}
	return app, nil
}

// Run 启动服务，直到 ctx 取消或监听失败，然后等待请求结束并关闭连接。
func (a *App) Run(ctx context.Context) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", a.server.Addr)
	if err != nil {
		return errors.Join(fmt.Errorf("listen %s: %w", a.server.Addr, err), a.close(context.WithoutCancel(ctx)))
	}
	a.logger.InfoContext(ctx, "im_server started", "address", listener.Addr().String())
	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error {
		if err := a.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve http: %w", err)
		}
		return nil
	})
	group.Go(func() error {
		<-groupCtx.Done()
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		return errors.Join(a.server.Shutdown(stopCtx), a.close(stopCtx))
	})
	return group.Wait()
}

func (a *App) close(ctx context.Context) error {
	var errs []error
	for i := len(a.closers) - 1; i >= 0; i-- {
		errs = append(errs, a.closers[i].Close(ctx))
	}
	return errors.Join(errs...)
}
