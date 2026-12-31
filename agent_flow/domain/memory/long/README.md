# 长期记忆

## 分层与接入

- **L3**：`{storage.root}/long_memory/{user_id}/standalone/{conversation_id}/runs/{run_id}.md`，不可变 UTF-8 原文。更新、聚合写入同级 `derived/{source_id}.md`。
- **L2**：MongoDB `long_memory_sources` 和 `long_memory_blocks`；结构见 `models.py`。文件路径相对 `long_memory` 目录；行号从 1 开始，首尾均包含。规则块正文等于文件对应完整行；JEV 提取块正文是提取结果，行号仅定位原文证据，不要求逐字相等。
- **L1**：每用户一份逻辑 `MEMORY.md`，后台按新增 L2 增量整合。`MemoryDocumentProvider` 使用运行开始时读取的文件快照（`c.material.memory`），不按当前问题动态召回。

代码位置：

| 目录 | 内容 |
| --- | --- |
| `domain/memory/long/` | 模型、检索、批次状态、可替换的规则（`policies.py`）和版本化提示词 |
| `domain/text.py` | 按行分块和 token 估算，知识库也使用 |
| `application/ports/memory.py` | 存储、文件、租约、分类和提取模型的接口。查询写成有名字的方法，例如 `batch_blocks` 是某一批次的记忆 |
| `application/memory/` | `service.py` 归档、生命周期和召回；`processing.py` 后台批次；`documents.py` L1 整合；`management.py` 用户查看和管理；`commands.py` 用户明确要求的修改；`coordinator.py` 与运行的衔接 |
| `infra/memory/`、`infra/jev/` | MongoDB 查询、管理页面的分页（`pages.py`）、文件、Redis 检查点、JEV SDK 和提取模型 |
| `bootstrap/long_memory.py` | 装配。依次创建文件整合、记忆服务和批次处理，全部通过构造函数传入。服务启动和停止时同时启停后台处理 |
| `rpc/memory.py` | gRPC 接口。会话名称由 `im_server` 补充 |

运行请求里没有可信的用户编号时跳过长期记忆，不使用公共默认用户。每个运行开始前读取一次 L1 文件，同一次运行里的所有智能体共用这个版本。上下文中声明 `{"provider_id": "long_term_memory", "enabled": false, "params": {}}` 可以禁用注入。每块每次运行只计一次使用次数。

**自动归档默认关闭**，由会话设置里的开关决定，随任务固定；关闭时仍然读取 L1。开启后，成功、失败和取消的运行都会在结束时归档，内容包括用户问题、回答和 `agent.think`，不包括流式片段。归档失败不影响运行结果，运行记录写入 `memory_status=failed` 和 `memory_error`；没有用户身份或没有开启时写 `skipped`。

## 生命周期与默认策略

- `block_id` 对应一个内容版本，`memory_id + version` 关联更新历史。更新后的旧块为 `superseded`，聚合原块为 `merged`，均退出召回。派生块通过 `derived_from_block_ids` 追溯来源。
- 删除、显式过期会沿派生关系停用后续记忆。删除会话同步停用其来源和派生块，混合来源聚合块整体停用。MD 和数据库历史保留，不使用 MongoDB TTL 物理删除。
- `expires_at` 为 UTC Unix 时间戳，默认 `None`。查询时即刻排除过期块；聚合继承原块最早过期时间。重新索引是插入缺失块，不覆盖已存在块的状态、版本、标签或使用次数。
- 源文档保存分段行号，不通过重新解析用户 Markdown 推断边界；正常分块约 1,000 个估算 token，无重叠，超长单行完整保留。
- `TokenCounter` 默认 `cjk-char-latin-4-v1`：中文按字符、其余内容按每 4 字符估算，结果不是模型 tokenizer 的精确 token 数。
- `rules` 模式的 `MemoryRouter` 默认全部接纳且标记 `unclassified`，接口返回是否收录、类型、标签、过期时间。生产组装默认启用 JEV，底层 `LongTermMemoryService` 可单独用于规则模式和测试。
- `MemoryRetriever` 默认 BM25（`BM25Retriever` 是共享 `domain/retrieval/` 中 `BM25Index` 与 `tokenize` 的记忆块适配，技能召回复用同一实现），`k1=1.5`、`b=0.75`，非负 IDF。英文按小写词项，中文按连续片段单字和双字词项；只在当前用户有效块中计算语料统计。默认最多 6 块、格式化后约 4,000 token，无匹配则为空。
- MongoDB 以内部 `_usage_run_ids` 数组实现每块每 run 的原子计数去重，不返回给召回方。本版采用用户有效块的内存 BM25 排序；大规模索引和使用记录压缩可后续替换仓储/检索实现。

