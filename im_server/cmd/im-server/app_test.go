package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"agenthub/internal/config"
)

// 需要一次性的 MongoDB 和 Redis，地址由环境变量给出；没有设置时跳过。
func testConfig(t *testing.T) config.Config {
	t.Helper()
	mongoURL, redisURL := os.Getenv("IM_TEST_MONGO_URL"), os.Getenv("IM_TEST_REDIS_URL")
	if mongoURL == "" || redisURL == "" {
		t.Skip("设置 IM_TEST_MONGO_URL 和 IM_TEST_REDIS_URL 后运行")
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	return config.Config{
		Env: "dev", HTTP: config.HTTP{Listen: address},
		Mongo: config.Mongo{URL: mongoURL, Database: fmt.Sprintf("im_server_test_%d", time.Now().UnixNano())},
		Redis: config.Redis{URL: redisURL, KeyPrefix: "agenthub-dev:im"},
		Auth:  config.Auth{SessionTTL: time.Hour}, Storage: config.Storage{Root: t.TempDir()},
		AgentFlow: config.AgentFlow{Address: startAgentFlow(t), Token: "test"},
	}
}

// startAgentFlow 启动一个只有健康检查的 gRPC 服务。
func startAgentFlow(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	healthpb.RegisterHealthServer(server, health.NewServer())
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	return listener.Addr().String()
}

func startApp(t *testing.T, cfg config.Config) *mongo.Database {
	t.Helper()
	app, err := newApp(t.Context(), cfg, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.run(ctx) }()
	client, err := mongo.Connect(options.Client().ApplyURI(cfg.Mongo.URL))
	require.NoError(t, err)
	db := client.Database(cfg.Mongo.Database)
	t.Cleanup(func() {
		stop()
		assert.NoError(t, <-done, "应当正常退出")
		assert.NoError(t, db.Drop(context.Background()))
		assert.NoError(t, client.Disconnect(context.Background()))
	})
	require.Eventually(t, func() bool {
		return request(t, cfg, http.MethodGet, "/health", "", nil).status == http.StatusOK
	}, 5*time.Second, 20*time.Millisecond)
	return db
}

type reply struct {
	status int
	body   struct {
		Item struct {
			Token string `json:"token"`
		} `json:"item"`
		Detail string `json:"detail"`
	}
}

func request(t *testing.T, cfg config.Config, method, path, token string, payload any) reply {
	t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), method, "http://"+cfg.HTTP.Listen+path, bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return reply{}
	}
	defer func() { _ = res.Body.Close() }()
	out := reply{status: res.StatusCode}
	data, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &out.body))
	return out
}

func TestAuthAgainstRealStores(t *testing.T) {
	cfg := testConfig(t)
	db := startApp(t, cfg)
	user := map[string]string{"username": "alice", "email": "alice@example.com", "password": "secret1"}

	registered := request(t, cfg, http.MethodPost, "/api/im/auth/register", "", user)
	require.Equal(t, http.StatusOK, registered.status)
	token := registered.body.Item.Token
	require.NotEmpty(t, token)

	duplicate := request(t, cfg, http.MethodPost, "/api/im/auth/register", "", user)
	assert.Equal(t, http.StatusBadRequest, duplicate.status)
	assert.Equal(t, "用户名已存在", duplicate.body.Detail)
	byEmail := map[string]string{"username": "Alice@example.com", "password": "secret1"}
	assert.Equal(t, http.StatusOK, request(t, cfg, http.MethodPost, "/api/im/auth/login", "", byEmail).status)

	count, err := db.Collection("im_sessions").CountDocuments(t.Context(), bson.D{{Key: "_id", Value: token}})
	require.NoError(t, err)
	assert.Zero(t, count, "数据库里不能有令牌原文")

	assert.Equal(t, http.StatusOK, request(t, cfg, http.MethodGet, "/api/im/auth/me", token, nil).status)
	assert.Equal(t, http.StatusOK, request(t, cfg, http.MethodPost, "/api/im/auth/logout", token, nil).status)
	assert.Equal(t, http.StatusUnauthorized, request(t, cfg, http.MethodGet, "/api/im/auth/me", token, nil).status)
}

func TestConcurrentRegistrationCreatesOneUser(t *testing.T) {
	cfg := testConfig(t)
	startApp(t, cfg)
	var wg sync.WaitGroup
	statuses := make([]int, 8)
	for i := range statuses {
		wg.Go(func() {
			user := map[string]string{"username": "bob", "email": fmt.Sprintf("bob%d@example.com", i), "password": "secret1"}
			statuses[i] = request(t, cfg, http.MethodPost, "/api/im/auth/register", "", user).status
		})
	}
	wg.Wait()
	created := 0
	for _, status := range statuses {
		if status == http.StatusOK {
			created++
		}
	}
	assert.Equal(t, 1, created)
}

func TestNewFailsWhenRedisIsDown(t *testing.T) {
	cfg := testConfig(t)
	cfg.Redis.URL = "redis://127.0.0.1:1/0"
	_, err := newApp(t.Context(), cfg, slog.New(slog.DiscardHandler))
	require.ErrorContains(t, err, "ping redis")
}
