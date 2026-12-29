# im_server

聊天业务的 Go 服务，前端唯一访问的后端。负责登录、会话、消息、任务、附件、收藏和事件推送；智能体、记忆、技能、工作目录和部署通过 gRPC 交给 `agent_flow`。

## 启动

先启动 MongoDB、Redis 和 `agent_flow`，配置文件的准备见[根目录说明](../README.md#启动)。

```bash
cd im_server
go run ./cmd/im-server -config ../config/im_server.yaml
curl http://127.0.0.1:8010/health
```

`/health` 会检查 MongoDB、Redis 和 `agent_flow`，任何一个不可用就返回 503。可以在同一台机器运行多个进程，后台任务用 Redis 租约分配；分开部署时要共用附件目录。

## 代码组织

依赖只能指向内层，由 `golangci-lint` 的 `depguard` 检查：

| 层 | 目录 | 职责 | 可以导入 |
| --- | --- | --- | --- |
| 领域 | `internal/domain/*` | 实体、业务规则、领域错误、跨层共用的请求和结果类型 | 标准库 |
| 用例 | `internal/usecase/*` | 业务流程，在 `ports.go` 声明自己需要的接口 | 领域 |
| 入口 | `internal/transport/httpapi`、`worker` | HTTP、SSE、鉴权、错误转换和后台任务 | 领域、gin |
| 基础设施 | `internal/infra/*` | 实现用例声明的接口 | 领域、第三方客户端 |
| 装配 | `internal/bootstrap`、`cmd` | 创建对象并通过构造函数注入 | 所有层 |

接口由使用方声明，实现方不导入接口所在的包。用例之间不互相导入。

| 用例 | 内容 |
| --- | --- |
| `task`、`projection`、`runcontrol` | 启动任务、跟踪运行并保存回复、取消和读取运行 |
| `conversation`、`message`、`question` | 会话、消息、智能体的提问和回答 |
| `file`、`artifact`、`workspace` | 附件、上传的产物、工作目录 |
| `favorite`、`memory`、`auth` | 收藏、记忆页面的会话名称、登录 |
| `notify`、`cleanup` | 事件的保存、推送和补发；级联删除和重试 |

智能体、技能和部署没有聊天侧的业务规则，HTTP 入口声明接口后，由 `infra/agentflow` 直接实现。

## 数据

- MongoDB 的 `im_*` 集合只由本服务写入。令牌只保存 SHA-256 摘要，密码使用 Argon2id。
- 附件和上传的产物保存在 `storage.root`，按编号存放。启动任务前，再把 `agent_flow` 缺少的附件传过去。
- 事件先写 MongoDB，再推送到 Redis Stream；没有推送成功的由后台补发。见 [EVENTS.md](../EVENTS.md)。
- 删除会话时先标记，再逐项清理消息、附件、运行、记忆和工作目录，失败由后台重试。用户自己填写的本机目录只解除关联，不删除文件。

任务和回复使用由任务编号推导的固定编号，重复执行不会产生重复的消息。

## 错误

| HTTP | 含义 |
| --- | --- |
| 400 | 参数错误 |
| 410 | 文件已经删除 |
| 401 | 没有令牌或令牌失效 |
| 404 | 不存在，或不属于当前用户 |
| 409 | 状态冲突，例如任务正在运行、文件已被修改 |
| 413 | 上传内容超过限制 |
| 503、504 | `agent_flow` 或数据库不可用、超时 |

## 检查

```bash
gofmt -l . && golangci-lint run ./... && go test -race ./...
```

`internal/bootstrap`、`infra/mongostore` 和 `infra/redisstore` 的集成测试需要临时的 MongoDB 和 Redis，用 `IM_TEST_MONGO_URL`、`IM_TEST_REDIS_URL` 指定，没有设置时跳过。测试会新建 `im_server_test_*` 和 `im_store_test_*` 库，结束后删除。不要指向正在使用的库。
