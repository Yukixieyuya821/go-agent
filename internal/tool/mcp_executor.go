package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/example/agent-foundation/pkg/contracts"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (e Executor) executeMCP(ctx context.Context, call contracts.ToolCall, t contracts.ToolDefinition, runCtx RunContext) (*contracts.ToolResult, error) {
	if t.MCP == nil {
		return nil, fmt.Errorf("MCP tool configuration is required")
	}
	arguments, err := decodeArguments(call.Arguments)
	if err != nil {
		return nil, err
	}
	cfg := *t.MCP
	transportName := strings.ToLower(strings.TrimSpace(cfg.Transport))
	if transportName == "" {
		transportName = "streamable_http"
	}
	remoteToolName := cfg.ToolName
	if remoteToolName == "" {
		remoteToolName = t.Name
	}

	callCtx := ctx
	if t.TimeoutMS > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, time.Duration(t.TimeoutMS)*time.Millisecond)
		defer cancel()
	}
	transport, err := buildMCPTransport(callCtx, t.Endpoint, &cfg, e.Client, runCtx)
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "go-agent-runtime", Version: "v1"}, nil)
	session, err := client.Connect(callCtx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect MCP server: %w", err)
	}
	defer session.Close()

	result, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: remoteToolName, Arguments: arguments})
	if err != nil {
		return nil, fmt.Errorf("call MCP tool %q: %w", remoteToolName, err)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("marshal MCP tool result: %w", err)
	}
	if t.MaxOutputBytes > 0 && len(raw) > t.MaxOutputBytes {
		return nil, fmt.Errorf("tool result exceeds %d bytes", t.MaxOutputBytes)
	}
	return &contracts.ToolResult{
		ToolCallID: call.ID,
		Name:       call.Name,
		Content:    string(raw),
		IsError:    result.IsError,
		Metadata: map[string]any{
			"protocol":  "mcp",
			"transport": transportName,
			"mcp_tool":  remoteToolName,
		},
	}, nil
}

func decodeArguments(raw string) (any, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}, nil
	}
	var arguments any
	if err := json.Unmarshal([]byte(raw), &arguments); err != nil {
		return nil, fmt.Errorf("invalid tool arguments: %w", err)
	}
	return arguments, nil
}

func buildMCPTransport(ctx context.Context, endpoint string, cfg *contracts.MCPToolConfig, client *http.Client, runCtx RunContext) (mcp.Transport, error) {
	if cfg == nil {
		return nil, fmt.Errorf("MCP tool configuration is required")
	}
	transportName := strings.ToLower(strings.TrimSpace(cfg.Transport))
	if transportName == "" {
		transportName = "streamable_http"
	}
	switch transportName {
	case "streamable_http", "sse":
		if strings.TrimSpace(endpoint) == "" {
			return nil, fmt.Errorf("MCP %s endpoint is required", transportName)
		}
		h := make(http.Header)
		for key, value := range cfg.Headers {
			h.Set(key, value)
		}
		// Runtime-owned identity headers always win over registration metadata.
		h.Set("X-Tenant-ID", runCtx.TenantID)
		h.Set("X-Business-ID", runCtx.BusinessID)
		h.Set("X-Run-ID", runCtx.RunID)
		h.Set("X-Idempotency-Key", runCtx.IdempotencyKey)
		hc := client
		if hc == nil {
			hc = http.DefaultClient
		}
		hc = cloneHTTPClientWithHeaders(hc, h)
		if transportName == "sse" {
			return &mcp.SSEClientTransport{Endpoint: endpoint, HTTPClient: hc}, nil
		}
		return &mcp.StreamableClientTransport{
			Endpoint: endpoint, HTTPClient: hc, MaxRetries: cfg.MaxRetries,
			DisableStandaloneSSE: true,
		}, nil
	case "stdio":
		if strings.TrimSpace(cfg.Command) == "" {
			return nil, fmt.Errorf("MCP stdio command is required")
		}
		cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...)
		cmd.Dir = cfg.WorkingDir
		cmd.Env = mergeCommandEnv(os.Environ(), map[string]string{
			// Python otherwise inherits the Windows ANSI code page in some
			// installations. MCP stdio is newline-delimited UTF-8 JSON.
			"PYTHONUTF8":       "1",
			"PYTHONIOENCODING": "utf-8",
		}, cfg.Env)
		// stdout is exclusively owned by the MCP protocol. Forwarding stderr
		// keeps server diagnostics visible without corrupting JSON-RPC frames.
		cmd.Stderr = os.Stderr
		return &mcp.CommandTransport{Command: cmd}, nil
	default:
		return nil, fmt.Errorf("unsupported MCP transport %q", cfg.Transport)
	}
}

// mergeCommandEnv applies protocol-safe defaults over the process environment
// and then applies explicit tool configuration. It also removes duplicate
// keys, whose behavior differs across operating systems. Environment keys are
// case-insensitive on Windows.
func mergeCommandEnv(base []string, defaults, overrides map[string]string) []string {
	result := make([]string, 0, len(base)+len(defaults)+len(overrides))
	indexes := make(map[string]int, len(base)+len(defaults)+len(overrides))
	normalize := func(key string) string {
		if runtime.GOOS == "windows" {
			return strings.ToUpper(key)
		}
		return key
	}
	set := func(key, value string, overwrite bool) {
		normalized := normalize(key)
		if index, exists := indexes[normalized]; exists {
			if overwrite {
				result[index] = key + "=" + value
			}
			return
		}
		indexes[normalized] = len(result)
		result = append(result, key+"="+value)
	}

	for _, item := range base {
		separator := strings.IndexByte(item, '=')
		// Windows may expose hidden current-directory variables such as
		// "=C:=C:\\path"; their key ends at the second equals sign.
		if separator == 0 {
			next := strings.IndexByte(item[1:], '=')
			if next >= 0 {
				separator = next + 1
			}
		}
		if separator <= 0 {
			continue
		}
		set(item[:separator], item[separator+1:], true)
	}
	for key, value := range defaults {
		set(key, value, true)
	}
	for key, value := range overrides {
		set(key, value, true)
	}
	return result
}

func cloneHTTPClientWithHeaders(client *http.Client, headers http.Header) *http.Client {
	clone := *client
	base := clone.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	clone.Transport = headerRoundTripper{base: base, headers: headers}
	return &clone
}

type headerRoundTripper struct {
	base    http.RoundTripper
	headers http.Header
}

func (r headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header = req.Header.Clone()
	for key, values := range r.headers {
		cloned.Header.Del(key)
		for _, value := range values {
			cloned.Header.Add(key, value)
		}
	}
	return r.base.RoundTrip(cloned)
}
