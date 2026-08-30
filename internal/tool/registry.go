package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/example/agent-foundation/internal/permission"
	"github.com/example/agent-foundation/pkg/contracts"
)

type Registry struct {
	mu       sync.RWMutex
	tools    map[string]contracts.ToolDefinition
	bindings map[string]map[string]bool
}

func NewRegistry() *Registry {
	return &Registry{tools: map[string]contracts.ToolDefinition{}, bindings: map[string]map[string]bool{}}
}
func key(name, version string) string { return name + "@" + version }
func (r *Registry) Register(ctx context.Context, t contracts.ToolDefinition) error {
	_ = ctx
	if t.Name == "" || t.Version == "" {
		return fmt.Errorf("tool name and version are required")
	}
	if t.Protocol == "" {
		t.Protocol = "http"
	}
	t.Protocol = strings.ToLower(strings.TrimSpace(t.Protocol))
	switch t.Protocol {
	case "http":
		if strings.TrimSpace(t.Endpoint) == "" {
			return fmt.Errorf("HTTP tool endpoint is required")
		}
	case "mcp":
		if t.MCP == nil {
			return fmt.Errorf("MCP tool configuration is required")
		}
		transport := strings.ToLower(strings.TrimSpace(t.MCP.Transport))
		if transport == "" {
			transport = "streamable_http"
		}
		switch transport {
		case "streamable_http", "sse":
			if strings.TrimSpace(t.Endpoint) == "" {
				return fmt.Errorf("MCP %s endpoint is required", transport)
			}
		case "stdio":
			if strings.TrimSpace(t.MCP.Command) == "" {
				return fmt.Errorf("MCP stdio command is required")
			}
		default:
			return fmt.Errorf("unsupported MCP transport %q", t.MCP.Transport)
		}
		t.MCP.Transport = transport
	default:
		return fmt.Errorf("unsupported tool protocol %q", t.Protocol)
	}
	if t.TimeoutMS <= 0 {
		t.TimeoutMS = 3000
	}
	if t.MaxOutputBytes <= 0 {
		t.MaxOutputBytes = 32768
	}
	if t.RiskLevel == "" {
		t.RiskLevel = contracts.RiskLow
	}
	if t.Idempotency == "" {
		t.Idempotency = contracts.IdempotentNon
	}
	if t.ID == "" {
		t.ID = key(t.Name, t.Version)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools[key(t.Name, t.Version)] = t
	return nil
}
func (r *Registry) Get(ctx context.Context, name, version string) (*contracts.ToolDefinition, error) {
	_ = ctx
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[key(name, version)]
	if !ok {
		return nil, fmt.Errorf("tool %s@%s not found", name, version)
	}
	return &t, nil
}
func (r *Registry) List(ctx context.Context) ([]contracts.ToolDefinition, error) {
	_ = ctx
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]contracts.ToolDefinition, 0, len(r.tools))
	for _, t := range r.tools {
		out = append(out, t)
	}
	return out, nil
}
func (r *Registry) Update(ctx context.Context, t contracts.ToolDefinition) error {
	return r.Register(ctx, t)
}
func (r *Registry) Delete(ctx context.Context, id string) error {
	_ = ctx
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, t := range r.tools {
		if t.ID == id || t.Name == id {
			delete(r.tools, k)
			for agent := range r.bindings {
				delete(r.bindings[agent], k)
			}
			return nil
		}
	}
	return fmt.Errorf("tool %s not found", id)
}
func (r *Registry) Bind(agentID, name, version string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tools[key(name, version)]; !ok {
		return fmt.Errorf("tool not found")
	}
	if r.bindings[agentID] == nil {
		r.bindings[agentID] = map[string]bool{}
	}
	r.bindings[agentID][key(name, version)] = true
	return nil
}
func (r *Registry) Unbind(agentID, name, version string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bindings[agentID] != nil {
		delete(r.bindings[agentID], key(name, version))
	}
}
func (r *Registry) IsBound(agentID, name, version string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.bindings[agentID] != nil && r.bindings[agentID][key(name, version)]
}