## 记忆管理页面与接口

顶部导航“记忆”分为“记忆查询”“L1 文件预览”和“记忆生成”。文件预览包含版本、更新时间、待整合数量、错误及 Markdown 原文；BM25 诊断工具折叠展示，不控制运行时注入。记忆列表支持关键词（正文/标签字面匹配）、状态和会话筛选，多来源记忆可按任一证据的会话筛选；详情区分提取正文、结构、分类概率、所有原文证据和版本关系。过期时间到达后，页面直接显示已过期，无需后台扫描更新状态。列表与详情支持软删除，级联失效派生记忆，并按来源映射移除 L1 段落；不调用模型重建文件。

下列接口均需登录，作用域由服务端认证确定，不能通过请求指定其他用户。无法访问的块或来源返回 404。

| `/api/im/memory` 下的接口 | 功能 |
| --- | --- |
| `GET /blocks` | 参数 `q/status/conversation_id/page/page_size`，默认有效状态、每页 20 条，最多 100 条 |
| `GET /blocks/{block_id}` | 正文、来源摘要及版本/派生关联 |
| `DELETE /blocks/{block_id}` | 删除自己的记忆、失效派生项并清理 L1 引用段落 |
| `GET /document` | 当前账号已发布的 L1 文件、版本及后台更新状态 |
| `GET /sources/{source_id}` | 只读来源文件，路径来自已授权来源记录 |
| `GET /conversations` | 当前用户记忆涉及的会话 |
| `GET /settings` | 当前配置 `item` 与系统默认值 `defaults` |
| `PUT /settings` | 保存个人检索配置 |
| `POST /recall-test` | `{query, config?}`，不传 config 时使用个人已保存配置 |
| `GET /processing-settings` | 个人生成配置、默认值、固定 24 小时规则及模型凭据就绪状态（不返回密钥） |
| `PUT /processing-settings` | 保存 `mode/run_batch_size/noul_threshold`；生成独立配置版本 |
| `GET /batches` | 当前账号的批次分页，默认 20、最多 100 条 |
| `GET /batches/{batch_id}` | 阶段、计数、失败原因、各类别进度和前 100 条候选诊断 |
| `POST /batches/{batch_id}/retry` | 仅重试自己的失败批次，保留检查点；非失败状态返回 409，外部用户返回 404 |
| `DELETE /batches/{batch_id}` | 将自己的整个批次标记为 deleted，停用关联记忆并增量清理 L1；后台物理清理批次、候选和关联 L2，重复删除幂等 |

检索与生成配置共用 MongoDB `long_memory_settings`，`user_id` 唯一；检索参数存于 `retrieval`，生成参数与版本存于 `processing.config`、`processing.revision`。两个接口分别原子更新自己的字段，不会覆盖另一类配置。默认检索参数 `limit=6`、`token_budget=4000`、`k1=1.5`、`b=0.75`；可设置范围分别为 1–50、128–32000、(0,5]、[0,1]。未配置用户读取系统默认值，不创建空配置。

检索配置只影响 BM25 诊断与显式记忆查询，不改变运行时静态文件注入。已运行任务继续使用启动快照。查询页筛选不改变用户级共享范围。

`recall_result(scope, query, config=...)` 接受运行时 `RecallOptions` 并返回 `RecallResult`，与 `recall(...)` 共用排序、预算选择和格式化。管理接口先校验 `RetrievalSettings`，再转换为运行时选项。结果包含有效语料数、匹配数、选中块、前 100 条候选诊断、最终 L1 文本及 token 估算；超出 100 条有截断标识，所有已选块仍完整返回。诊断区分 `selected`、`limit`、`token_budget`；空结果区分 `no_memory`、`no_match`、`token_budget`。BM25 分数不是概率。

