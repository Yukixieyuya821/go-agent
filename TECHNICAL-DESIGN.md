# 企业通用 Agent 基座技术方案

## 1. 项目定位

本项目是一个服务于企业多个业务线的中心 Agent Runtime，不是某个业务的超级 Agent。

```text
公共基座：统一执行机制、可靠性、安全、存储、审计和治理
业务调用层：注入业务 Prompt、动态上下文、工具、权限和业务规则
业务系统：持有订单、客户、退款、合同、库存等业务主数据
渠道层：未来独立接入，不进入当前基座
```

实现技术：Go + Gin。参考架构资料位于：

```text
D:\HTML5\wiz\learn-hermes-agent\docs\zh
```

重点吸收 Agent Loop、Tool Registry、Session Store、Prompt Builder、Context Compression、Error Recovery、Memory、Permission、Hook 和 Plugin 的设计思想，并进行企业化改造。

## 2. 目标和非目标

### 2.1 目标

基座统一提供：

```text
Agent Loop
模型 Provider 抽象和故障转移
Prompt 分层、版本、Hash 和最终组装
Session / Message / Run 持久化
TaskState 任务状态
上下文 Token 预算和压缩
Tool Registry、Agent Tool Binding、远程工具执行
工具权限、风险、审批、超时、重试和熔断
Memory Manager 和多租户 Namespace
统一错误模型
审计、Trace、Metrics、Usage/Cost
```

### 2.2 非目标

当前不实现：

```text
微信/飞书/钉钉/Telegram 等渠道
Web UI、CLI
本地 Terminal、Docker/SSH 执行环境
Subagent、Skill 自生成、Background Review
自动长期记忆抽取
RL/Trajectory
完整 MCP 生态（当前仅实现 MCP Tool Call MVP）
业务主数据模型
```

## 3. 总体架构

```text
┌──────────────────────────────────────┐
│ 业务调用层                           │
│ 客服/销售/财务/售后/运营服务          │
│ 注入 RunRequest、业务 Prompt、上下文  │
│ 注册 Tool Definition、权限和策略      │
└───────────────────┬──────────────────┘
                    │ HTTP / SDK
                    ▼
┌──────────────────────────────────────┐
│ Go + Gin Agent Runtime API            │
│ Run / Session / Tool / Approval        │
│ Cancel / Events / Health / Metrics    │
└───────────────────┬──────────────────┘
                    ▼
┌──────────────────────────────────────┐
│ Runtime Core                          │
│ Agent Loop / Prompt / Context         │
│ TaskState / Tool Orchestrator         │
│ Recovery / Completion / Output Check  │
└────────────┬───────────┬─────────────┘
             ▼           ▼
      Model Provider   Governance
      Session/Memory  Permission/Audit
             │           │
             └─────┬─────┘
                   ▼
┌──────────────────────────────────────┐
│ PostgreSQL / Redis / Object Storage   │
│ LLM Providers / Remote Tool Services  │
└──────────────────────────────────────┘
```

建议第一阶段使用“模块化单体 + 清晰接口”，不要一开始拆成多个微服务。中心 Runtime 稳定后，再根据吞吐和团队边界拆分 Control Plane、Run Worker、Tool Gateway 等服务。

## 4. 核心职责边界

### 4.1 基座负责

```text
Agent Loop
LLM Provider 调用
Prompt 模板、层级、版本、Hash、缓存、最终组装
Session、Message、Run、TaskState 持久化
上下文预算、裁剪、压缩和消息边界保护
Tool 注册、绑定、Schema、权限、远程执行
工具超时、重试、熔断、幂等和结果限制
错误分类、退避、续写、备用模型
Memory 读写和 Namespace 隔离
审批状态机
统一审计、Trace、Metrics、Token、Cost
```

### 4.2 业务调用层负责

```text
选择 agent_id 和版本
提供 tenant/business/application/user 身份
注入请求级业务 Prompt 和动态上下文
注册业务远程工具
传入调用方权限
提供业务错误含义和恢复策略
提供 CompletionChecker 和 OutputValidator
```

### 4.3 业务数据库负责

订单、客户、退款、合同、库存、工单等主数据仍由业务系统存储。基座通过工具访问业务数据，不取代业务数据库。

## 5. 一次 Run 的生命周期

