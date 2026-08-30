# Agent Foundation Service

企业通用 Agent Runtime 的模块化单体 MVP，使用 Go + Gin，面向多租户、多业务线场景。业务系统通过 Run API 注入 Prompt、上下文、权限和远程 HTTP 工具，基座负责统一 Loop、Prompt、Session、Tool、审批和治理契约。

## 功能状态与迭代记录

完整的已实现、部分实现和暂未实现功能矩阵见：

- `docs/implementation-status.md`：功能状态基线、限制、测试覆盖和推荐迭代顺序。
- `docs/open-questions.md`：开放问题与 MVP 默认决策。

当前基座已实现的主要闭环包括：同步 Run、Session/Message 内存存储、分层 Prompt、Mock/OpenAI Compatible Provider、标准 Function Calling Tool Call 解析、HTTP/JSON 与 MCP Tool 执行、权限/策略检查、基础审批状态机、上下文压缩和基础 SSE 事件快照。

当前明确未完成的生产能力包括：PostgreSQL/Redis 持久化与分布式控制、JWT/IAM、完整 JSON Schema 校验、gRPC Tool Executor、Tool 重试/熔断、审批恢复、真实流式输出、异步 Run/MQ、OpenTelemetry 和 Prometheus 真实指标。MCP 当前是 MVP：支持官方 SDK 的 Streamable HTTP、Legacy SSE 和 stdio 调用，但尚未实现 Session Pool、OAuth、动态工具发现和生产级注册治理。

## 当前实现

- `pkg/contracts`：Run、Session、Message、TaskState、Prompt、Tool、Approval、Usage 等稳定契约。
- Agent Loop：模型调用、assistant tool-call 持久化、HTTP/MCP 工具执行、tool result 回写、预算、取消、审批暂停。
- Prompt Pipeline：平台安全层、Runtime 约束、Agent/业务层、上下文和 TaskState，Hash 与 token 估算。
- Model：Mock Provider 与基于官方 `github.com/openai/openai-go/v3` SDK 的 OpenAI Compatible Chat Completions Provider。
- Tool Registry：注册、查询、绑定接口；支持 HTTP 和 MCP（Streamable HTTP、SSE、stdio）定义；权限/策略、风险审批、参数 JSON 解析、超时、结果大小限制、幂等键。
- Recovery：模型错误分类、有限指数退避重试、fallback/compress 决策模型。
- Context：保留 system/user/近期消息，压缩历史并避免孤儿 tool result。
- Approval：PENDING/APPROVED/REJECTED/EXPIRED 状态机。
- HTTP：Run、Session、Tool、Approval、Health、Ready、Metrics 和 SSE events API。
- `migrations/001_initial.sql`：覆盖设计要求的 PostgreSQL 表与索引。

## 启动

当前环境如果安装了 Go 1.25+：

```powershell
go mod tidy
go run ./cmd/server
```

默认监听 `:8080`，Gin 默认使用 `release` mode。模型未配置时使用 Mock Provider；配置真实 OpenAI 或 OpenAI Compatible 服务：

项目会自动读取启动目录下的 `.env` 文件，也可以通过 `ENV_FILE` 指定文件。已经存在的系统环境变量优先级高于 `.env`：

```powershell
Copy-Item .env.example .env
```

配置示例：

```dotenv
GIN_MODE=release
MODEL_BASE_URL=https://api.openai.com/v1
MODEL_API_KEY=sk-...
MODEL_NAME=gpt-4o-mini
MODEL_TIMEOUT_SECONDS=60
```

OpenAI Compatible 服务仍可使用相同配置方式，例如 `MODEL_BASE_URL=http://localhost:8000/v1`。开发调试时可通过 `$env:GIN_MODE = "debug"` 临时切换 Gin mode。

```powershell
$env:MODEL_BASE_URL = "http://localhost:8000/v1"
$env:MODEL_API_KEY = "..."
$env:MODEL_NAME = "your-model"
go run ./cmd/server
```

示例请求：

```powershell
Invoke-RestMethod -Method Post http://localhost:8080/v1/runs -ContentType 'application/json' -Body (@{
  tenant_id='tenant-a'; business_id='sales'; agent_id='default'; user_id='u-1'; input='请总结当前请求'
} | ConvertTo-Json)
```

## Tool 接入方式