测试是只读操作：不会生成 run、增加使用次数、保存配置或更新记忆。每次默认检索按本次配置创建独立 BM25 实例，不修改共享参数。自定义检索器可通过 `retriever_factory(config)` 扩展，原有显式 `retriever` 注入仍兼容。

## L1 文件与增量整合

后台每 30 秒扫描有效 L2。首次把既有有效 L2 视为待处理输入，以后仅整合新增或修改的块。输入包含旧段落、本批变化、UTC 时间、项目工作路径、全部原文证据 `path#Lstart-Lend` 和来源运行状态；无法可靠确定的历史项目标为未知。模型返回增量段落修改，服务端验证来源 ID 并渲染完整 Markdown，无关段落保持不变。检查点持久化于 MongoDB `long_memory_documents.processed`；失败保留旧文件与待处理输入，后台重试。

每次发布写入不可变的 `{user}/l1/{revision}-{uuid}/MEMORY.md`，MongoDB 文档中的 `file_path` 是当前逻辑文件的原子发布指针。不会覆盖 L3 原文。Redis 用户级 L1 租约、MongoDB 写入者标识与 revision CAS 共同防止旧任务覆盖新版本。删除、失效和过期仅按来源映射移除段落，混合来源段落整体移除；读取前再次验证，清理失败时跳过注入，已启动任务保持原快照。

L1 与提取使用同一个模型连接。配置项 `memory.document_input_budget` 默认 12000，`memory.document_token_budget` 默认 4000（估算 token）。输入按完整块分批，单块或输出超限时保留待处理项并报告错误，不截断内容；可通过配置增加预算。

`manage_memory` 工具提供 search / remember / correct / forget。修改必须引用当前用户明确要求修改记忆的原话，身份取自当前 run 的可信 scope。明确操作建立独立证据源和 L2，不需要开启整段对话自动归档；L1 更新失败时工具明确返回待处理状态。

## JEV 分类和批量提取

未配置账号的默认值为 `mode=jev`、`run_batch_size=1`、`noul_threshold=0.7`，分别可设置 `jev/rules`、1–100、0–1。生成配置保存在统一设置文档的 `processing` 字段；只对之后归档的 run 生效，已入队来源带有不可变配置快照和版本，旧记忆不重提取。

L3 归档不等待模型。新来源以 `index_status=queued` 持久化；后台按用户和配置版本组批，跨会话。未满 N 个 run 时等待，最早来源满 24 小时自动触发。批次开始后 run 清单固定，后到的来源进入下一批。

候选规则分块及 Noul、Choice 的中间结果保存在 Redis，批次终态后写入 MongoDB `long_memory_candidates` 作为最终诊断。Noul ≥ 阈值才分类，否则保留拒绝记录而不进入 L2。Choice 保存五类完整概率、整体置信度和响应实际模型版本，以最高概率选唯一主类别，低置信度不额外拒绝。候选保留 run 状态及 think 事件关联。**所有候选分类完成后才允许任何提取调用**。

五类各有独立提示词和结构，定义于 `processing.py` 与 `prompts.py`：

| 类别 | 结构字段 |
| --- | --- |
| user_preference | topic / preference / scope / conditions |
| project_state | project / object / status / progress / blockers / next_steps / observed_at |
| user_fact | subject / attribute / value / scope / valid_time |
| decision | decision / actor / status / rationale / constraints / decided_at |
| reusable_conclusion | problem / experimental_conditions / observations / conclusion / applicability / limitations |

字段使用字符串或 null，未知内容不补全。每条输出必须有 `content`、`structure`、`tags` 和本类别子批中的 `evidence_candidate_ids`。代码校验后映射真实文件和行号，拒绝模型捏造的候选。提取明确区分事实、建议、假设和 think 猜测，允许返回空列表。

按类别汇总，再按完整候选和服务端输入预算划分子批。子批结果通过 LLM 等价判断归并，同义内容合并证据，冲突和不同主体、项目、时间、条件分别保留。提取分组与归并检查点保存在 Redis，失败后保留以供重试复用。MongoDB `long_memory_batches` 仅保存完成/失败结果，不保存 owner、steps、extraction_groups 等运行态。默认每个模型调用最多尝试 3 次；失败批次不自动重试，用户修复配置后显式重试。所有候选被拒绝会正常完成。

