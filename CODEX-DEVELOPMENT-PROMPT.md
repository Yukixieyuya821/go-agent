# 企业通用 Agent 基座开发 Prompt

## 1. 任务目标

你是一名资深 Go 后端和 Agent Runtime 工程师。请在当前工作区实现一个服务于企业多业务线的通用 Agent Foundation Service，技术栈为 **Go + Gin**。

这是一个中心服务，不是某个业务的超级 Agent。公共 Runtime 统一负责 Agent 的通用运行机制；业务线通过配置、Prompt、工具定义、策略和 Hook 注入业务差异。

当前不实现微信、飞书、钉钉、Telegram、Web UI、CLI 等接入渠道层。未来渠道层只需要调用本服务的 Run API。

## 2. 开始前必须做的事

1. 检查当前工作区，确认已有 `go.mod`、README、配置、测试和目录规范。
2. 阅读参考资料目录：

```text
D:\HTML5\wiz\learn-hermes-agent\docs\zh
```

重点阅读：

```text
s00-architecture-overview.md
s01-the-agent-loop.md
s02-tool-system.md
s03-session-store.md
s04-prompt-builder.md
s05-context-compression.md
s06-error-recovery.md
s07-memory-system.md
s09-permission-system.md
s11-configuration-system.md
s16-mcp.md
s22-hook-system.md
s24-plugin-architecture.md
```

3. 如果当前工作区没有合适的 Go 项目，再创建独立项目目录；不要破坏已有文件。
4. 先建立领域契约和最小可运行闭环，再增加高级能力。
5. 每个阶段完成后运行 `gofmt`、`go test ./...`、`go vet ./...`，并更新文档。

## 3. 必须吸收的架构思想

- 入口层与核心 Agent Loop 解耦。
- 内部完整 `messages` 与发送给模型的 `api_messages` 分离。
- Agent Loop 只负责：模型调用、工具调用、工具结果回写、继续循环或结束。
- 工具通过注册表发现和分发，添加工具不修改循环。
- Prompt 由多个层级组装，而不是单个硬编码字符串。
- 上下文压缩只压缩可压缩历史，任务目标和进度由独立 TaskState 保存。
- 错误先分类，再决定重试、压缩、故障转移、续写或终止。
- Session、Message、Run 持久化，支持回放和审计。
- 工具真正执行前必须经过权限和审批。
- 生命周期 Hook 不直接污染核心循环。
- Model、Memory、Context、Tool 都通过 Provider/接口可插拔。

Hermes 中的个人文件、CLI、本地 Terminal、渠道 Gateway 不要照搬。企业化改造为 PostgreSQL 多租户存储、业务工具远程调用、内部 Run API、统一治理能力。

## 4. 基座与业务边界

### 基座负责

```text
Agent Loop
LLM Provider 抽象和路由
Prompt 分层处理、版本、Hash、最终组装
Session / Message / Run 持久化
TaskState
上下文 Token 预算、裁剪、压缩
Tool Registry、绑定、Schema 校验、远程执行
工具超时、重试、熔断、幂等约束
模型错误分类、备用模型、续写
Memory Manager 和 Namespace 隔离
权限、风险、审批状态机
统一错误、审计、Trace、Metrics、Token、Cost
Agent / Prompt / Tool 版本关联
```

### 业务调用层负责

```text
选择 agent_id 和版本
传入用户请求、用户身份、租户和业务标识
注入业务 Prompt 和动态上下文
注册业务 Tool Definition
提供业务 HTTP/gRPC Tool Service
提供业务错误语义和恢复策略
提供 CompletionChecker
提供 OutputValidator
```

### 业务系统负责

```text
订单、客户、退款、合同、库存、工单等业务主数据
业务事务、业务数据库、业务工具服务实现
```

禁止把客服、销售、退款、财务等业务写成公共 Runtime 中的 `if/else`。

## 5. 技术约束

```text
Go
Gin
PostgreSQL
Redis
pgx 或 sqlc 风格显式 SQL
OpenAI 兼容 Chat Completions Provider
HTTP + JSON 外部 API
HTTP 工具调用，预留 gRPC
SSE 事件接口
OpenTelemetry、Prometheus、结构化日志
版本化 SQL migrations
```

Secret 只能来自环境变量、配置中心或密钥系统，不得写入代码、Prompt、普通日志或数据库明文。

## 6. 核心领域契约

在 `pkg/contracts` 中定义稳定对外契约，在 `internal` 中实现。

至少包含：

