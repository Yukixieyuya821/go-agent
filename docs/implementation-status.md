# 功能实现状态与迭代清单

> 状态盘点日期：2026-08-23  
> 适用范围：当前 `go-agent` Agent Foundation Service MVP、Runtime 和 `demo/qa-business`。

本文档是后续迭代的功能基线。新增功能、能力变更或接口行为变化时，应同步更新本文档、`README.md`、`TECHNICAL-DESIGN.md` 和相关 OpenAPI/测试。

## 1. 状态定义

| 状态 | 含义 |
|---|---|
| **已实现** | 当前代码已经具备可运行实现，并有对应测试或可通过本地服务验证。 |
| **MVP/部分实现** | 已有最小闭环或接口骨架，但距离生产级能力仍有明确缺口。 |
| **未实现/规划中** | 文档或契约中已预留方向，但当前代码还不能使用。 |

## 2. 总体结论

当前基座已经跑通以下最小闭环：

```text
Run API
  -> Session/Message 内存存储
  -> 分层 Prompt 构建
  -> Mock 或 OpenAI Compatible 模型调用
  -> 模型 tool_calls 解析
  -> Tool 权限/策略检查
  -> 远程 HTTP/MCP Tool 执行
  -> tool result 回写
  -> 继续调用模型并返回最终结果
```

当前仍属于**进程内存 MVP**：核心 Loop、Prompt、HTTP Tool Calling、权限和审批状态机已经具备，但生产部署所需的 PostgreSQL/Redis、身份认证、分布式并发控制、完整 Schema 校验、协议扩展和可观测性还没有完成。

## 3. 功能状态矩阵

### 3.1 核心 Run / Agent Loop

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| 同步 Run API | **已实现** | `POST /v1/runs`，同步返回 `RunResult` | 异步 Run、消息队列未实现 |
| Agent Loop | **已实现** | 模型调用、assistant 消息持久化、tool call 循环、最终输出 | 仅单进程内存；生产级恢复和并发控制未完成 |
| 多轮 Tool Calling | **已实现** | 支持模型返回多个 `tool_calls`，执行后继续请求模型 | 依赖模型正确返回标准 Function Calling 格式 |
| 迭代预算 | **已实现** | `MaxIterations` | 预算策略仍是基础实现 |
| Tool 调用预算 | **已实现** | `MaxToolCalls` | 缺少更细粒度租户/Agent/用户成本策略 |
| Run 时长预算 | **已实现** | `MaxDurationSeconds` + context timeout | 超时当前部分表现为 `CANCELLED`，后续应区分 `TIMEOUT` |
| Run 查询 | **MVP/部分实现** | `GET /v1/runs/:run_id` | 仅进程内存，重启丢失 |
| Run 取消 | **MVP/部分实现** | `POST /v1/runs/:run_id/cancel`，进程内 context cancel | 无 Redis 广播；取消与超时状态还需细分 |
| TaskState | **MVP/部分实现** | 契约和基础状态随 Run 保存 | 尚未形成完整状态更新器、恢复和持久化机制 |
| Agent 注册/版本 | **MVP/部分实现** | 服务启动时注册 `default@v1`，未知 Agent 有默认回退 | 没有 Agent CRUD/版本发布 API，配置存于进程 |

### 3.2 Prompt / Context

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| 分层 Prompt | **已实现** | 平台安全、Runtime 约束、Agent、业务 Prompt、上下文、TaskState 等层 | 还没有 Prompt 配置中心和版本存储 |
| System 消息顺序 | **已实现** | 将系统层合并为首条 `system`，避免上游报 `System message must be at the beginning` | 需继续覆盖更多 Provider 兼容性测试 |
| Prompt Hash/版本 | **已实现** | 生成版本、Hash、token 估算 | Snapshot 默认不保存 |
| 业务 Prompt 注入 | **已实现** | `RunRequest.Prompt`、`ContextBlock` | 缺少脱敏、长度和敏感数据策略的完整实现 |
| Context Token 估算 | **MVP/部分实现** | 基于字符/rune 的近似估算 | 不是模型 tokenizer 精确计数 |
| Context 压缩 | **MVP/部分实现** | 保留 system/user/近期消息，尽量避免孤儿 tool result | 压缩策略简单；没有模型摘要、精确边界和持久化摘要 |
| Prompt Injection 防护 | **MVP/部分实现** | Trust Level 和平台/Runtime 层提示词契约已预留 | 没有完整输入检测、敏感信息过滤和策略引擎 |

