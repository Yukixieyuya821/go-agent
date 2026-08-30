package tool

import (
	"context"
	"github.com/example/agent-foundation/internal/permission"
	"github.com/example/agent-foundation/pkg/contracts"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExecutorHonorsOutputLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("123456789")) }))
	defer srv.Close()
	_, err := (Executor{}).Execute(context.Background(), contracts.ToolCall{ID: "c", Name: "x", Arguments: "{}"}, contracts.ToolDefinition{Name: "x", Version: "v1", Protocol: "http", Endpoint: srv.URL, Enabled: true, TimeoutMS: 1000, MaxOutputBytes: 4}, RunContext{PermissionDecision: permission.Decision{Allowed: true}})
	if err == nil {
		t.Fatal("expected output limit error")
	}
}