```text
POST /v1/runs
  ↓
请求鉴权和租户/业务校验
  ↓
加载 AgentDefinition 和版本
  ↓
创建或加载 Session
  ↓
获取 Session 分布式锁
  ↓
加载 Message、TaskState、Memory 快照
  ↓
构建 Prompt
  ↓
估算 Token，必要时预压缩
  ↓
调用模型
  ↓
持久化 assistant message
  ├─ 无 tool_calls：CompletionChecker → OutputValidator → 完成
  └─ 有 tool_calls：权限 → Schema → 风险/审批 → 执行工具
                       ↓
                  持久化 tool result
                       ↓
                  更新 TaskState
                       ↓
                  检查预算，继续下一轮
  ↓
持久化 Run、Usage、审计和事件
  ↓
释放 Session 锁
  ↓
返回 RunResult
```

Run 状态：

```text
PENDING → RUNNING
RUNNING → WAITING_APPROVAL → RUNNING
RUNNING → PAUSED → RUNNING
RUNNING → COMPLETED / FAILED / CANCELLED / BUDGET_EXCEEDED
```

## 6. 核心数据模型

### 6.1 AgentDefinition

```text
agent_id
version
name
description
model_policy
prompt_policy
context_policy
memory_policy
tool_policy
permission_policy
recovery_policy
output_schema
enabled
```

### 6.2 Message

内部消息是完整账本，发送给模型时转换成清洗后的 `api_messages`。必须支持：

```text
user / assistant / tool / internal
assistant tool_calls
tool_call_id
tool_name
tool arguments / result
provider / model
input/output token usage
metadata
```

assistant 的 tool_calls 必须在工具执行前持久化；每个 tool result 必须关联原始 tool_call_id。

### 6.3 Session

```text
session_id
tenant_id
business_id
agent_id
agent_version
user_id
status
parent_session_id
current_run_id
metadata
revision
created_at / updated_at
```

### 6.4 Run

```text
run_id
session_id
tenant_id
business_id
agent_id
agent_version
status
input
final_output
current_iteration
model_calls
tool_calls
prompt_version
prompt_hash
token_usage
cost
error_code
started_at / completed_at
```

### 6.5 TaskState

```json
{
  "goal": "当前任务目标",
  "todos": [],
  "completed_steps": [],
  "pending_steps": [],
  "key_facts": {},
  "constraints": [],
  "approval_state": "none",
  "extensions": {}
}
```

TaskState 是当前任务的事实状态，不是长期记忆，不应依赖摘要保存。

### 6.6 MemoryRecord

```text
id
tenant_id
business_id
agent_id
user_id
namespace
kind
content
structured_data
source
confidence
visibility
expires_at
created_at / updated_at
```

默认 Namespace：

```text
tenant_id/business_id/agent_id/user_id
```

跨业务共享必须显式授权。

## 7. Prompt 设计

### 7.1 存储边界

基座存储并版本化：

```text
平台安全 Prompt
Runtime 行为契约
Agent 级 Prompt
Prompt 模板和版本
Prompt Hash
```

业务调用层每次注入：

```text
请求级业务指令
当前业务上下文
临时业务规则
用户输入
```

业务 Prompt 只是输入，不能直接替代基座最终 Prompt。

### 7.2 Prompt 层级

```text
platform_guardrails
runtime_contract
agent_instruction
business_instructions
business_context
memory_context
task_state
tool_guidance
runtime_metadata
```

优先级：

```text
平台安全策略 > Runtime 约束 > Agent 指令 > 业务指令 > 业务数据 > 用户/外部不可信内容
```

每个 Prompt Block 需要标记：

```text
source
version
trust_level
max_length
sensitive
```

Trust Level 建议：

```text
system
business
verified_data
retrieved
untrusted
```

### 7.3 有效 Prompt 保存

默认只保存：

```text
prompt_version
prompt_hash
层级元数据
Token 统计
```

审计模式下才保存完整有效 Prompt，并要求加密、脱敏、访问控制和保留期限。普通日志禁止打印完整 Prompt。

## 8. Context Engine

采用三层压缩策略：

```text
1. 裁剪较旧工具结果
2. 保护消息头尾，按 assistant/tool 完整边界切分
3. 使用辅助模型总结中间消息
```