### 3.3 Model Provider

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| Mock Provider | **已实现** | 可用于本地快速验证 Run | 不会主动产生 `tool_calls`，不能验证模型自动选 Tool |
| OpenAI Compatible Provider | **已实现** | 使用官方 `github.com/openai/openai-go/v3` SDK | 目前主要覆盖 Chat Completions；没有 Provider 路由和多模型故障转移 |
| `.env` 配置 | **已实现** | `godotenv`，系统环境变量优先，可用 `ENV_FILE` | 配置中心/密钥系统未接入 |
| Tool Schema 发送 | **已实现** | 将绑定工具转换为 OpenAI `tools` 参数 | 依赖上游模型/网关支持标准 Function Calling |
| Tool Call 响应解析 | **已实现** | 解析标准 `tool_calls` | 非标准网关格式需要适配器 |
| 流式模型输出 | **未实现/规划中** | 当前为非流式请求 | 需要 Provider streaming、事件转发和增量消息持久化 |
| Fallback 模型 | **MVP/部分实现** | Recovery Decision 可产生 `fallback` 决策 | Runtime 尚未真正切换到备用 Provider/模型 |

### 3.4 Tool System

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| Tool Registry | **已实现** | 注册、查询、更新、删除、列表 | 当前为进程内内存 Registry |
| Agent Tool Binding | **已实现** | Agent 绑定/解绑，Runtime 只向模型发送已绑定且启用的工具 | 没有持久化和版本发布策略 |
| HTTP/JSON Tool | **已实现** | Runtime 通过 HTTP POST 调用远程业务 Endpoint | 当前无连接池；重试/熔断未实现 |
| Tool 输入 JSON 合法性 | **MVP/部分实现** | 解析 JSON，支持基础对象/字段校验辅助函数 | 未接入完整 JSON Schema validator；运行路径仍需增强校验 |
| Tool 输出大小限制 | **已实现** | `MaxOutputBytes` 限制响应读取大小 | 缺少结构化输出 Schema 校验 |
| Tool 超时 | **已实现** | 每个 Tool 的 `TimeoutMS` | 缺少按协议细分和更完整的重试/熔断 |
| 权限检查 | **已实现** | Tool Permission 与 Run permissions 匹配 | 当前 permissions 由调用方传入，非可信 IAM 生成 |
| Tool Policy | **已实现** | allowlist/denylist、风险审批策略 | 缺少策略中心和动态策略版本 |
| 风险审批创建 | **MVP/部分实现** | 高风险或配置要求审批时创建 Approval | 批准后恢复原始 Loop 尚未实现 |
| 幂等字段/请求头 | **MVP/部分实现** | 支持 IdempotencyKey，并传给 HTTP Tool | 自动重试、幂等存储和去重未实现 |
| gRPC Tool | **未实现/规划中** | 技术设计预留 | 没有 gRPC Executor、连接管理和错误映射 |
| MCP Tool | **MVP/部分实现** | 使用官方 Go SDK，支持 Streamable HTTP、Legacy SSE、stdio、工具名映射、Header/Run Context、`tools/call`；stdio 默认强化 Python UTF-8 环境并隔离 stderr | 当前每次调用建立/关闭 Session；未实现 Session Pool、OAuth、动态 `tools/list` 导入和生产级 stdio/IAM 治理；Java/原生 MCP Server 仍需自行保证 UTF-8 stdout |
| JavaScript MCP Demo Server | **已实现** | 使用官方 JavaScript SDK v2，提供 `faq_search`、`order_lookup`、Streamable HTTP `/mcp` 和 `/healthz`；Demo 文档已覆盖 `registerTool`、Runtime 注册、Agent 绑定和 Windows UTF-8 curl | 默认仅监听回环地址；内存演示数据，不含认证、持久化、限流和生产部署治理 |
| WebSocket/SSE Tool | **未实现/规划中** | 无独立 WebSocket/SSE Executor | MCP Legacy SSE 已支持；这里指非 MCP 的通用流式 Tool 协议 |
| 进程内函数 Tool | **未实现/规划中** | 没有通用本地函数注册接口 | 后续可用于测试或平台内置工具，但需隔离权限和 panic |
| Tool 重试/熔断 | **未实现/规划中** | 仅有基础错误分类/字段预留 | 需要按幂等性、协议和错误类型实现 |
| Tool 服务发现 | **未实现/规划中** | Endpoint 直接配置 | 未接入注册中心、DNS/负载均衡或服务网格 |

