package permission

import "github.com/example/agent-foundation/pkg/contracts"

type Decision struct {
	Allowed          bool
	RequiresApproval bool
	Reason           string
}

func Evaluate(tool contracts.ToolDefinition, permissions []string, policy *contracts.ToolPolicy) Decision {
	if !tool.Enabled {
		return Decision{Reason: "tool disabled"}
	}
	if policy != nil {
		for _, d := range policy.DeniedTools {
			if d == tool.Name {
				return Decision{Reason: "tool denied by policy"}
			}
		}
		if len(policy.AllowedTools) > 0 {
			ok := false
			for _, a := range policy.AllowedTools {
				if a == tool.Name {
					ok = true
				}
			}
			if !ok {
				return Decision{Reason: "tool not in allowlist"}
			}
		}
	}
	if tool.Permission != "" {
		ok := false
		for _, p := range permissions {
			if p == tool.Permission {
				ok = true
			}
		}
		if !ok {
			return Decision{Reason: "missing permission: " + tool.Permission}
		}
	}
	req := tool.ApprovalRequired || tool.RiskLevel == contracts.RiskHigh || tool.RiskLevel == contracts.RiskCritical
	if policy != nil && policy.RequireApprovalForRisk != "" {
		order := map[contracts.RiskLevel]int{contracts.RiskLow: 0, contracts.RiskMedium: 1, contracts.RiskHigh: 2, contracts.RiskCritical: 3}
		if order[tool.RiskLevel] >= order[policy.RequireApprovalForRisk] {
			req = true
		}
	}
	return Decision{Allowed: true, RequiresApproval: req}
}