```go
type RunRequest struct {
    TenantID       string
    BusinessID     string
    ApplicationID  string
    AgentID        string
    AgentVersion   string
    SessionID      string
    UserID         string
    OperatorID     string
    Input          string
    Prompt         *PromptInput
    Context        []ContextBlock
    Permissions    []string
    ToolPolicy     *ToolPolicy
    MemoryPolicy   *MemoryPolicy
    RunOptions     *RunOptions
    IdempotencyKey string
    Metadata       map[string]any
}

type RunResult struct {
    RunID           string
    SessionID       string
    Status          RunStatus
    FinalText       string
    StructuredData  map[string]any
    PendingApproval *ApprovalRequest
    TaskState       TaskState
    Usage           Usage
    Error           *AgentError
}
```

还要定义：

```text
Message
ToolCall
ToolResult
AgentDefinition
PromptInput
PromptLayer
ContextBlock
TaskState
MemoryRecord
ToolDefinition
ApprovalRequest
AgentError
RecoveryDecision
RunEvent
Usage
```

### ToolDefinition 至少包含

```text
name、version、description、endpoint、protocol
input_schema、output_schema
permission、risk_level、idempotency
timeout_ms、retry_policy、max_output_bytes
audit_required、approval_required、enabled
```

### TaskState 至少包含

```text
goal
todos
completed_steps
pending_steps
key_facts
constraints
approval_state
extensions
```

### AgentError 至少包含

```text
code、category、message、user_message
retryable、retry_after
should_compress、should_fallback、requires_approval
details
```

## 7. 核心接口

```go
type AgentRuntime interface {
    Run(context.Context, RunRequest) (*RunResult, error)
    Cancel(context.Context, string) error
    GetRun(context.Context, string) (*Run, error)
}

type ModelProvider interface {
    Chat(context.Context, ChatRequest) (*ChatResponse, error)
    Stream(context.Context, ChatRequest) (<-chan ChatEvent, error)
    CountTokens(context.Context, TokenCountRequest) (int, error)
    Health(context.Context) error
}

type PromptBuilder interface {
    Build(context.Context, PromptBuildInput) (*BuiltPrompt, error)
}

type ContextEngine interface {
    Estimate(context.Context, []Message, *BuiltPrompt) (TokenUsage, error)
    Compress(context.Context, CompressionInput) (*CompressionResult, error)
}

type ToolRegistry interface {
    Register(context.Context, ToolDefinition) error
    Get(context.Context, string, string) (*ToolDefinition, error)
    ListForAgent(context.Context, string, string) ([]ToolDefinition, error)
}

type ToolExecutor interface {
    Execute(context.Context, ToolCall, ToolDefinition, RunContext) (*ToolResult, error)
}

type MemoryManager interface {
    Search(context.Context, MemorySearchRequest) ([]MemoryRecord, error)
    Save(context.Context, MemorySaveRequest) error
    Update(context.Context, MemoryUpdateRequest) error
    Delete(context.Context, MemoryDeleteRequest) error
}

type CompletionChecker interface {
    Check(context.Context, *RunState, *ModelResponse) CompletionDecision
}

type OutputValidator interface {
    Validate(context.Context, *AgentOutput) error
}
```

## 8. Agent Loop 要求

执行流程：

```text
加载 AgentDefinition
获取或创建 Session
获得 Session 锁
加载 messages、TaskState、Memory 快照
构建 Prompt
预估 Token，必要时压缩
调用模型
先持久化 assistant 消息
无 tool_calls：完成判断、输出校验、保存结果
有 tool_calls：权限/Schema/风险/审批检查
执行远程工具
持久化 tool result
更新 TaskState
触发 Hook
检查预算和完成条件
继续下一轮或结束
释放锁
```

必须保证：

- assistant tool_calls 在执行工具前已经保存。
- 每个 tool result 带正确的 `tool_call_id`。
- 工具失败不能破坏消息链。
- Context 取消要传播到模型和工具。
- 同一 Session 的并发请求不能覆盖彼此历史。
- 所有循环有最大迭代、最大时长、最大工具调用等预算。
- Run 状态有明确状态机：`PENDING/RUNNING/WAITING_APPROVAL/PAUSED/COMPLETED/FAILED/CANCELLED/BUDGET_EXCEEDED`。

## 9. Prompt Pipeline 要求

实现以下层级：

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

固定优先级：

```text
平台安全策略 > Runtime 约束 > Agent 指令 > 业务指令 > 业务数据 > 用户/外部不可信内容
```

每个层记录：

```text
layer_name、source、version、trust_level
content_length、included_or_truncated
```

必须支持：长度限制、脱敏接口、untrusted 边界、Prompt Hash、Prompt Version、可选 Snapshot、Token 统计。业务 Prompt 只是输入，基座负责最终 API Prompt。

## 10. Context Engine 要求

采用三层策略：

```text
1. 先裁剪旧 tool output
2. 保护头部和尾部，按完整 assistant/tool 边界切分
3. 使用辅助模型总结中间消息
```

必须满足：

- TaskState 不被压缩。
- 不产生孤儿 tool_call。
- 摘要保留 Goal、Progress、Key Decisions、Next Steps。
- 支持业务声明需要保留的关键字段。
- 压缩模型与主模型解耦。
- 压缩失败不能无限重试。

