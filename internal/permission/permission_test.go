package permission

import (
	"github.com/example/agent-foundation/pkg/contracts"
	"testing"
)

func TestEvaluateRequiresPermissionAndApproval(t *testing.T) {
	tool := contracts.ToolDefinition{Name: "write", Version: "v1", Enabled: true, Permission: "write", RiskLevel: contracts.RiskHigh}
	if Evaluate(tool, nil, nil).Allowed {
		t.Fatal("must deny")
	}
	d := Evaluate(tool, []string{"write"}, nil)
	if !d.Allowed || !d.RequiresApproval {
		t.Fatalf("%+v", d)
	}
}
