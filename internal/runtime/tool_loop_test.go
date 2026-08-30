package runtime

import (
	"context"
	"github.com/example/agent-foundation/internal/config"
	"github.com/example/agent-foundation/internal/model"
	"github.com/example/agent-foundation/pkg/contracts"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRunWithToolCallPersistsChain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	p := &model.MockProvider{Responses: []contracts.ChatResponse{{Message: contracts.ChatMessage{Role: contracts.RoleAssistant, ToolCalls: []contracts.ToolCall{{ID: "call-1", Name: "lookup", Arguments: `{"id":"1"}`}}}, FinishReason: "tool_calls"}, {Message: contracts.ChatMessage{Role: contracts.RoleAssistant, Content: "tool completed"}, FinishReason: "stop"}}}
	rt := New(config.Config{DefaultMaxIterations: 3, DefaultMaxDuration: 10 * 1000000000, DefaultMaxToolCalls: 3, MaxInputTokens: 1000, CompressionEnabled: true, ModelName: "mock"}, p)
	if err := rt.Tools().Register(context.Background(), contracts.ToolDefinition{Name: "lookup", Version: "v1", Protocol: "http", Endpoint: srv.URL, InputSchema: map[string]any{"type": "object", "required": []any{"id"}}, Enabled: true, Permission: "lookup.read", Idempotency: contracts.IdempotentReadOnly, TimeoutMS: 1000, MaxOutputBytes: 100}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Tools().Bind("a", "lookup", "v1"); err != nil {
		t.Fatal(err)
	}
	res, err := rt.Run(context.Background(), contracts.RunRequest{TenantID: "t", BusinessID: "b", AgentID: "a", UserID: "u", Permissions: []string{"lookup.read"}, Input: "find"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != contracts.RunCompleted {
		t.Fatalf("%+v", res)
	}
	msgs := rt.Messages(res.SessionID)
	if len(msgs) != 4 {
		t.Fatalf("message chain length=%d %#v", len(msgs), msgs)
	}
	if msgs[2].Role != contracts.RoleTool || msgs[2].ToolCallID != "call-1" {
		t.Fatalf("bad tool message %#v", msgs[2])
	}
}

func TestRunWithMCPToolCall(t *testing.T) {
	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "runtime-test", Version: "v1"}, nil)
	mcpServer.AddTool(&mcp.Tool{Name: "lookup_remote", InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: `{"ok":true}`}}}, nil
	})
	httpServer := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpServer }, nil))
	defer httpServer.Close()

	provider := &model.MockProvider{Responses: []contracts.ChatResponse{
		{Message: contracts.ChatMessage{Role: contracts.RoleAssistant, ToolCalls: []contracts.ToolCall{{ID: "call-mcp-1", Name: "lookup", Arguments: `{"id":"1"}`}}}, FinishReason: "tool_calls"},
		{Message: contracts.ChatMessage{Role: contracts.RoleAssistant, Content: "MCP tool completed"}, FinishReason: "stop"},
	}}
	rt := New(config.Config{DefaultMaxIterations: 3, DefaultMaxDuration: 10 * 1000000000, DefaultMaxToolCalls: 3, MaxInputTokens: 1000, CompressionEnabled: true, ModelName: "mock"}, provider)
	if err := rt.Tools().Register(context.Background(), contracts.ToolDefinition{
		Name: "lookup", Version: "v1", Protocol: "mcp", Endpoint: httpServer.URL,
		MCP:         &contracts.MCPToolConfig{Transport: "streamable_http", ToolName: "lookup_remote"},
		InputSchema: map[string]any{"type": "object"}, Enabled: true, Permission: "lookup.read",
		Idempotency: contracts.IdempotentReadOnly, TimeoutMS: 2000, MaxOutputBytes: 4096,
	}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Tools().Bind("a", "lookup", "v1"); err != nil {
		t.Fatal(err)
	}
	result, err := rt.Run(context.Background(), contracts.RunRequest{TenantID: "t", BusinessID: "b", AgentID: "a", UserID: "u", Permissions: []string{"lookup.read"}, Input: "find"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != contracts.RunCompleted || result.FinalText != "MCP tool completed" {
		t.Fatalf("unexpected result: %#v", result)
	}
	messages := rt.Messages(result.SessionID)
	if len(messages) != 4 || messages[2].Role != contracts.RoleTool || messages[2].ToolCallID != "call-mcp-1" {
		t.Fatalf("unexpected MCP message chain: %#v", messages)
	}
}
