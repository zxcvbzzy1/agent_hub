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
	"agenthub/internal/infra/agentflow"
	"agenthub/internal/infra/localfs"
	"agenthub/internal/infra/mongostore"
	"agenthub/internal/infra/redisstore"
	"agenthub/internal/transport/httpapi"
	"agenthub/internal/transport/worker"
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
	worker  *worker.Worker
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
	res, err := app.open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	built, deps, err := build(cfg, res, logger)
	if err != nil {
		return nil, err
	}
	app.worker = built.worker
	closing := make(chan struct{})
	deps.AllowedOrigins, deps.Closing = cfg.HTTP.AllowedOrigins, closing
	// 不设置 WriteTimeout：SSE 连接会保持很久。
	app.server = &http.Server{
		Addr: cfg.HTTP.Listen, Handler: httpapi.NewRouter(deps),
		ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout,
	}
	app.server.RegisterOnShutdown(func() { close(closing) })
	return app, nil
}

// open 打开全部外部连接，并登记关闭顺序。
func (a *App) open(ctx context.Context, cfg config.Config) (resources, error) {
	var res resources
	var err error
	if res.mongo, err = mongostore.Connect(ctx, cfg.Mongo.URL, cfg.Mongo.Database); err != nil {
		return res, err
	}
	a.closers = append(a.closers, res.mongo)
	if err := res.mongo.EnsureIndexes(ctx); err != nil {
		return res, err
	}
	if res.redis, err = redisstore.Connect(ctx, cfg.Redis.URL, cfg.Redis.KeyPrefix); err != nil {
		return res, err
	}
	a.closers = append(a.closers, res.redis)
	flow := agentflow.Options{Address: cfg.AgentFlow.Address, Token: cfg.AgentFlow.Token, CAFile: cfg.AgentFlow.TLSCA}
	if res.flow, err = agentflow.Dial(flow); err != nil {
		return res, err
	}
	a.closers = append(a.closers, res.flow)
	if res.files, err = localfs.Open(cfg.Storage.Root, "files"); err != nil {
		return res, err
	}
	a.closers = append(a.closers, res.files)
	if res.artifacts, err = localfs.Open(cfg.Storage.Root, "artifacts"); err != nil {
		return res, err
	}
	a.closers = append(a.closers, res.artifacts)
	return res, nil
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
	group.Go(func() error { return a.worker.Run(groupCtx) })
	group.Go(func() error {
		<-groupCtx.Done()
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		if err := a.server.Shutdown(stopCtx); err != nil {
			return fmt.Errorf("stop http server: %w", err)
		}
		return nil
	})
	err = group.Wait()
	// 请求和后台任务都退出以后才关闭连接。
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return errors.Join(err, a.close(closeCtx))
}

func (a *App) close(ctx context.Context) error {
	var errs []error
	for i := len(a.closers) - 1; i >= 0; i-- {
		errs = append(errs, a.closers[i].Close(ctx))
	}
	return errors.Join(errs...)
}