## 11. Tool System 要求

平台内置工具可在 Go 中注册；业务工具默认使用远程 HTTP 服务，预留 gRPC。

执行链必须是：

```text
存在性校验
Agent 绑定校验
租户/业务校验
调用方权限
Input JSON Schema
风险判断
审批判断
超时
幂等性和重试
远程调用
Output Schema
结果大小限制
脱敏
审计
写回消息
```

只读工具可有限并行和安全重试；写工具默认串行；非幂等工具默认不自动重试；高风险工具支持审批。

## 12. Error Recovery 要求

错误分类和恢复动作分离。至少支持：

```text
429/rate_limit        → 指数退避 + 抖动
500/502/503           → 有限重试
网络超时               → 有限重试
context_overflow      → 压缩后重试
finish_reason=length  → 有限续写
401/403               → 凭据或备用 Provider，不能盲目重试
404 model_not_found   → 备用模型
Tool 5xx              → 按幂等策略决定
参数错误               → 不重试
权限错误               → 终止或业务策略
业务拒绝               → 业务策略
取消                   → 立即结束
预算超限               → 终止
```

每条恢复路径有独立预算。

## 13. HTTP API

实现最小 API：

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

当前不实现渠道适配器，但 Run API 必须可供未来渠道调用。

## 14. 数据库要求

至少包含：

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

所有涉及业务的表带 `tenant_id`、`business_id`。消息采用增量记录。对 session_id、run_id、tenant_id、agent_id 建索引。预留全文检索和对象存储引用能力。

## 15. 推荐目录

```text
cmd/server/main.go
internal/http/
internal/runtime/
internal/prompt/
internal/contextx/
internal/tool/
internal/model/
internal/session/
internal/memory/
internal/recovery/
internal/permission/
internal/approval/
internal/hook/
internal/config/
internal/observability/
pkg/contracts/
migrations/
configs/
api/openapi.yaml
docs/
Dockerfile
docker-compose.yml
go.mod
README.md
```

## 16. 实现阶段

### Phase 0：骨架与契约

Go module、Gin、配置、健康检查、统一错误、核心 contracts、OpenAPI、迁移框架。

### Phase 1：Session/Run/Message

Session CRUD、消息增量存储、Run 状态机、Redis Lock 接口、基础 Run API。

### Phase 2：Model + 最小 Loop

OpenAI Compatible Provider、Mock Model、ToolCall/ToolResult 回写、取消和预算。

### Phase 3：Prompt Pipeline

Prompt 层、Agent Prompt 版本、业务 Prompt 注入、TaskState、Hash、Token 统计。

### Phase 4：Tool System

Registry、Agent Binding、JSON Schema、HTTP Executor、超时/重试/结果限制。

### Phase 5：Context + Recovery

预检、工具结果裁剪、边界对齐、辅助模型摘要、错误分类、故障转移、续写。

### Phase 6：Memory + Governance

Memory Namespace、权限、审批、审计、OpenTelemetry、Metrics、Usage/Cost。

## 17. 测试要求

单元测试覆盖：

```text
Prompt 层级和优先级
Prompt 截断和脱敏
TaskState
Context 边界对齐
Tool Schema
Retry Backoff
Error Classifier
Run 状态迁移
Memory Namespace
权限决策
```

集成测试覆盖：

```text
PostgreSQL Repository
Redis Lock/取消
Mock Model
Mock Tool HTTP Server
完整 Agent Loop
工具重试
上下文压缩
审批暂停和恢复
```

必须测试：429、模型超时、上下文过长、length 续写、工具 500、工具超时、非法 JSON、超大结果、非幂等失败、权限不足、审批超时、客户端取消、预算超限、Session 并发。

## 18. 完成标准

1. `go test ./...` 和 `go vet ./...` 通过。
2. Docker Compose 可以启动 PostgreSQL 和 Redis。
3. Mock Model + Mock Tool 跑通完整 Loop。
4. 每个 Run 可查询、可追踪、可取消。
5. 所有调用关联 tenant/business/agent/session/run/trace。
6. 工具必须经过权限和 Schema 校验。
7. Context 压缩不会产生孤儿 tool_call。
8. 业务 Prompt 不能覆盖平台安全 Prompt。
9. Session 和记忆按租户、业务、Agent 隔离。
10. 没有具体业务硬编码。
11. README、OpenAPI、配置、迁移和测试说明齐全。

## 19. Codex 最终输出

最终答复必须说明：

```text
修改了哪些文件
如何启动
如何运行测试
当前实现的能力
暂未实现的能力
关键架构取舍
已知风险和后续计划
```

遇到非关键歧义时，按本文件采用通用、可治理、可扩展的默认方案，并将问题记录到 `docs/open-questions.md`，不要因为非关键问题阻塞开发。
