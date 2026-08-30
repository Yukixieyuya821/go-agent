# MCP Tool Demo Server

该示例使用官方 **JavaScript MCP SDK v2** 提供 Streamable HTTP 与 stdio 两种 MCP Server 入口，供 Go Agent Runtime 作为 MCP Client 调用：

- Server 实现：`@modelcontextprotocol/server` + `@modelcontextprotocol/node`
- 地址：`http://127.0.0.1:8091/mcp`
- Tools：`faq_search`、`order_lookup`
- 健康检查：`GET http://127.0.0.1:8091/healthz`
- 默认仅监听本机回环地址，适合本地测试，不是生产级公开 MCP Server

## 1. 环境要求

- Node.js 20+
- Go 1.25+（Runtime）

## 2. 启动 Runtime 与 MCP Server

```powershell
# 终端 1：启动 Agent Runtime
$env:HTTP_ADDR = ':8080'
go run ./cmd/server

# 终端 2：启动 JavaScript MCP Server
cd .\demo\mcp-server
npm ci
npm start
```

如需在 `127.0.0.1` 与 `localhost` 之间切换回环监听地址，或修改端口：

```powershell
$env:MCP_DEMO_HOST = '127.0.0.1'
$env:MCP_DEMO_PORT = '8091'
npm start
```

也可以使用 `npm install` 代替 `npm ci`。`package-lock.json` 已提交，推荐 CI/重复部署使用 `npm ci`。

健康检查：

```powershell
Invoke-RestMethod http://127.0.0.1:8091/healthz
```

## 3. 注册 MCP Tool

MCP Tool 的接入分为两层：先在 JavaScript MCP Server 中定义业务工具，再把该工具的调用信息注册到 Agent Runtime。

### 3.0 在 JavaScript MCP Server 中定义工具

本 Demo 在 `src/business-server.js` 中使用 `server.registerTool(...)` 注册业务工具。以下是 `order_lookup` 的核心结构：

```javascript
server.registerTool(
  'order_lookup',
  {
    title: '订单查询',
    description: '根据订单号查询订单状态和物流',
    inputSchema: z.object({
      order_id: z.string().trim().min(1).describe('订单号，例如 ORDER-1001'),
    }),
    outputSchema: orderOutputSchema,
    annotations: {
      readOnlyHint: true,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
  async ({ order_id: orderId }) => {
    // 查询数据库、调用内部服务或执行其他业务逻辑。
    return toolResult({
      found: true,
      order_id: orderId,
      status: '运输中',
      logistics: '包裹已到达上海分拨中心',
    });
  },
);
```

新增 MCP Server 工具时，需要：

1. 在 `createBusinessMcpServer()` 中调用 `server.registerTool`；
2. 为参数定义 `inputSchema`，并按需要定义 `outputSchema`；
3. 在处理函数中返回 MCP Tool Result；
4. 确保日志写入 `stderr`，stdio 模式下不要向 `stdout` 输出日志；
5. 再按照下面的步骤，把真实工具名注册到 Runtime。

这里需要区分两个名称和两个阶段：

- `name`：Agent Runtime 注册并暴露给模型的 Tool 名称，例如 `mcp_order_lookup`；
- `mcp.tool_name`：MCP Server 内部真实注册的工具名称，例如 `order_lookup`；
- `/v1/tools/register`：把 MCP Tool Definition 注册到 Runtime 的 Tool Registry；
- `/v1/agents/{agent_id}/tools`：把已注册 Tool 绑定到 Agent。只有绑定后，该 Agent 的模型调用才会看到这个 Tool。

注册工具不会直接调用 MCP Server，也不会自动执行 `tools/call`。模型在统一 Run API 中返回 `tool_calls` 后，Runtime 才会连接 `endpoint` 并调用 MCP Server。下面以 `order_lookup` 为例，注册后的 Runtime Tool 名称为 `mcp_order_lookup`：

### 3.1 使用 PowerShell 注册 Streamable HTTP MCP Tool

PowerShell 中不要把中文 JSON 直接作为 `curl.exe -d '...'` 的命令行参数传递。请先生成 UTF-8 字节，避免 Windows 本地代码页导致 Runtime 拒绝请求。

