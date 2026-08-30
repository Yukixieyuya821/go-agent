package runtime

import (
	"context"
	"github.com/example/agent-foundation/internal/config"
	"github.com/example/agent-foundation/internal/model"
	"github.com/example/agent-foundation/pkg/contracts"
	"testing"
)

func TestRunWithMockModel(t *testing.T) {
	cfg := config.Config{DefaultMaxIterations: 3, DefaultMaxDuration: 10 * 1000000000, DefaultMaxToolCalls: 3, MaxInputTokens: 1000, CompressionEnabled: true, ModelName: "mock"}
	rt := New(cfg, &model.MockProvider{DefaultText: "done"})
	res, err := rt.Run(context.Background(), contracts.RunRequest{TenantID: "t", BusinessID: "b", AgentID: "a", UserID: "u", Input: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != contracts.RunCompleted || res.FinalText != "done" {
		t.Fatalf("%+v", res)
	}
	if len(rt.Messages(res.SessionID)) != 2 {
		t.Fatal("expected user and assistant messages")
	}
}
