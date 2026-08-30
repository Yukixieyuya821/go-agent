package approval

import (
	"github.com/example/agent-foundation/pkg/contracts"
	"testing"
)

func TestApprovalStateMachine(t *testing.T) {
	s := NewStore()
	a := s.Create(contracts.ApprovalRequest{RunID: "r", ToolCallID: "c", ToolName: "x"})
	if a.Status != contracts.ApprovalPending {
		t.Fatal(a.Status)
	}
	if _, err := s.Decide(a.ID, contracts.ApprovalApproved, "u", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(a.ID, contracts.ApprovalRejected, "u", ""); err == nil {
		t.Fatal("double decision")
	}
}
