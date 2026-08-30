package tool

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/agent-foundation/internal/permission"
	"github.com/example/agent-foundation/pkg/contracts"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPStreamableHTTPExecutor(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test-mcp", Version: "v1"}, nil)
	server.AddTool(&mcp.Tool{Name: "echo", Description: "echo arguments", InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args map[string]any
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(args)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil
	})
	server.AddTool(&mcp.Tool{Name: "business_error", InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "business rejected"}}, IsError: true}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	var gotHeaders http.Header
	wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		handler.ServeHTTP(w, r)
	})
	httpServer := httptest.NewServer(wrapped)
	defer httpServer.Close()

	result, err := (Executor{}).Execute(context.Background(), contracts.ToolCall{ID: "call-1", Name: "echo_alias", Arguments: `{"value":"hello"}`}, contracts.ToolDefinition{
		Name: "echo_alias", Version: "v1", Protocol: "mcp", Endpoint: httpServer.URL,
		MCP:     &contracts.MCPToolConfig{Transport: "streamable_http", ToolName: "echo", Headers: map[string]string{"Authorization": "Bearer test"}},
		Enabled: true, TimeoutMS: 2000, MaxOutputBytes: 4096,
	}, RunContext{RunID: "run-1", TenantID: "tenant-1", BusinessID: "biz-1", IdempotencyKey: "idem-1", PermissionDecision: permission.Decision{Allowed: true}})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.IsError || result.Metadata["mcp_tool"] != "echo" {
		t.Fatalf("unexpected result: %#v", result)
	}
	if result.Content == "" {
		t.Fatal("expected MCP result content")
	}
	if gotHeaders.Get("Authorization") != "Bearer test" || gotHeaders.Get("X-Tenant-ID") != "tenant-1" || gotHeaders.Get("X-Run-ID") != "run-1" {
		t.Fatalf("MCP headers were not propagated: %#v", gotHeaders)
	}

	errorResult, err := (Executor{}).Execute(context.Background(), contracts.ToolCall{ID: "call-2", Name: "business_error", Arguments: `{}`}, contracts.ToolDefinition{
		Name: "business_error", Version: "v1", Protocol: "mcp", Endpoint: httpServer.URL,
		MCP: &contracts.MCPToolConfig{Transport: "streamable_http"}, Enabled: true, TimeoutMS: 2000, MaxOutputBytes: 4096,
	}, RunContext{PermissionDecision: permission.Decision{Allowed: true}})
	if err != nil || errorResult == nil || !errorResult.IsError {
		t.Fatalf("MCP business errors must be returned to the model, result=%#v err=%v", errorResult, err)
	}
}

func TestRegistryValidatesMCPConfig(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(context.Background(), contracts.ToolDefinition{Name: "bad", Version: "v1", Protocol: "mcp", Enabled: true}); err == nil {
		t.Fatal("expected missing MCP config error")
	}
	if err := registry.Register(context.Background(), contracts.ToolDefinition{Name: "bad", Version: "v1", Protocol: "mcp", MCP: &contracts.MCPToolConfig{Transport: "stdio"}, Enabled: true}); err == nil {
		t.Fatal("expected missing stdio command error")
	}
	if err := registry.Register(context.Background(), contracts.ToolDefinition{Name: "ok", Version: "v1", Protocol: "MCP", Endpoint: "http://localhost/mcp", MCP: &contracts.MCPToolConfig{}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	got, err := registry.Get(context.Background(), "ok", "v1")
	if err != nil || got.Protocol != "mcp" || got.MCP.Transport != "streamable_http" {
		t.Fatalf("unexpected normalized MCP config: %#v, %v", got, err)
	}
}

func TestBuildMCPTransportVariants(t *testing.T) {
	stdio, err := buildMCPTransport(context.Background(), "", &contracts.MCPToolConfig{Transport: "stdio", Command: "example-command", Args: []string{"--stdio"}}, nil, RunContext{})
	if err != nil {
		t.Fatal(err)
	}
	commandTransport, ok := stdio.(*mcp.CommandTransport)
	if !ok || commandTransport.Command.Path == "" || len(commandTransport.Command.Args) != 2 {
		t.Fatalf("unexpected stdio transport: %#v", stdio)
	}

	sse, err := buildMCPTransport(context.Background(), "http://localhost/sse", &contracts.MCPToolConfig{Transport: "sse"}, nil, RunContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sse.(*mcp.SSEClientTransport); !ok {
		t.Fatalf("unexpected SSE transport: %T", sse)
	}
}
