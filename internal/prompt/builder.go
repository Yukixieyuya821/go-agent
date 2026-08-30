package prompt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/example/agent-foundation/pkg/contracts"
)

type Builder struct{ PlatformGuardrails, RuntimeContract string }

func (b Builder) Build(ctx context.Context, in contracts.PromptBuildInput) (*contracts.BuiltPrompt, error) {
	_ = ctx
	blocks := []contracts.PromptBlock{}
	add := func(layer contracts.PromptLayer, source, version string, trust contracts.TrustLevel, content string, sensitive bool) {
		if strings.TrimSpace(content) != "" {
			blocks = append(blocks, contracts.PromptBlock{Layer: layer, Source: source, Version: version, Trust: trust, Content: content, Sensitive: sensitive})
		}
	}
	add(contracts.LayerPlatformGuardrails, "platform", in.Agent.Version, contracts.TrustSystem, b.PlatformGuardrails, false)
	add(contracts.LayerRuntimeContract, "runtime", in.Agent.Version, contracts.TrustSystem, b.RuntimeContract, false)
	add(contracts.LayerAgentInstruction, "agent", in.Agent.Version, contracts.TrustBusiness, in.Agent.PromptPolicy.AgentInstruction, false)
	if in.Request.Prompt != nil {
		p := in.Request.Prompt
		add(contracts.LayerBusinessInstructions, "request", p.Version, contracts.TrustBusiness, p.BusinessInstructions, false)
		add(contracts.LayerBusinessContext, "request", p.Version, contracts.TrustVerifiedData, p.BusinessContext, false)
		add(contracts.LayerMemoryContext, "request", p.Version, contracts.TrustRetrieved, p.MemoryContext, true)
		add(contracts.LayerToolGuidance, "request", p.Version, contracts.TrustBusiness, p.ToolGuidance, false)
	}
	for _, c := range in.Request.Context {
		add(contracts.LayerBusinessContext, c.Name, "", c.Trust, c.Content, c.Sensitive)
	}
	state, _ := json.Marshal(in.TaskState)
	if string(state) != "{}" {
		add(contracts.LayerTaskState, "runtime", "", contracts.TrustVerifiedData, string(state), false)
	}
	api := []contracts.ChatMessage{}
	// Keep all platform/runtime/business instructions in one leading system
	// message. Some OpenAI-compatible chat templates accept only one system
	// message and require it to be the first message in the conversation.
	if len(blocks) > 0 {
		var system strings.Builder
		for i, bl := range blocks {
			if i > 0 {
				system.WriteString("\n\n")
			}
			fmt.Fprintf(&system, "[%s]\n%s", bl.Layer, limit(bl.Content, bl.MaxLength))
		}
		api = append(api, contracts.ChatMessage{Role: contracts.RoleSystem, Content: system.String()})
	}
	for _, m := range in.Messages {
		api = append(api, contracts.ChatMessage{Role: m.Role, Content: m.Content, Name: m.Name, ToolCallID: m.ToolCallID, ToolCalls: m.ToolCalls})
	}
	if in.Request.Input != "" {
		if len(in.Messages) == 0 || in.Messages[len(in.Messages)-1].Role != contracts.RoleUser || in.Messages[len(in.Messages)-1].Content != in.Request.Input {
			api = append(api, contracts.ChatMessage{Role: contracts.RoleUser, Content: in.Request.Input})
		}
	}
	canonical, _ := json.Marshal(struct {
		Blocks   []contracts.PromptBlock
		Messages []contracts.ChatMessage
	}{blocks, api})
	sum := sha256.Sum256(canonical)
	return &contracts.BuiltPrompt{Messages: api, Blocks: blocks, Version: in.Agent.PromptPolicy.Version, Hash: hex.EncodeToString(sum[:]), PromptTokens: estimate(api)}, nil
}
func limit(s string, n int) string {
	if n <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
func estimate(ms []contracts.ChatMessage) int {
	n := 0
	for _, m := range ms {
		n += (len([]rune(m.Content)) + 3) / 4
	}
	return n
}