业务侧通过两步接入工具：

1. 调用 `POST /v1/tools/register` 注册 Tool Definition，提供名称、描述、输入 JSON Schema、权限、风险等级和业务 HTTP Endpoint。
2. 调用 `POST /v1/agents/:agent_id/tools` 将工具绑定到 Agent。

Run 执行时，Runtime 只会把当前 Agent 已绑定且启用的工具 Schema 传给模型；如果模型返回 `tool_calls`，Runtime 会执行权限检查、策略检查和必要的审批，然后通过 HTTP POST 调用业务 Endpoint，把工具结果写回消息链并继续请求模型。

工具的业务数据和实现应当保留在业务服务中，公共 Runtime 不应写入订单、退款等业务 `if/else`。本项目的 FAQ Demo 提供了三个可直接测试的工具，详见下文。

## MCP Tool 接入

MCP Tool 的 Runtime Client 使用官方 `github.com/modelcontextprotocol/go-sdk`。模型返回 Tool Call 后，Runtime 连接 MCP Server、执行 `tools/call`，再将标准化的 MCP `CallToolResult` 写回模型消息链。基座 Tool 名称与 MCP Server 真实工具名可以通过 `mcp.tool_name` 映射。项目同时提供基于官方 JavaScript SDK v2（`@modelcontextprotocol/server`、`@modelcontextprotocol/node`）实现的 Streamable HTTP/stdio Demo Server。

支持的注册配置：

- `streamable_http`（默认）：`endpoint` 指向 MCP Streamable HTTP 地址；
- `sse`：兼容旧版 MCP SSE 地址；
- `stdio`：通过 `mcp.command`、`mcp.args` 启动已注册的 MCP 子进程。

完整可运行示例见 `demo/mcp-server/README.md`，其中记录了 JavaScript MCP Server 内部 `registerTool`、Runtime Tool Registry 注册、Agent 绑定，以及 Windows UTF-8 curl 的完整步骤。Demo Server 需要 Node.js 20+，在 `demo/mcp-server` 下执行 `npm ci`；`npm start` 启动 Streamable HTTP Server，stdio 则由 Runtime 按注册配置执行 `node src/stdio-server.js`。注意：stdio 会启动本机子进程，生产环境必须对 Tool 注册/更新接口做 IAM 和命令白名单治理。

MCP stdio 的 stdin/stdout 协议固定使用 UTF-8 JSON，stdout 不得混入日志。Runtime 会为 Python 子进程默认设置 `PYTHONUTF8=1`、`PYTHONIOENCODING=utf-8`，并把子进程 stderr 转发到 Runtime stderr。`GET /v1/tools` 只读取 Runtime 注册表，不会调用 MCP `tools/list`；工具中文若在该接口中乱码，应首先检查注册请求编码。Runtime 的 JSON API 现在会拒绝非 UTF-8 请求体，Windows 环境建议使用 `Invoke-RestMethod` 配合 `[Text.Encoding]::UTF8.GetBytes(...)` 发送中文 JSON。

示例 Tool Definition：

```json
{
  "name": "mcp_faq_search",
  "version": "v1",
  "description": "通过 MCP 查询业务 FAQ",
  "protocol": "mcp",
  "endpoint": "http://localhost:8091/mcp",
  "mcp": {
    "transport": "streamable_http",
    "tool_name": "faq_search",
    "headers": {"Authorization": "Bearer example"}
  },
  "permission": "faq.read",
  "risk_level": "low",
  "idempotency": "read_only",
  "timeout_ms": 5000,
  "max_output_bytes": 32768,
  "enabled": true
}
```

## Demo 业务：FAQ 问答与 Tool Calling

项目包含一个独立的业务调用方示例 `demo/qa-business`，暴露 `POST http://localhost:8090/v1/ask`。它演示两种模式：

- **普通模式**：业务侧使用本地 FAQ 匹配，把 `PromptInput` 和 `ContextBlock` 注入 Runtime。
- **Tool 模式**：请求传入 `use_tools=true`，由模型决定是否调用已注册的 FAQ、订单和客服时间工具。

启动两个服务：

```powershell
# 终端 1：Agent Runtime
$env:HTTP_ADDR = ':8080'
go run ./cmd/server

# 终端 2：QA 业务 Demo
$env:QA_HTTP_ADDR = ':8090'
$env:AGENT_RUNTIME_URL = 'http://localhost:8080'
$env:QA_TOOL_BASE_URL = 'http://localhost:8090'
go run ./demo/qa-business
```

