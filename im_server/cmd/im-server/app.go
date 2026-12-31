package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"

	"agenthub/internal/api"
	"agenthub/internal/config"
	"agenthub/internal/infra/agentflow"
	"agenthub/internal/infra/mongo"
	"agenthub/internal/infra/redis"
	"agenthub/internal/infra/storage"
	"agenthub/internal/worker"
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

// app 是装配好的服务。
type app struct {
	server  *http.Server
	worker  *worker.Worker
	logger  *slog.Logger
	closers []closer
}

// newApp 连接外部依赖并组装服务。失败时会关闭已经打开的连接。
func newApp(ctx context.Context, cfg config.Config, logger *slog.Logger) (_ *app, err error) {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	a := &app{logger: logger}
	defer func() {
		if err != nil {
			err = errors.Join(err, a.close(context.WithoutCancel(ctx)))
		}
	}()
	infra, err := a.open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	background, deps, err := wire(cfg, infra, logger)
	if err != nil {
		return nil, err
	}
	a.worker = background
	closing := make(chan struct{})
	deps.AllowedOrigins, deps.Closing = cfg.HTTP.AllowedOrigins, closing
	// 不设置 WriteTimeout：SSE 连接会保持很久。
	a.server = &http.Server{
		Addr: cfg.HTTP.Listen, Handler: api.NewRouter(deps),
		ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout,
	}
	a.server.RegisterOnShutdown(func() { close(closing) })
	return a, nil
}

// connections 是已经打开的外部连接。
type connections struct {
	mongo     *mongo.Client
	redis     *redis.Client
	flow      *agentflow.Client
	files     *storage.Blobs
	artifacts *storage.Blobs
}

// open 打开全部外部连接，并登记关闭顺序。
func (a *app) open(ctx context.Context, cfg config.Config) (connections, error) {
	var c connections
	var err error
	if c.mongo, err = mongo.Connect(ctx, cfg.Mongo.URL, cfg.Mongo.Database); err != nil {
		return c, err
	}
	a.closers = append(a.closers, c.mongo)
	if err := c.mongo.EnsureIndexes(ctx); err != nil {
		return c, err
	}
	if c.redis, err = redis.Connect(ctx, cfg.Redis.URL, cfg.Redis.KeyPrefix); err != nil {
		return c, err
	}
	a.closers = append(a.closers, c.redis)
	options := agentflow.Options{Address: cfg.AgentFlow.Address, Token: cfg.AgentFlow.Token, CAFile: cfg.AgentFlow.TLSCA}
	if c.flow, err = agentflow.Dial(options); err != nil {
		return c, err
	}
	a.closers = append(a.closers, c.flow)
	if c.files, err = storage.Open(cfg.Storage.Root, "files"); err != nil {
		return c, err
	}
	a.closers = append(a.closers, c.files)
	if c.artifacts, err = storage.Open(cfg.Storage.Root, "artifacts"); err != nil {
		return c, err
	}
	a.closers = append(a.closers, c.artifacts)
	return c, nil
}

// run 启动服务，直到 ctx 取消或监听失败，然后等待请求结束并关闭连接。
func (a *app) run(ctx context.Context) error {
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

func (a *app) close(ctx context.Context) error {
	var errs []error
	for i := len(a.closers) - 1; i >= 0; i-- {
		errs = append(errs, a.closers[i].Close(ctx))
	}
	return errors.Join(errs...)
}