// ListBound returns the tool definitions currently bound to an agent.
// The returned definitions are copies and safe for callers to enrich or serialize.
func (r *Registry) ListBound(agentID string) []contracts.ToolDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	bound := r.bindings[agentID]
	if len(bound) == 0 {
		return nil
	}
	out := make([]contracts.ToolDefinition, 0, len(bound))
	for toolKey := range bound {
		if t, ok := r.tools[toolKey]; ok && t.Enabled {
			out = append(out, t)
		}
	}
	return out
}

type Executor struct{ Client *http.Client }

func (e Executor) Execute(ctx context.Context, call contracts.ToolCall, t contracts.ToolDefinition, runCtx RunContext) (*contracts.ToolResult, error) {
	if runCtx.PermissionDecision.Allowed == false {
		return nil, fmt.Errorf("tool not authorized: %s", runCtx.PermissionDecision.Reason)
	}
	switch strings.ToLower(strings.TrimSpace(t.Protocol)) {
	case "http":
		return e.executeHTTP(ctx, call, t, runCtx)
	case "mcp":
		return e.executeMCP(ctx, call, t, runCtx)
	default:
		return nil, fmt.Errorf("unsupported tool protocol %q", t.Protocol)
	}
}

func (e Executor) executeHTTP(ctx context.Context, call contracts.ToolCall, t contracts.ToolDefinition, runCtx RunContext) (*contracts.ToolResult, error) {
	if t.InputSchema != nil {
		var v any
		if err := json.Unmarshal([]byte(call.Arguments), &v); err != nil {
			return nil, fmt.Errorf("invalid tool arguments: %w", err)
		}
	}
	payload := []byte(call.Arguments)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", runCtx.TenantID)
	req.Header.Set("X-Business-ID", runCtx.BusinessID)
	req.Header.Set("X-Run-ID", runCtx.RunID)
	req.Header.Set("X-Idempotency-Key", runCtx.IdempotencyKey)
	client := e.Client
	if client == nil {
		client = http.DefaultClient
	}
	timeout := time.Duration(t.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	cctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	req = req.WithContext(cctx)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(t.MaxOutputBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > t.MaxOutputBytes {
		return nil, fmt.Errorf("tool result exceeds %d bytes", t.MaxOutputBytes)
	}
	result := &contracts.ToolResult{ToolCallID: call.ID, Name: call.Name, Content: string(raw)}
	if resp.StatusCode >= 400 {
		result.IsError = true
		return result, fmt.Errorf("tool returned HTTP %d", resp.StatusCode)
	}
	return result, nil
}

func validateSchema(value any, schema map[string]any, path string) error {
	if typ, ok := schema["type"].(string); ok {
		valid := true
		switch typ {
		case "object":
			_, valid = value.(map[string]any)
		case "array":
			_, valid = value.([]any)
		case "string":
			_, valid = value.(string)
		case "number":
			_, valid = value.(float64)
		case "integer":
			f, ok := value.(float64)
			valid = ok && f == float64(int64(f))
		case "boolean":
			_, valid = value.(bool)
		}
		if !valid {
			return fmt.Errorf("%s must be %s", path, typ)
		}
	}
	if required, ok := schema["required"].([]any); ok {
		obj, _ := value.(map[string]any)
		for _, raw := range required {
			name, _ := raw.(string)
			if _, exists := obj[name]; !exists {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
	}
	if props, ok := schema["properties"].(map[string]any); ok {
		obj, _ := value.(map[string]any)
		for name, raw := range props {
			if child, exists := obj[name]; exists {
				if childSchema, ok := raw.(map[string]any); ok {
					if err := validateSchema(child, childSchema, path+"."+name); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

type RunContext struct {
	RunID, TenantID, BusinessID, IdempotencyKey string
	PermissionDecision                          permission.Decision
}
