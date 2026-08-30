# QA Business Demo

这是一个独立的业务调用方示例，用于演示业务系统如何接入 Agent Foundation Runtime，并通过远程 HTTP Tool 接入业务能力。

## 架构

```text
客户端 -> QA Business Demo (:8090) -> Agent Runtime (:8080) -> Model Provider
                    |                         |
                    |                         +-- 已绑定的 Tool Schema
                    +-- FAQ / 订单 / 客服 Tool Endpoint
```

Demo 业务负责接收问题、做一个极简 FAQ 匹配，或提供三个远程业务 Tool；它把业务 Prompt、动态上下文、权限和 Tool Policy 通过 `POST /v1/runs` 传给基座。基座负责 Session、Run、Prompt 组装、模型调用、Tool 授权、HTTP Tool 执行和最终结果返回。业务逻辑没有写入公共 Runtime。

## 启动

在项目根目录打开两个终端：

```powershell
# 终端 1：启动 Agent Runtime
$env:HTTP_ADDR = ':8080'
go run ./cmd/server

# 终端 2：启动 QA 业务 Demo
$env:QA_HTTP_ADDR = ':8090'
$env:AGENT_RUNTIME_URL = 'http://localhost:8080'
$env:QA_TOOL_BASE_URL = 'http://localhost:8090'
go run ./demo/qa-business
```

QA Demo 启动时会自动向 Runtime 注册并绑定三个工具到 `agent_id=default`。Demo 会在启动时自动重试注册，等待 Runtime 就绪后再绑定；如果 15 次重试后仍失败，会打印 warning，之后可重启 QA Demo 重新注册。`QA_TOOL_BASE_URL` 应配置为 Runtime 可以访问到的 Demo 地址；未配置时会根据 `QA_HTTP_ADDR` 自动推导。

默认情况下 Runtime 使用 Mock Provider。Mock Provider 主要用于验证接入链路，返回固定文本 `Mock model completed the request.`；请求中的 `matched_faq` 可以用来观察业务侧 FAQ 检索结果。要获得基于 FAQ 或 Tool 结果的自然语言答案，请配置支持 Function Calling 的 OpenAI 兼容模型：

```powershell
$env:MODEL_BASE_URL = 'http://localhost:8000/v1'
$env:MODEL_API_KEY = 'your-key'
$env:MODEL_NAME = 'your-model'
go run ./cmd/server
```

## 已注册的 Tools

### 1. `faq_search`

根据用户问题查询 FAQ。

```http
POST http://localhost:8090/v1/tools/faq-search
Content-Type: application/json

{"question":"如何修改收货地址？"}
```

示例返回：

```json
{"matched":true,"question":"如何修改收货地址？","answer":"订单发货前可以修改收货地址，发货后需要联系人工客服处理。"}
```

### 2. `order_lookup`

查询内置演示订单。当前数据包括：`ORDER-1001`（已发货，顺丰速运 `SF123456789`）和 `ORDER-1002`（待支付）。

```http
POST http://localhost:8090/v1/tools/order-lookup
Content-Type: application/json

{"order_id":"ORDER-1001"}
```

### 3. `customer_service_hours`

查询人工客服工作时间。

```http
POST http://localhost:8090/v1/tools/customer-service-hours
Content-Type: application/json

{}
```

返回工作日 `09:00-18:00`，时区为 `Asia/Shanghai`。

也可以直接用 PowerShell 测试：

```powershell
Invoke-RestMethod -Method Post http://localhost:8090/v1/tools/faq-search `
  -ContentType 'application/json' -Body '{"question":"如何修改收货地址？"}' | ConvertTo-Json
Invoke-RestMethod -Method Post http://localhost:8090/v1/tools/order-lookup `
  -ContentType 'application/json' -Body '{"order_id":"ORDER-1001"}' | ConvertTo-Json
Invoke-RestMethod -Method Post http://localhost:8090/v1/tools/customer-service-hours `
  -ContentType 'application/json' -Body '{}' | ConvertTo-Json