```powershell
$tool = @{
  name = 'mcp_order_lookup'
  version = 'v1'
  description = '根据订单号查询订单状态和物流信息'
  protocol = 'mcp'
  endpoint = 'http://127.0.0.1:8091/mcp'
  mcp = @{
    transport = 'streamable_http'
    tool_name = 'order_lookup'
  }
  input_schema = @{
    type = 'object'
    properties = @{
      order_id = @{
        type = 'string'
        description = '订单号，例如 ORDER-1001'
      }
    }
    required = @('order_id')
  }
  permission = 'order.read'
  risk_level = 'low'
  idempotency = 'read_only'
  timeout_ms = 5000
  max_output_bytes = 32768
  enabled = $true
} | ConvertTo-Json -Depth 10

$utf8Tool = [Text.Encoding]::UTF8.GetBytes($tool)
Invoke-RestMethod -Method Post http://localhost:8080/v1/tools/register `
  -ContentType 'application/json; charset=utf-8' `
  -Body $utf8Tool

$binding = [Text.Encoding]::UTF8.GetBytes('{"name":"mcp_order_lookup","version":"v1"}')
Invoke-RestMethod -Method Post http://localhost:8080/v1/agents/default/tools `
  -ContentType 'application/json; charset=utf-8' `
  -Body $binding
```

### 3.2 使用 curl 注册中文 MCP Tool

`Content-Type: application/json; charset=utf-8` 只是声明编码，不会转换命令行参数的实际字节。Windows 下推荐先用 UTF-8（无 BOM）文件保存 JSON，再由 curl 原样发送：

```powershell
$json = @'
{
  "name": "mcp_order_lookup",
  "version": "v1",
  "description": "根据订单号查询订单状态和物流信息",
  "protocol": "mcp",
  "endpoint": "http://127.0.0.1:8091/mcp",
  "mcp": {
    "transport": "streamable_http",
    "tool_name": "order_lookup"
  },
  "input_schema": {
    "type": "object",
    "properties": {
      "order_id": {
        "type": "string",
        "description": "订单号，例如 ORDER-1001"
      }
    },
    "required": ["order_id"]
  },
  "permission": "order.read",
  "risk_level": "low",
  "idempotency": "read_only",
  "timeout_ms": 5000,
  "max_output_bytes": 32768,
  "enabled": true
}
'@

[IO.File]::WriteAllText(
  "$PWD/tool.json",
  $json,
  [Text.UTF8Encoding]::new($false)
)

curl.exe -X POST http://localhost:8080/v1/tools/register `
  -H "Content-Type: application/json; charset=utf-8" `
  --data-binary "@tool.json"
```

注册成功后绑定到 `default` Agent：

```powershell
curl.exe -X POST http://localhost:8080/v1/agents/default/tools `
  -H "Content-Type: application/json; charset=utf-8" `
  --data-binary '{"name":"mcp_order_lookup","version":"v1"}'
```

> Bash 使用反斜杠换行，PowerShell 使用反引号字符换行。若直接使用 `curl.exe -d` 发送中文，在 Windows 终端中可能出现 `request body must be UTF-8 encoded JSON`；使用 `--data-binary @tool.json` 可避免该问题。

### 3.3 注册 FAQ Tool 的简化示例

下面注册的是 Runtime 暴露给模型的 Tool 名称 `mcp_faq_search`，实际转发到 MCP Server 的 `faq_search`：

```powershell
$tool = @{
  name = 'mcp_faq_search'
  version = 'v1'
  description = '通过 MCP 查询业务 FAQ'
  protocol = 'mcp'
  endpoint = 'http://127.0.0.1:8091/mcp'
  mcp = @{
    transport = 'streamable_http'
    tool_name = 'faq_search'
  }
  input_schema = @{
    type = 'object'
    properties = @{ question = @{ type = 'string' } }
    required = @('question')
  }
  permission = 'faq.read'
  risk_level = 'low'
  idempotency = 'read_only'
  timeout_ms = 5000
  max_output_bytes = 32768
  enabled = $true
} | ConvertTo-Json -Depth 10

$utf8Tool = [Text.Encoding]::UTF8.GetBytes($tool)
Invoke-RestMethod -Method Post http://localhost:8080/v1/tools/register `
  -ContentType 'application/json; charset=utf-8' -Body $utf8Tool
Invoke-RestMethod -Method Post http://localhost:8080/v1/agents/default/tools `
  -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes('{"name":"mcp_faq_search","version":"v1"}'))