必须保护：

```text
TaskState
当前 Goal
已完成步骤
未完成步骤
关键业务事实
当前约束
最新工具结果
```

摘要至少包含：

```text
Goal
Progress
Key Decisions
Files/Resources Modified
Next Steps
```

不能留下孤儿 tool_call。压缩失败要明确失败或终止，不得无限压缩。

## 9. Tool System

业务工具通过 HTTP、MCP 或未来的 gRPC 远程接入，中心服务注册工具定义，不接收任意业务函数注入。MCP 由 Runtime 使用官方 Go SDK 作为 Client 调用。

### 9.1 Tool Definition

```json
{
  "name": "query_order",
  "version": "v1",
  "description": "查询订单",
  "protocol": "http",
  "endpoint": "http://order-service/internal/tools/query-order",
  "input_schema": {},
  "output_schema": {},
  "permission": "order.read",
  "risk_level": "low",
  "idempotency": "read_only",
  "timeout_ms": 3000,
  "retry_policy": "safe_retry",
  "max_output_bytes": 32768,
  "audit_required": true,
  "approval_required": false,
  "enabled": true
}
```

### 9.1.1 MCP Tool Definition

```json
{
  "name": "mcp_faq_search",
  "version": "v1",
  "protocol": "mcp",
  "endpoint": "http://mcp-server/mcp",
  "mcp": {
    "transport": "streamable_http",
    "tool_name": "faq_search",
    "headers": {"Authorization": "Bearer example"}
  }
}
```

`name` 是模型看到的基座 Tool 名称，`mcp.tool_name` 是远程 MCP Server 的真实工具名。当前每次 MCP Tool Call 都会建立并关闭一个 MCP Session，以降低共享连接的并发复杂度；后续可增加 Session Pool。Streamable HTTP/SSE 会注入 `X-Tenant-ID`、`X-Business-ID`、`X-Run-ID` 和 `X-Idempotency-Key`，且 Runtime 上下文覆盖注册配置中的同名值。stdio 使用 `exec.CommandContext`，不经过 shell。

stdio 的 stdin/stdout 是 UTF-8 newline-delimited JSON-RPC 协议通道，子进程不得在 stdout 打印日志。Runtime 将 stderr 单独转发用于诊断，并为 Python 子进程补充 `PYTHONUTF8=1`、`PYTHONIOENCODING=utf-8` 默认值；显式 `mcp.env` 优先。Java/原生 MCP Server 仍需自行配置 UTF-8 stdout。Runtime 的 `GET /v1/tools` 是本地 Tool Registry 列表，不等同于 MCP `tools/list`，当前也不会因为读取该接口而启动 stdio 子进程。HTTP JSON 入口会在解码前验证 UTF-8，防止 Go JSON Decoder 将 GBK/CP936 非法字节静默替换为 `U+FFFD` 后写入注册表。

### 9.2 执行链

```text
工具存在性
Agent 绑定
租户/业务允许
调用方权限
Input JSON Schema
风险评估
审批判断
超时控制
幂等和重试策略
远程调用
Output Schema
结果大小限制
敏感数据脱敏
审计
写回 tool message
```

只读工具允许有限并行；写操作默认串行；非幂等工具默认不自动重试；高风险工具支持审批。

## 10. Error Recovery

错误分类必须和恢复动作分离。

```text
429/rate_limit        → 指数退避 + 抖动
500/502/503           → 有限重试
网络超时               → 有限重试
context_overflow      → 压缩后重试
finish_reason=length  → 有限续写
401/403               → Provider/凭据故障转移
404 model_not_found   → 备用模型
Tool 5xx              → 按幂等策略决定
参数错误               → 不重试
权限错误               → 终止或业务策略
业务拒绝               → 业务策略
取消                   → 立即结束
预算超限               → 终止
```

每条恢复路径使用独立预算：模型重试、工具重试、续写次数、Fallback 次数分别计数。

## 11. Permission 和 Approval

工具真正执行前至少检查：

```text
Agent 是否绑定
Tenant/Business 是否允许
Application 是否允许
User 是否拥有权限
参数是否在数据范围内
风险等级
是否需要审批
```

审批状态机：

