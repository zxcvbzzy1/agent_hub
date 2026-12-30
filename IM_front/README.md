# IM_front

AgentHub 的网页前端，使用 Vue 3、Vite、Pinia 和 Ant Design Vue。只访问 `im_server` 的 `/api/im/*` 接口。

## 运行

```sh
npm install
npm run dev
```

默认打开 `http://localhost:5173`。`/api` 由 Vite 代理到 `http://127.0.0.1:8010`，后端地址不同时用 `IM_API_PROXY_TARGET` 指定：

```sh
IM_API_PROXY_TARGET=http://127.0.0.1:18010 npm run dev
```

局域网访问时加上 `-- --host 0.0.0.0`，其他机器打开 `http://<服务机器的 IP>:5173`。保持 `VITE_IM_API_BASE_URL` 为空，浏览器通过同源的 `/api` 访问后端。

## 检查和构建

```sh
npm run lint      # 错误和文件、函数大小检查
npm test          # 单元测试
npm run build     # 生产构建，输出到 dist/
```

长历史会话的浏览器检查见 [checks/chat_performance.md](checks/chat_performance.md)。

## 代码组织

| 目录 | 内容 |
| --- | --- |
| `api/` | 每类接口一个文件。登录令牌和错误提示在 `http.js` 统一处理 |
| `stores/` | 登录、智能体、会话列表和当前会话的状态 |
| `composables/` | 组件共用的逻辑，例如输入草稿、会话设置、任务轨迹 |
| `components/chat/` | 聊天页的各个部分：侧栏、消息、任务面板、智能体卡片、输入区和弹窗 |
| `components/trace/` | 轨迹弹窗：可以选中时间段的时间线，以及这段时间里的事件 |
| `components/training/` | 导出训练数据的弹窗，从轨迹弹窗和对话菜单打开 |
| `components/agents/` | 智能体的表单、工具选择和对话式创建 |
| `components/artifact/` | 产物卡片的各种内容 |
| `utils/` | 不依赖界面的函数，单元测试放在同一目录 |
| `views/` | 每个路由一个页面，只负责把组件和状态接起来 |
| `assets/` | 按页面区域拆分的样式，`main.css` 决定加载顺序 |

每个文件不超过 800 行，每个函数不超过 80 行。

## 实时更新

- 会话的事件流是 `GET /api/im/conversations/:id/events`，更新消息和任务状态。
- 打开轨迹弹窗时，再连接 `GET /api/im/runs/:id/events` 读取这次任务里所有智能体的事件，任务结束后自动断开。
- 两条流都用 `eventsource` 库连接，令牌放在 `Authorization` 请求头里，不放在地址里。`utils/eventStream.js` 负责断线续传。
- 浏览器只能收到 `utils/runtimeEvents.js` 登记过的事件名称。新增事件时同时修改根目录的 `EVENTS.md`。
