// im-server 是聊天业务的 HTTP 服务。
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	"agenthub/internal/bootstrap"
	"agenthub/internal/config"
)

func main() {
	path := flag.String("config", "config/im_server.yaml", "配置文件路径")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(*path, logger); err != nil {
		logger.Error("im_server stopped", "error", err)
		os.Exit(1)
	}
}

func run(path string, logger *slog.Logger) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	gin.SetMode(gin.ReleaseMode)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app, err := bootstrap.New(ctx, cfg, logger)
	if err != nil {
		return err
	}
	return app.Run(ctx)
}