```

## 调用问答接口

### 普通模式：业务侧本地 FAQ 匹配

首次提问不传 `session_id`：

```powershell
$first = Invoke-RestMethod -Method Post `
  -Uri http://localhost:8090/v1/ask `
  -ContentType 'application/json' `
  -Body (@{
    user_id = 'user-001'
    question = '退款多久到账？'
  } | ConvertTo-Json)
$first | ConvertTo-Json -Depth 10
```

继续对话时复用返回的 Session ID：

```powershell
Invoke-RestMethod -Method Post `
  -Uri http://localhost:8090/v1/ask `
  -ContentType 'application/json' `
  -Body (@{
    user_id = 'user-001'
    session_id = $first.session_id
    question = '那客服几点下班？'
  } | ConvertTo-Json) | ConvertTo-Json -Depth 10
```

### Tool 模式：让模型决定是否调用 Tool

`use_tools=true` 时，Demo 不进行本地 FAQ 预匹配，而是把已注册的 Tool Schema、Tool Guidance、权限和 Tool Policy 交给 Runtime；模型根据问题决定调用哪个工具。例如：

```bash
curl -X POST http://localhost:8090/v1/ask \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"user-001","question":"订单 ORDER-1001 现在到哪里了？","use_tools":true}'
```

```bash
curl -X POST http://localhost:8090/v1/ask \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"user-001","question":"如何修改收货地址？","use_tools":true}'
```

```bash
curl -X POST http://localhost:8090/v1/ask \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"user-001","question":"人工客服几点下班？","use_tools":true}'
```

如果使用 PowerShell 原生请求：

```powershell
Invoke-RestMethod -Method Post http://localhost:8090/v1/ask `
  -ContentType 'application/json' `
  -Body (@{
    user_id = 'user-001'
    question = '订单 ORDER-1001 现在到哪里了？'
    use_tools = $true
  } | ConvertTo-Json) | ConvertTo-Json -Depth 10
```

完整链路如下：

```text
模型返回 tool_calls
  -> Runtime 查询 Tool Registry
  -> Agent 绑定检查 + 权限/策略检查
  -> HTTP 执行 QA Tool
  -> tool result 写回消息链
  -> 再次调用模型
  -> 生成最终答案
```

## 环境变量

Demo 启动时会自动读取项目启动目录下的 `.env` 文件，系统环境变量优先于 `.env`；也可以通过 `ENV_FILE` 指定 dotenv 文件。Runtime 的模型配置可统一写在根目录 `.env` 中。默认 Gin mode 为 `release`，调试时可设置 `GIN_MODE=debug`。

| 变量 | 默认值 | 说明 |
|---|---|---|
| `QA_HTTP_ADDR` | `:8090` | Demo HTTP 地址 |
| `AGENT_RUNTIME_URL` | `http://localhost:8080` | Agent Runtime 地址 |
| `QA_TOOL_BASE_URL` | 根据 `QA_HTTP_ADDR` 推导 | Runtime 调用 Demo Tools 时使用的可达基础 URL |
| `AGENT_RUNTIME_TIMEOUT_SECONDS` | `120` | QA Demo 调用 Runtime 的 HTTP 超时；应大于 Run 超时 |
| `QA_RUN_MAX_DURATION_SECONDS` | `90` | 单次 Run 最大执行时长；当前请求会通过 `RunOptions` 传给 Runtime |

## 当前边界

- FAQ 是内存静态数据，只用于接入演示；服务重启后不会保留数据。
- 演示订单也是内存静态数据，只用于验证 Tool Calling；生产环境应由订单服务或业务 API 提供。
- 默认 Run 超时为 90 秒，QA Demo 调用 Runtime 的 HTTP 超时为 120 秒；如果使用真实模型，可按模型响应时间调整这两个配置。默认 Mock Provider 不会主动生成 `tool_calls`，只能验证工具注册、绑定和直接访问 Endpoint；完整 Tool Calling 需要支持标准 Function Calling 的真实模型。
- `FAQStore.Match` 可以替换成业务数据库、搜索服务或向量检索服务。生产环境中，业务侧可以先通过向量库召回 FAQ，再把可信结果作为 `ContextBlock`/`PromptInput` 注入，或把检索能力封装成受权限控制的 `faq_search` Tool。
- Runtime 当前也是进程内存 MVP，详见根目录 README。