### 3.5 Session / Storage / Memory

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| Session 创建/复用/reset | **已实现** | Runtime 内存 Store 和 HTTP API | 重启丢失；没有数据库 revision/分布式锁 |
| Message 链保存 | **已实现** | 保存 user/assistant/tool 消息，可查询 | 仅内存；没有分页、归档和审计存储 |
| PostgreSQL Schema | **MVP/部分实现** | `migrations/001_initial.sql` 已提供表和索引设计 | Go Repository 尚未实现，服务未连接 PostgreSQL |
| Redis 锁/取消广播 | **未实现/规划中** | 仅有进程内 session mutex/context cancel | 多实例并发和跨节点取消不可用 |
| Memory Manager | **MVP/部分实现** | 有进程内 `Search`/`Save`，按租户/业务/Agent/Namespace 过滤 | 未接入 Runtime Run；无 PostgreSQL、向量检索、自动记忆抽取 |
| 向量检索 | **未实现/规划中** | QA 文档说明业务侧可接入 | 基座没有 embedding/vector DB Provider |
| 业务 FAQ 召回 | **Demo 已实现；生产能力未实现** | Demo 内存关键词匹配 | 生产应由业务数据库、搜索服务或向量库提供 |

### 3.6 Governance / Security / Reliability

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| Approval 状态机 | **已实现** | PENDING/APPROVED/REJECTED/EXPIRED，含过期检查 | 决策后没有自动恢复 Run |
| 租户/业务字段 | **MVP/部分实现** | Run、Session、Tool 调用上下文携带 tenant/business | 没有认证、授权中间件和持久化隔离保障 |
| IAM/JWT | **未实现/规划中** | 当前使用调用方传入 `permissions` | 需接入 JWT/内部 IAM 并由服务端生成权限集合 |
| 敏感数据保护 | **MVP/部分实现** | Prompt 默认保存 Hash；Tool 请求带业务上下文头 | 缺少字段级脱敏、密钥系统、日志过滤和 Snapshot 加密 |
| Error Classification | **已实现** | Provider HTTP、timeout、cancel 等基础分类 | 分类维度和用户错误码仍需统一 |
| Model Retry/Backoff | **已实现** | 有限重试和指数退避 | fallback/continuation 尚未接入完整 Loop |
| Tool Retry | **未实现/规划中** | ToolDefinition 有 RetryPolicy 字段 | 尚无实际工具重试执行器 |
| 审计日志 | **MVP/部分实现** | Run events 和简单日志结构存在 | 无持久化审计、查询、脱敏和完整 trace |
| CompletionChecker | **未实现/规划中** | 契约中有相关类型预留 | 没有业务侧 checker Hook 执行链 |
| OutputValidator | **未实现/规划中** | 契约中有相关类型预留 | 没有统一输出校验和拒答/修复机制 |
| Hook System | **未实现/规划中** | 无独立 Hook 注册/执行模块 | 需要生命周期事件、失败策略和隔离 |

### 3.7 HTTP API / Observability / Deployment

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| Health/Ready/Metrics 路由 | **已实现** | `/healthz`、`/readyz`、`/metrics` | Metrics 目前是静态示例文本，不是真实指标采集 |
| SSE Events API | **MVP/部分实现** | 可读取当前已产生的事件快照 | 不是长期订阅流，不支持实时增量推送 |
| OpenAPI 草案 | **MVP/部分实现** | `api/openapi.yaml` 已有主要路径 | Schema 描述不完整，部分 Tool/Binding API 未完整建模 |
| Gin Release Mode | **已实现** | 默认 `GIN_MODE=release`，支持 debug/test | 无统一中间件/请求 ID/访问日志规范 |
| 结构化日志 | **MVP/部分实现** | 有简单事件日志封装 | 仍使用标准 log，无统一 JSON logger、trace correlation |
| OpenTelemetry | **未实现/规划中** | 仅架构设计提及 | 无 Tracer/Span/Exporter |
| Prometheus 真实指标 | **未实现/规划中** | `/metrics` 返回静态占位内容 | 无请求、Run、模型、Tool、Token、Cost 指标 |
| Docker/Compose | **MVP/部分实现** | `Dockerfile`、`docker-compose.yml` 文件存在 | Compose 尚未完成真实 PostgreSQL/Redis 集成验收 |
| 多实例部署 | **未实现/规划中** | 当前可单进程运行 | 依赖持久化、Redis、服务发现和无状态化改造 |

### 3.8 QA Business Demo