提取结果直接进入 L2，不创建派生 MD。新增 `section_kind=extracted`、`batch_id`、`evidence_refs` 和 `evidence_source_ids`；单来源字段兼容指向首条证据。元数据保存结构、模型/提示词版本和每条证据的独立 Noul/Choice 结果，不计算混合置信度。整批完成标记是发布开关，未完成输出不参与有效查询或召回。删除任何证据来源会整条停用，并沿手动更新、聚合关系继续传播；读取时再次检查全部证据状态，防止并发删除或重试恢复已停用内容。

服务启动时扫描恢复，每 30 秒检查数量与等待时间。Redis 用户租约有效期 60 秒、15 秒续约；候选和检查点的每次写入都在同一个 Redis 事务中检查租约及批次 owner，失效 worker 不能续约、删除新租约或更新运行态。续约失败停止当前 worker。应用退出取消后台任务并释放租约，下一次启动复用 Redis 阶段结果。

### 存储边界

Redis key 前缀为 `{redis.key_prefix}:memory:{数据库命名空间}`，与运行控制使用同一个 Redis；命名空间与 MongoDB 部署及数据库绑定。`lease:<用户哈希>` 带 TTL，`batches` 和 `candidates:<batch_id>` 不自动过期。部署应启用 Redis AOF，未落库任务和失败重试检查点不能作为可随意清空的缓存。

模型处理结束后，在 Redis 将结果冻结为 `finalizing`。此时不再修改检查点或重新提取，只重放固定结果：写入最终候选诊断与 L2 块 → 写入 MongoDB 终态批次标记 → 标记来源 ready → 确认后删除成功批次的 Redis 运行态。MongoDB 中断时保留待落库快照，后台自动续写；批次完成标记之前的 L2 块不可召回。失败批次保存终态诊断，但保留 Redis 检查点直到成功重试；显式重试增加 attempt，旧 worker 的迟到写入不能覆盖较新终态。

批次状态转移由领域层校验：正常流转为 waiting → pending → classifying → extracting → finalizing → completed/failed；恢复提取任务允许回到分类并复用检查点，failed 仅允许显式重试进入 pending。任意状态均可删除，deleted 不允许转移为其他状态。删除先写入 MongoDB `long_memory_batch_deletions` 持久标记和批次 deleted 状态，标记优先于 Redis 的旧检查点；模型调用、候选写入、重试及发布均检查该标记。已在途的模型调用可以返回，但结果不能继续发布。

删除请求立即停用该批次全部来源及 L2/派生记忆，并按引用移除 L1 段落，不调用模型。后台每 30 秒扫描待清理标记，获得用户处理租约后重试 L1 清理，再物理删除失效 L2、批次、候选和 Redis 运行态；失败保留待清理标记，重启后继续。清理完成的批次从列表消失，仅保留精简删除标记防止迟到写入重建。L3 原文、来源删除标记和已启动任务的 L1 历史快照沿用既有保留策略。

配置在 `config/agent_flow.yaml` 的 `memory` 一节：

| 配置项 | 含义 |
| --- | --- |
| `typesafe_api_key` | JEV 的密钥，只在服务端使用。留空时不分类 |
| `jev_model` | 分类模型，默认 `jev-latest` |
| `model`、`base_url`、`api_key` | 提取和整合使用的模型连接，留空时使用 `llm.default` |
| `extraction_input_budget` | 单次提取的候选数据上限，默认 12000 估算 token。需要为提示词和输出预留空间；单个候选超限时报错并保留，不截断 |
| `document_input_budget`、`document_token_budget` | L1 整合的输入和输出上限 |

JEV 使用[官方 Python SDK](https://docs.typesafe.ai/sdk/python)，封装在通用的 `infra/jev/JevClient`，提示词、类别和问题编号由调用方传入。`infra/memory/jev.py` 只负责记忆的提示词。浏览器只看到模型凭据是否就绪，不接收密钥。

缺少凭据保留 L3 和失败批次，展示配置错误，不回退规则模式。`rules` 模式继续使用原有即时规则索引。切换模式不转换旧数据，也不改变已排队配置。

## 验证

```bash
cd agent_flow
.venv/bin/python -m pytest -q tests/test_long_memory.py tests/test_memory_*.py
```

测试使用临时目录、`fakeredis`、`mongomock` 和假模型，不需要 MongoDB、Redis 或真实模型。
