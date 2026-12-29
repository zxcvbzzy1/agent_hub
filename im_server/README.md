# im_server

聊天业务的 Go 服务，用来替换 `im_backend`。目前完成配置、注册登录、Bearer 鉴权和健康检查。

## 启动

在仓库根目录执行：

```bash
cp config/im_server.example.yaml config/im_server.yaml   # 填写 agent_flow.token 和 redis.url
cd im_server && go run ./cmd/im-server -config ../config/im_server.yaml
curl http://127.0.0.1:8010/health
```

## 检查

```bash
gofmt -l . && golangci-lint run ./... && go test -race ./...
```

`internal/bootstrap` 的测试需要一次性的 MongoDB 和 Redis，用 `IM_TEST_MONGO_URL`、`IM_TEST_REDIS_URL` 指定，没有设置时跳过。
测试会新建 `im_server_test_*` 库，结束后删除。不要指向 100.82.31.1。