```

可按同样方式注册 `mcp_order_lookup`，其 `mcp.tool_name` 设置为 `order_lookup`，输入参数为 `order_id`。

## 4. 通过统一 Run API 提问

Runtime 仍然只暴露统一的 Run API；模型返回 `tool_calls` 后，Agent Loop 才会连接本 MCP Server 并执行 `tools/call`：

```powershell
$body = @{
  tenant_id = 'tenant-a'
  business_id = 'qa-demo'
  agent_id = 'default'
  user_id = 'user-001'
  input = '如何修改收货地址？'
  permissions = @('faq.read')
  tool_policy = @{ allowed_tools = @('mcp_faq_search') }
  prompt = @{ tool_guidance = '涉及 FAQ 的问题优先调用 mcp_faq_search。' }
} | ConvertTo-Json -Depth 10

Invoke-RestMethod -Method Post http://localhost:8080/v1/runs `
  -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes($body)) |
  ConvertTo-Json -Depth 20
```

> 注意：工具注册不会导致每次请求都调用工具。注册只是让 Tool Schema 出现在模型可用工具列表中，是否调用由模型自动判断（也可以在后续迭代中增加强制 `tool_choice` 策略）。

## 5. 直接测试 MCP Server

可以使用 MCP 客户端或 Runtime 的 Tool Executor 测试。MCP Server 本身不是业务问答 HTTP API，业务问答入口仍应使用 Runtime 的统一 Run API。

## 6. 其他 Transport

Runtime 的 Go MCP Client 还支持：

- `streamable_http`：本 Demo 使用的 MCP Streamable HTTP；
- `sse`：旧版 MCP SSE Endpoint；
- `stdio`：配置 `mcp.command`、`mcp.args`、`mcp.env` 和可选的 `mcp.working_dir`，可启动 JavaScript/TypeScript 或其他语言的 MCP 子进程。

本 Demo 已提供 `src/stdio-server.js`。stdio 模式不需要先单独启动 Server，Runtime 在真正执行 Tool Call 时会创建子进程：

```powershell
$workingDir = (Resolve-Path .\demo\mcp-server).Path
$tool = @{
  name = 'mcp_faq_stdio'
  version = 'v1'
  description = '通过 MCP stdio 查询业务 FAQ'
  protocol = 'mcp'
  mcp = @{
    transport = 'stdio'
    command = 'node'
    args = @('src/stdio-server.js')
    working_dir = $workingDir
    tool_name = 'faq_search'
  }
  input_schema = @{
    type = 'object'
    properties = @{ question = @{ type = 'string'; description = '用户提出的问题' } }
    required = @('question')
  }
  permission = 'faq.read'
  risk_level = 'low'
  idempotency = 'read_only'
  timeout_ms = 5000
  max_output_bytes = 32768
  enabled = $true
} | ConvertTo-Json -Depth 10

# 显式按 UTF-8 发送，兼容 Windows PowerShell/本机代码页不是 UTF-8 的环境。
$utf8Body = [Text.Encoding]::UTF8.GetBytes($tool)
Invoke-RestMethod -Method Post http://localhost:8080/v1/tools/register `
  -ContentType 'application/json; charset=utf-8' -Body $utf8Body
```

### stdio 中文编码约束

MCP stdio 使用子进程 stdin/stdout 上的 **UTF-8 newline-delimited JSON-RPC**，不是终端代码页文本协议：

- `stdout` 只能输出 MCP 协议帧；JavaScript 日志必须使用 `console.error` 写入 `stderr`；
- Demo 的 `stdio-server.js` 显式将协议输出保持为 UTF-8；
- Runtime 为 Python MCP 子进程默认补充 `PYTHONUTF8=1` 和 `PYTHONIOENCODING=utf-8`，注册配置中的 `mcp.env` 可以覆盖默认值；
- Java/其他原生程序仍应在 MCP Server 侧显式把 stdout 设置为 UTF-8，可通过 `mcp.env` 传入其运行时所需编码参数；
- `GET /v1/tools` 返回的是 Runtime 本地注册表，不会启动 stdio 子进程，也不是 MCP 的 `tools/list`。如果这里已经出现乱码，说明乱码通常在注册请求进入 Runtime 前就已产生；Runtime 现在会直接拒绝非 UTF-8 JSON 请求，避免把替换字符存入注册表。

生产环境启用 `stdio` 前必须保护 Tool 注册/更新接口，并对允许执行的命令建立白名单；当前注册 API 尚未接入 IAM。