```text
ToolCall → Risk Check → No Approval → Execute
                      → Approval Required → WAITING_APPROVAL
                                                ↓
                                   APPROVED / REJECTED / TIMEOUT
                                                ↓
                                   Resume 或返回结果
```

审批恢复必须沿用原始 tool_call_id 和幂等键。

## 12. 存储设计

### PostgreSQL

```text
agent_definitions
agent_versions
prompt_templates
prompt_versions
tool_definitions
agent_tool_bindings
sessions
messages
runs
task_states
memory_records
approval_requests
audit_records
usage_records
```

所有相关表带 `tenant_id`；业务相关表带 `business_id`。消息采用增量记录。对 tenant_id、business_id、agent_id、session_id、run_id 建索引。

### Redis

```text
Session 分布式锁
Run 取消信号
幂等键
限流计数
Prompt 缓存
Provider 熔断状态
短期状态
```

### Object Storage

预留保存：

```text
超大 Tool Result
完整 Prompt Snapshot
大上下文附件
运行轨迹归档
评测数据
```

## 13. API 设计

```http
POST /v1/runs
GET  /v1/runs/:run_id
POST /v1/runs/:run_id/cancel
GET  /v1/runs/:run_id/events

POST /v1/sessions
GET  /v1/sessions/:session_id
POST /v1/sessions/:session_id/reset
GET  /v1/sessions/:session_id/messages

POST   /v1/tools/register
GET    /v1/tools
GET    /v1/tools/:tool_id
PUT    /v1/tools/:tool_id
DELETE /v1/tools/:tool_id
POST   /v1/agents/:agent_id/tools
DELETE /v1/agents/:agent_id/tools/:tool_id

GET  /v1/approvals/:approval_id
POST /v1/approvals/:approval_id/approve
POST /v1/approvals/:approval_id/reject

GET /healthz
GET /readyz
GET /metrics
```

第一版建议同步 Run + 基础 SSE 事件，后续再扩展异步 Run 和 MQ。

## 14. Go 项目结构

```text
cmd/server/main.go
internal/http/{router.go,handlers,middleware}
internal/runtime
internal/prompt
internal/contextx
internal/tool
internal/model
internal/session
internal/memory
internal/recovery
internal/permission
internal/approval
internal/hook
internal/config
internal/observability
pkg/contracts
migrations
configs
api/openapi.yaml
docs
Dockerfile
docker-compose.yml
go.mod
README.md
```

按领域组织代码，避免把所有内容机械拆成 controller/service/dao。

## 15. 配置和可观测性

配置与 Secret 分离：

```yaml
server:
  http_addr: ":8080"
runtime:
  default_max_iterations: 20
  default_max_duration: 180s
  default_max_tool_calls: 30
context:
  compression_enabled: true
  compression_threshold: 0.70
  protect_recent_tokens: 12000
recovery:
  max_model_retries: 3
  max_tool_retries: 2
  max_continuations: 3
observability:
  tracing_enabled: true
  save_prompt_snapshot: false
```

所有请求关联：

```text
request_id
trace_id
tenant_id
business_id
application_id
agent_id
agent_version
session_id
run_id
```

关键 Span：

```text
agent.run
session.load
prompt.build
context.compress
model.chat
tool.authorize
tool.execute
memory.search
approval.create
run.persist
```

## 16. 分阶段实施

### Phase 0：骨架和契约

Go module、Gin、配置、健康检查、统一错误、contracts、OpenAPI、迁移框架。

### Phase 1：Session/Run/Message

Session CRUD、消息增量存储、Run 状态机、Redis Lock 接口。

### Phase 2：Model + Agent Loop

OpenAI Compatible Provider、Mock Model、ToolCall/ToolResult 回写、取消、预算。

### Phase 3：Prompt Pipeline

Prompt 层、Agent Prompt 版本、业务 Prompt 注入、TaskState、Hash、Token 统计。

### Phase 4：Tool System

Registry、Binding、JSON Schema、HTTP Executor、超时/重试/结果限制。

### Phase 5：Context + Recovery

预检、裁剪、边界对齐、辅助摘要、错误分类、故障转移、续写。

### Phase 6：Memory + Governance

Memory Namespace、权限、审批、审计、OpenTelemetry、Metrics、Usage/Cost。

## 17. 测试和验收

单元测试：

