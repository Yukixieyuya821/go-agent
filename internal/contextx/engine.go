package contextx

import (
	"context"
	"fmt"
	"strings"

	"github.com/example/agent-foundation/pkg/contracts"
)

type Engine struct{}

func (Engine) Estimate(ctx context.Context, messages []contracts.Message, prompt *contracts.BuiltPrompt) (contracts.Usage, error) {
	_ = ctx
	n := prompt.PromptTokens
	for _, m := range messages {
		n += (len([]rune(m.Content)) + 3) / 4
		for _, tc := range m.ToolCalls {
			n += (len(tc.Name) + len(tc.Arguments) + 8) / 4
		}
	}
	return contracts.Usage{PromptTokens: n, TotalTokens: n}, nil
}
func (Engine) Compress(ctx context.Context, in contracts.CompressionInput) (*contracts.CompressionResult, error) {
	_ = ctx
	if in.MaxTokens <= 0 {
		return nil, fmt.Errorf("max tokens must be positive")
	}
	current := 0
	for _, m := range in.Messages {
		current += (len([]rune(m.Content)) + 3) / 4
	}
	if current <= in.MaxTokens {
		return &contracts.CompressionResult{Messages: in.Messages, EstimatedTokens: current}, nil
	}
	if len(in.Messages) < 3 {
		return nil, fmt.Errorf("context overflow cannot compress safely")
	}
	keep := []contracts.Message{}
	summary := []string{}
	for i, m := range in.Messages {
		isRecent := i >= len(in.Messages)-4
		if isRecent || m.Role == contracts.RoleSystem || m.Role == contracts.RoleUser {
			keep = append(keep, m)
		} else if m.Role == contracts.RoleAssistant && len(m.ToolCalls) > 0 { // keep paired tool chain
			if i+1 < len(in.Messages) && in.Messages[i+1].Role == contracts.RoleTool {
				summary = append(summary, "tool call "+m.ToolCalls[0].Name+" completed")
				continue
			}
			keep = append(keep, m)
		} else {
			summary = append(summary, strings.TrimSpace(m.Content))
		}
	}
	if len(summary) > 0 {
		keep = append([]contracts.Message{{ID: "summary", Role: contracts.RoleInternal, Content: "Summary of compressed history:\n" + strings.Join(summary, "\n")}}, keep...)
	}
	for _, m := range keep {
		if m.Role == contracts.RoleTool && m.ToolCallID == "" {
			return nil, fmt.Errorf("compression produced orphan tool result")
		}
	}
	n := 0
	for _, m := range keep {
		n += (len([]rune(m.Content)) + 3) / 4
	}
	return &contracts.CompressionResult{Messages: keep, Summary: strings.Join(summary, "\n"), Compressed: true, EstimatedTokens: n}, nil
}
