# 接口契约用例

同一套用例先对旧后端 `im_backend` 运行，再对新后端 `im_server` 运行。用例只走 HTTP，不导入业务代码，也不调用真实模型。

| 文件 | 内容 |
| --- | --- |
| `client.py` | 访问后端的唯一入口。新旧路径不同时只改这里 |
| `fake_llm.py` | 假模型服务，兼容 JSON 决策和原生工具调用两种格式 |
| `test_auth.py` | 注册、登录、退出、Bearer 校验 |
| `test_chat.py` | 发消息、执行、历史、收藏、重新生成、分页 |
| `test_events.py` | SSE 快照、实时事件、断线续传 |
| `test_files.py` | 上传、附加、下载、删除、归属 |
| `test_questions.py` | 提问、回答、重复提交、取消后回答 |
| `test_cancel.py` | 取消、重复取消、取消后继续使用 |
| `test_isolation.py` | 新后端的访问边界，旧后端预期失败 |

## 运行

用例会注册用户、写入会话和文件，**只能对临时 MongoDB、Redis 运行，不要连接正在使用的库**。

`im_backend` 启动时会读取仓库根目录的 `.env`，已经存在的环境变量优先。下面的变量要全部设置，否则会连到 `.env` 里的地址。

```bash
# 1. 假模型
python tests/contract/fake_llm.py --port 18080

# 2. 旧后端，另开一个终端（端口换成你的临时 MongoDB、Redis）
export IM_MONGO_URL=mongodb://127.0.0.1:27117/ IM_MONGO_DB=contract_im
export AGENT_FLOW_MONGO_URL=mongodb://127.0.0.1:27117/ AGENT_FLOW_MONGO_DB=contract_flow
export REDIS_URL=redis://127.0.0.1:6479/0 REDIS_KEY_PREFIX=agenthub-contract
export LLM_BASE_URL=http://127.0.0.1:18080/v1 DEEPSEEK_BASE_URL=http://127.0.0.1:18080/v1 DEEPSEEK_API=contract
export IM_AGENT_WORKDIR=/tmp/contract-work IM_SSE_COOKIE_SECURE=false
mkdir -p /tmp/contract-work
python -m uvicorn im_backend.api.index:app --port 18000

# 3. 用例，再开一个终端
CONTRACT_BASE_URL=http://127.0.0.1:18000 CONTRACT_LEGACY=1 python -m pytest tests/contract -q
```

没有设置 `CONTRACT_BASE_URL` 时，用例全部跳过。旧后端的上传文件会写进仓库的 `upload/`，运行后留在那里。
