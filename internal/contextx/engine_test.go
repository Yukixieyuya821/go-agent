package contextx

import (
	"context"
	"github.com/example/agent-foundation/pkg/contracts"
	"testing"
)

func TestCompressDoesNotCreateOrphanToolResult(t *testing.T) {
	msgs := []contracts.Message{{Role: contracts.RoleSystem, Content: "s"}, {Role: contracts.RoleUser, Content: "u"}, {Role: contracts.RoleAssistant, Content: "old", ToolCalls: []contracts.ToolCall{{ID: "c1", Name: "x"}}}, {Role: contracts.RoleTool, ToolCallID: "c1", Content: "result"}, {Role: contracts.RoleUser, Content: "new"}, {Role: contracts.RoleAssistant, Content: "recent"}}
	out, err := (Engine{}).Compress(context.Background(), contracts.CompressionInput{Messages: msgs, MaxTokens: 4, ProtectRecentTokens: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range out.Messages {
		if m.Role == contracts.RoleTool && m.ToolCallID == "" {
			t.Fatal("orphan result")
		}
	}
}