QA Demo 启动时会自动重试注册，并绑定以下工具到 `default` Agent：

| Tool | 作用 | Endpoint |
|---|---|---|
| `faq_search` | 根据问题查询 FAQ | `POST /v1/tools/faq-search` |
| `order_lookup` | 查询演示订单状态和物流 | `POST /v1/tools/order-lookup` |
| `customer_service_hours` | 查询人工客服工作时间 | `POST /v1/tools/customer-service-hours` |

查看 Runtime 中的工具：

```powershell
Invoke-RestMethod http://localhost:8080/v1/tools | ConvertTo-Json -Depth 20
```

直接测试业务 Tool Endpoint：

```powershell
Invoke-RestMethod -Method Post http://localhost:8090/v1/tools/faq-search `
  -ContentType 'application/json' `
  -Body '{"question":"如何修改收货地址？"}' | ConvertTo-Json

Invoke-RestMethod -Method Post http://localhost:8090/v1/tools/order-lookup `
  -ContentType 'application/json' `
  -Body '{"order_id":"ORDER-1001"}' | ConvertTo-Json

Invoke-RestMethod -Method Post http://localhost:8090/v1/tools/customer-service-hours `
  -ContentType 'application/json' `
  -Body '{}' | ConvertTo-Json
```

通过 Agent Runtime 测试 Tool Calling：

```powershell
Invoke-RestMethod -Method Post http://localhost:8090/v1/ask `
  -ContentType 'application/json' `
  -Body (@{
    user_id = 'user-001'
    question = '订单 ORDER-1001 现在到哪里了？'
    use_tools = $true
  } | ConvertTo-Json) | ConvertTo-Json -Depth 10
```

也可以测试 FAQ 和客服工作时间：

```bash
curl -X POST http://localhost:8090/v1/ask \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"user-001","question":"如何修改收货地址？","use_tools":true}'

curl -X POST http://localhost:8090/v1/ask \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"user-001","question":"人工客服几点下班？","use_tools":true}'
```

QA Demo 的单次 Run 超时可通过 `QA_RUN_MAX_DURATION_SECONDS` 配置，调用 Runtime 的 HTTP 超时通过 `AGENT_RUNTIME_TIMEOUT_SECONDS` 配置；前者应小于后者。默认 Mock Provider 不会主动生成 `tool_calls`，因此它可以验证 Tool 注册、绑定和 Endpoint，但不能模拟完整的模型决策链。要验证完整链路，需要配置支持标准 Chat Completions Function Calling 的 OpenAI/OpenAI Compatible 模型；模型还必须实际返回 `tool_calls`。部分兼容网关或模型可能忽略 `tools` 参数，或者返回不兼容的 Tool Schema。

默认不传 `use_tools` 时，Demo 仍然走本地 FAQ 匹配；传入 `use_tools=true` 时，Demo 会取消本地 FAQ 预匹配，并通过 `ToolPolicy`、权限和 Tool Guidance 告诉 Runtime/模型使用业务工具。真实生产环境可以把 `FAQStore.Match` 替换成数据库、搜索引擎或向量库召回，但召回结果仍建议由业务侧以可信上下文注入，或封装成受权限控制的业务 Tool。

详见 `demo/qa-business/README.md`。

## 测试

```powershell
gofmt -w .
go test ./...
go vet ./...
```

## 目录

- `cmd/server`：HTTP 服务入口。
- `internal/runtime`：核心 Agent Loop 与内存态存储。
- `internal/model`、`internal/prompt`、`internal/contextx`、`internal/tool`：可插拔领域实现。
- `internal/permission`、`internal/approval`、`internal/recovery`：治理与可靠性。
- `api/openapi.yaml`：HTTP 契约草案。
- `migrations`：版本化 SQL。
- `docs/implementation-status.md`：功能状态矩阵和迭代清单。
- `docs/open-questions.md`：MVP 默认决策和后续问题。

## 当前未实现

当前未实现项、部分实现项、限制和后续优先级统一维护在 `docs/implementation-status.md`，避免 README 与代码状态逐步偏离。当前存储为进程内实现，用于先跑通可验证的最小闭环。