```text
Prompt 层级/优先级/截断/脱敏
TaskState 更新和渲染
Context 边界对齐
Tool Schema
Retry Backoff
Error Classifier
Run 状态迁移
Memory Namespace
权限决策
```

集成测试：

```text
PostgreSQL Repository
Redis Lock/取消
Mock Model
Mock Tool HTTP Server
完整 Agent Loop
工具重试
上下文压缩
审批暂停和恢复
Session 并发
```

完成标准：

1. `go test ./...` 和 `go vet ./...` 通过。
2. Docker Compose 可启动 PostgreSQL 和 Redis。
3. Mock Model + Mock Tool 跑通完整 Agent Loop。
4. Run 可查询、可追踪、可取消。
5. 工具必须经过权限和 Schema 校验。
6. Context 压缩不会产生孤儿 tool_call。
7. 业务 Prompt 不能覆盖平台安全 Prompt。
8. Session 和记忆按租户、业务、Agent 隔离。
9. 没有具体业务硬编码。
10. README、OpenAPI、配置、迁移和测试说明齐全。

## 18. 风险与原则

| 风险 | 应对 |
|---|---|
| 公共 Runtime 被业务逻辑污染 | 配置、策略、Checker、Hook，禁止业务 if/else |
| 业务函数拖垮中心进程 | 业务工具远程化 |
| 工具重复执行 | 幂等键和非幂等工具禁用自动重试 |
| 压缩破坏消息链 | assistant/tool 边界压缩并测试 |
| Prompt Injection | Trust Level 和分层 Prompt |
| 跨业务记忆泄露 | Namespace 和权限过滤 |
| Session 写乱 | Redis 锁 + DB revision |
| 无限循环 | 多级预算 |
| Provider 故障 | 分类器和备用模型 |
| 敏感 Prompt 泄露 | Hash 默认，Snapshot 加密和访问控制 |

## 19. 开放问题默认决策

以下问题不阻塞 MVP，先采用默认值并记录在 `docs/open-questions.md`：

```text
IAM：JWT/内部 Token
工具协议：HTTP，预留 gRPC
模型：OpenAI Compatible
存储：PostgreSQL + Redis
审批：Approval API，渠道层未来展示
记忆：显式 Memory API，暂不自动抽取
运行：同步 Run + 基础 SSE
```

## 20. 实现状态基线

本设计文档描述目标架构；当前代码实现状态以 `docs/implementation-status.md` 为准。该状态文档区分“已实现”“MVP/部分实现”和“未实现/规划中”，并记录对应代码能力、限制、测试覆盖和迭代顺序。

当前 Tool 协议基线：

- 已实现：HTTP/JSON Tool，通过 `internal/tool.Executor` 执行同步 HTTP POST。
- MVP/部分实现：MCP Tool，通过官方 `github.com/modelcontextprotocol/go-sdk` 支持 Streamable HTTP、Legacy SSE、stdio 和 `tools/call`。
- 已实现 Demo：`demo/mcp-server` 使用官方 JavaScript MCP SDK v2 提供 Streamable HTTP Server，并暴露 `faq_search`、`order_lookup`。
- 未实现/规划中：gRPC、WebSocket/SSE Tool（非 MCP）、通用进程内函数 Tool；MCP Session Pool、OAuth、动态 `tools/list` 导入和生产级注册治理。

当前持久化与治理基线：

- 已实现或 MVP：进程内 Run/Session/Message/Tool Registry/Approval、基础权限策略、Prompt Hash、模型重试。
- 尚未完成：PostgreSQL/Redis Repository、跨节点锁与取消、JWT/IAM、完整 JSON Schema、Tool 熔断/重试、审批恢复、真实流式和异步执行、OpenTelemetry/Prometheus。

后续迭代修改功能时，应同步维护：

```text
docs/implementation-status.md
README.md
TECHNICAL-DESIGN.md
api/openapi.yaml
相关测试
```

## 20. 结论

```text
基座统一执行机制
业务注入业务差异
工具通过标准协议接入
业务主数据由业务系统持有
渠道层未来独立接入
```

第一版的关键不是功能最多，而是确保契约稳定、Loop 正确、Tool Call 链正确、Session 安全、Prompt 分层安全、上下文压缩合法、错误恢复有限可解释、租户和业务隔离可靠。

