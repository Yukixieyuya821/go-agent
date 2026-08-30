package model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/agent-foundation/pkg/contracts"
)

func TestOpenAICompatibleChatUsesSDKAndMapsRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %s, want /v1/chat/completions", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Fatalf("authorization = %q", got)
		}
		var body struct {
			Model       string           `json:"model"`
			Messages    []map[string]any `json:"messages"`
			Tools       []map[string]any `json:"tools"`
			Temperature float64          `json:"temperature"`
			MaxTokens   int              `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "test-model" || body.Temperature != 0.2 || body.MaxTokens != 128 {
			t.Fatalf("request params = %#v", body)
		}
		if len(body.Messages) != 4 {
			t.Fatalf("messages = %#v", body.Messages)
		}
		if body.Messages[0]["role"] != "system" || body.Messages[1]["role"] != "user" || body.Messages[2]["role"] != "assistant" || body.Messages[3]["role"] != "tool" {
			t.Fatalf("message roles = %#v", body.Messages)
		}
		if len(body.Tools) != 1 {
			t.Fatalf("tools = %#v", body.Tools)
		}
		toolFunction, ok := body.Tools[0]["function"].(map[string]any)
		if !ok || toolFunction["name"] != "lookup" {
			t.Fatalf("tool function = %#v", body.Tools[0])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-test","object":"chat.completion","created":1700000000,"model":"test-model","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`))
	}))
	defer server.Close()

	provider := NewOpenAICompatible(server.URL+"/v1", "test-key", server.Client())
	got, err := provider.Chat(context.Background(), contracts.ChatRequest{
		Model: "test-model", Temperature: 0.2, MaxTokens: 128,
		Tools: []contracts.ToolDefinition{{Name: "lookup", Version: "v1", Description: "lookup data", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}}}},
		Messages: []contracts.ChatMessage{
			{Role: contracts.RoleSystem, Content: "system"},
			{Role: contracts.RoleUser, Content: "question"},
			{Role: contracts.RoleAssistant, Content: "thinking", ToolCalls: []contracts.ToolCall{{ID: "call-1", Name: "lookup", Arguments: `{"id":"1"}`}}},
			{Role: contracts.RoleTool, ToolCallID: "call-1", Content: "result"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Message.Content != "hello" || got.ID != "chatcmpl-test" || got.Usage.TotalTokens != 12 {
		t.Fatalf("response = %#v", got)
	}
}

func TestOpenAICompatibleChatMapsToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-tool","model":"test-model","choices":[{"index":0,"message":{"role":"assistant","content":"","tool_calls":[{"id":"call-1","type":"function","function":{"name":"lookup","arguments":"{\"id\":\"1\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`))
	}))
	defer server.Close()

	got, err := NewOpenAICompatible(server.URL+"/v1", "key", server.Client()).Chat(context.Background(), contracts.ChatRequest{Model: "test-model", Messages: []contracts.ChatMessage{{Role: contracts.RoleUser, Content: "lookup"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Message.ToolCalls) != 1 || got.Message.ToolCalls[0].Name != "lookup" || got.Message.ToolCalls[0].Arguments != `{"id":"1"}` {
		t.Fatalf("tool calls = %#v", got.Message.ToolCalls)
	}
}

func TestOpenAICompatibleChatMapsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"rate limited","type":"rate_limit_error"}}`, http.StatusTooManyRequests)
	}))
	defer server.Close()

	_, err := NewOpenAICompatible(server.URL+"/v1", "key", server.Client()).Chat(context.Background(), contracts.ChatRequest{Model: "test-model", Messages: []contracts.ChatMessage{{Role: contracts.RoleUser, Content: "hello"}}})
	if err == nil {
		t.Fatal("expected error")
	}
	httpErr, ok := err.(*HTTPError)
	if !ok || httpErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("error = %#v", err)
	}
}