| 功能 | 状态 | 当前实现 | 主要限制/后续工作 |
|---|---|---|---|
| 统一问答入口 | **已实现** | `POST /v1/ask` | 仅演示业务，未做生产级鉴权/限流 |
| 本地 FAQ 匹配 | **已实现** | 静态 FAQ + 关键词匹配 | 生产应替换为业务数据库、搜索或向量库 |
| 业务 Prompt/Context 注入 | **已实现** | `PromptInput`、`ContextBlock` | Demo 数据为静态内容 |
| Tool 自动注册/绑定 | **已实现** | 启动时注册 3 个 HTTP Tool，并自动重试 | 生产注册应有身份认证、版本治理和幂等策略 |
| FAQ/订单/客服 Tools | **已实现** | 三个 HTTP Endpoint 可直接调用 | 订单和 FAQ 均为演示内存数据 |
| `use_tools` 模式 | **已实现** | 关闭本地预匹配并传递 Tool Policy/Guidance | 不是强制 tool_choice；是否调用由模型决定 |
| 真实 Function Calling E2E | **MVP/部分实现** | SDK、Schema、Loop 和 Mock Tool 测试已覆盖 | 依赖上游模型/网关支持标准 `tools` 和 `tool_calls` |
| Demo `.env`/超时配置 | **已实现** | 支持 dotenv、Runtime/Run 超时配置 | 仍需更清晰的生产配置校验 |

## 4. 当前已验证的测试

已通过：

```powershell
go fmt ./...
go test ./...
go vet ./...
```

已有测试重点覆盖：

- Prompt 合并为首条 system message；
- OpenAI SDK 请求映射和 Tool Schema；
- OpenAI Tool Call 响应解析；
- Mock Model + Mock Tool 的完整 Loop；
- MCP Streamable HTTP Server/Client 端到端调用、工具名映射和 Header/Run Context；
- Go Runtime MCP Client 与 JavaScript MCP Demo Server 的跨语言调用；
- JavaScript MCP Demo Server 的语法检查与健康检查；
- MCP 业务错误回写模型、SSE/stdio Transport 构造和 Runtime Tool Loop；
- stdio 中文 UTF-8 回归测试（Go 子进程与 JavaScript MCP `tools/list`），以及 HTTP JSON 非 UTF-8 请求拒绝测试；
- Tool 输出大小限制；
- 权限决策；
- Recovery 分类和退避；
- Session/Runtime 基础行为；
- QA Demo FAQ、Tool Endpoint 和 Tool Definition。

以下验证尚未完成：

- PostgreSQL/Redis 集成测试；
- 多实例并发和跨节点取消；
- 真实 OpenAI Compatible Provider 的稳定 Tool Calling E2E；
- gRPC Tool；MCP 已有 Streamable HTTP/SSE/stdio MVP，但尚未完成生产级扩展；
- 审批通过后的 Run 恢复；
- 真实 SSE 长连接和流式模型输出；
- OpenTelemetry/Prometheus 采集验收。

## 5. 推荐迭代顺序

### P0：生产基础闭环

1. 将 Run、Session、Message、Tool Registry、Binding、Approval、Event 落到 PostgreSQL。
2. 引入 Redis 分布式锁、取消广播和幂等去重。
3. 修正 `TIMEOUT` 与 `CANCELLED` 状态语义，补齐请求 ID、trace ID 和统一错误响应。
4. 接入 JWT/内部 IAM，不再信任调用方直接传入的 permissions。

### P1：Tool 与治理增强

1. 引入正式 JSON Schema 校验器，补齐 Input/Output Schema。
2. 实现 Tool RetryPolicy、幂等保护、熔断和服务发现。
3. 实现审批批准后的 Run 恢复。
4. 增加 `tool_choice`/强制工具策略，并补充真实模型兼容性测试。

### P2：协议与扩展能力

1. 增加 gRPC Tool Executor。
2. 完善 MCP Session Pool、OAuth、动态工具发现和 stdio 命令治理。
3. 引入可选进程内测试 Tool Executor，但默认仍建议业务 Tool 远程化。
4. 完善 Agent/Prompt/Tool 的版本管理和配置中心。

### P3：可观测性与规模化

1. OpenTelemetry Trace/Metric/Log 关联。
2. Prometheus 真实指标和成本统计。
3. 流式模型输出、实时 SSE、异步 Run/MQ。
4. 多实例部署、限流、配额和成本治理。

## 6. 维护规则

每次迭代至少更新：

- 本文档对应功能行的状态、代码位置和限制；
- 根目录 `README.md` 的使用说明；
- `TECHNICAL-DESIGN.md` 的架构/契约变化；
- `api/openapi.yaml` 的接口变化；
- 相关单元测试和集成测试；
- `docs/open-questions.md` 中已经关闭或新增的问题。

状态变更建议使用以下格式记录 Commit 或 PR：

```text
[status] Tool gRPC Executor: 未实现 -> MVP/部分实现
[status] Approval Resume: MVP/部分实现 -> 已实现
```


