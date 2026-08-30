package contracts

import "time"

type RunStatus string

const (
	RunPending         RunStatus = "PENDING"
	RunRunning         RunStatus = "RUNNING"
	RunWaitingApproval RunStatus = "WAITING_APPROVAL"
	RunPaused          RunStatus = "PAUSED"
	RunCompleted       RunStatus = "COMPLETED"
	RunFailed          RunStatus = "FAILED"
	RunCancelled       RunStatus = "CANCELLED"
	RunBudgetExceeded  RunStatus = "BUDGET_EXCEEDED"
)

type MessageRole string

const (
	RoleSystem    MessageRole = "system"
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleTool      MessageRole = "tool"
	RoleInternal  MessageRole = "internal"
)

type TrustLevel string

const (
	TrustSystem       TrustLevel = "system"
	TrustBusiness     TrustLevel = "business"
	TrustVerifiedData TrustLevel = "verified_data"
	TrustRetrieved    TrustLevel = "retrieved"
	TrustUntrusted    TrustLevel = "untrusted"
)

type PromptLayer string

const (
	LayerPlatformGuardrails   PromptLayer = "platform_guardrails"
	LayerRuntimeContract      PromptLayer = "runtime_contract"
	LayerAgentInstruction     PromptLayer = "agent_instruction"
	LayerBusinessInstructions PromptLayer = "business_instructions"
	LayerBusinessContext      PromptLayer = "business_context"
	LayerMemoryContext        PromptLayer = "memory_context"
	LayerTaskState            PromptLayer = "task_state"
	LayerToolGuidance         PromptLayer = "tool_guidance"
	LayerRuntimeMetadata      PromptLayer = "runtime_metadata"
)

type RiskLevel string

const (
	RiskLow      RiskLevel = "low"
	RiskMedium   RiskLevel = "medium"
	RiskHigh     RiskLevel = "high"
	RiskCritical RiskLevel = "critical"
)

type Idempotency string

const (
	IdempotentReadOnly Idempotency = "read_only"
	IdempotentSafe     Idempotency = "idempotent"
	IdempotentNon      Idempotency = "non_idempotent"
)

type ApprovalStatus string

const (
	ApprovalPending  ApprovalStatus = "PENDING"
	ApprovalApproved ApprovalStatus = "APPROVED"
	ApprovalRejected ApprovalStatus = "REJECTED"
	ApprovalExpired  ApprovalStatus = "EXPIRED"
)

type PromptInput struct {
	BusinessInstructions string `json:"business_instructions,omitempty"`
	BusinessContext      string `json:"business_context,omitempty"`
	MemoryContext        string `json:"memory_context,omitempty"`
	ToolGuidance         string `json:"tool_guidance,omitempty"`
	Version              string `json:"version,omitempty"`
}
type ContextBlock struct {
	Name      string     `json:"name,omitempty"`
	Content   string     `json:"content"`
	Trust     TrustLevel `json:"trust,omitempty"`
	MaxTokens int        `json:"max_tokens,omitempty"`
	Sensitive bool       `json:"sensitive,omitempty"`
}
type ToolPolicy struct {
	AllowedTools           []string  `json:"allowed_tools,omitempty"`
	DeniedTools            []string  `json:"denied_tools,omitempty"`
	RequireApprovalForRisk RiskLevel `json:"require_approval_for_risk,omitempty"`
	MaxOutputBytes         int       `json:"max_output_bytes,omitempty"`
}
type MemoryPolicy struct {
	Namespace     string `json:"namespace,omitempty"`
	SearchEnabled bool   `json:"search_enabled,omitempty"`
	SaveEnabled   bool   `json:"save_enabled,omitempty"`
	MaxRecords    int    `json:"max_records,omitempty"`
}
type RunOptions struct {
	MaxIterations      int  `json:"max_iterations,omitempty"`
	MaxDurationSeconds int  `json:"max_duration_seconds,omitempty"`
	MaxToolCalls       int  `json:"max_tool_calls,omitempty"`
	MaxInputTokens     int  `json:"max_input_tokens,omitempty"`
	MaxOutputTokens    int  `json:"max_output_tokens,omitempty"`
	Async              bool `json:"async,omitempty"`
}
type RunRequest struct {
	TenantID       string         `json:"tenant_id"`
	BusinessID     string         `json:"business_id"`
	ApplicationID  string         `json:"application_id"`
	AgentID        string         `json:"agent_id"`
	AgentVersion   string         `json:"agent_version,omitempty"`
	SessionID      string         `json:"session_id,omitempty"`
	UserID         string         `json:"user_id"`
	OperatorID     string         `json:"operator_id,omitempty"`
	Input          string         `json:"input"`
	Prompt         *PromptInput   `json:"prompt,omitempty"`
	Context        []ContextBlock `json:"context,omitempty"`
	Permissions    []string       `json:"permissions,omitempty"`
	ToolPolicy     *ToolPolicy    `json:"tool_policy,omitempty"`
	MemoryPolicy   *MemoryPolicy  `json:"memory_policy,omitempty"`
	RunOptions     *RunOptions    `json:"run_options,omitempty"`
	IdempotencyKey string         `json:"idempotency_key,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
}
type RunResult struct {
	RunID           string           `json:"run_id"`
	SessionID       string           `json:"session_id"`
	Status          RunStatus        `json:"status"`
	FinalText       string           `json:"final_text,omitempty"`
	StructuredData  map[string]any   `json:"structured_data,omitempty"`
	PendingApproval *ApprovalRequest `json:"pending_approval,omitempty"`
	TaskState       TaskState        `json:"task_state"`
	Usage           Usage            `json:"usage"`
	Error           *AgentError      `json:"error,omitempty"`
}
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
type ToolResult struct {
	ToolCallID string         `json:"tool_call_id"`
	Name       string         `json:"name,omitempty"`
	Content    string         `json:"content"`
	IsError    bool           `json:"is_error,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}
type Message struct {
	ID         string         `json:"id"`
	SessionID  string         `json:"session_id"`
	RunID      string         `json:"run_id,omitempty"`
	Role       MessageRole    `json:"role"`
	Content    string         `json:"content,omitempty"`
	Name       string         `json:"name,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall     `json:"tool_calls,omitempty"`
	Provider   string         `json:"provider,omitempty"`
	Model      string         `json:"model,omitempty"`
	Usage      *Usage         `json:"usage,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}
type AgentDefinition struct {
	AgentID          string           `json:"agent_id"`
	Version          string           `json:"version"`
	Name             string           `json:"name"`
	Description      string           `json:"description,omitempty"`
	ModelPolicy      ModelPolicy      `json:"model_policy"`
	PromptPolicy     PromptPolicy     `json:"prompt_policy"`
	ContextPolicy    ContextPolicy    `json:"context_policy"`
	MemoryPolicy     MemoryPolicy     `json:"memory_policy"`
	ToolPolicy       ToolPolicy       `json:"tool_policy"`
	PermissionPolicy PermissionPolicy `json:"permission_policy"`
	RecoveryPolicy   RecoveryPolicy   `json:"recovery_policy"`
	OutputSchema     map[string]any   `json:"output_schema,omitempty"`
	Enabled          bool             `json:"enabled"`
}
type ModelPolicy struct {
	Provider         string  `json:"provider,omitempty"`
	Model            string  `json:"model,omitempty"`
	FallbackProvider string  `json:"fallback_provider,omitempty"`
	FallbackModel    string  `json:"fallback_model,omitempty"`
	Temperature      float64 `json:"temperature,omitempty"`
}
type PromptPolicy struct {
	PlatformGuardrails string `json:"platform_guardrails,omitempty"`
	RuntimeContract    string `json:"runtime_contract,omitempty"`
	AgentInstruction   string `json:"agent_instruction,omitempty"`
	Version            string `json:"version,omitempty"`
}
type ContextPolicy struct {
	MaxInputTokens       int     `json:"max_input_tokens,omitempty"`
	CompressionEnabled   bool    `json:"compression_enabled,omitempty"`
	CompressionThreshold float64 `json:"compression_threshold,omitempty"`
	ProtectRecentTokens  int     `json:"protect_recent_tokens,omitempty"`
}
type PermissionPolicy struct {
	Required []string `json:"required,omitempty"`
	Denied   []string `json:"denied,omitempty"`
}
type RecoveryPolicy struct {
	MaxModelRetries  int `json:"max_model_retries,omitempty"`
	MaxToolRetries   int `json:"max_tool_retries,omitempty"`
	MaxContinuations int `json:"max_continuations,omitempty"`
}
type TaskState struct {
	Goal           string            `json:"goal,omitempty"`
	Todos          []string          `json:"todos,omitempty"`
	CompletedSteps []string          `json:"completed_steps,omitempty"`
	PendingSteps   []string          `json:"pending_steps,omitempty"`
	KeyFacts       map[string]string `json:"key_facts,omitempty"`
	Constraints    []string          `json:"constraints,omitempty"`
	ApprovalState  string            `json:"approval_state,omitempty"`
	Extensions     map[string]any    `json:"extensions,omitempty"`
}
type MemoryRecord struct {
	ID         string         `json:"id"`
	TenantID   string         `json:"tenant_id"`
	BusinessID string         `json:"business_id"`
	AgentID    string         `json:"agent_id"`
	Namespace  string         `json:"namespace"`
	Content    string         `json:"content"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}
type ToolDefinition struct {
	ID               string         `json:"id,omitempty"`
	Name             string         `json:"name"`
	Version          string         `json:"version"`
	Description      string         `json:"description,omitempty"`
	Protocol         string         `json:"protocol"`
	Endpoint         string         `json:"endpoint,omitempty"`
	InputSchema      map[string]any `json:"input_schema,omitempty"`
	OutputSchema     map[string]any `json:"output_schema,omitempty"`
	Permission       string         `json:"permission,omitempty"`
	RiskLevel        RiskLevel      `json:"risk_level,omitempty"`
	Idempotency      Idempotency    `json:"idempotency,omitempty"`
	TimeoutMS        int            `json:"timeout_ms,omitempty"`
	RetryPolicy      string         `json:"retry_policy,omitempty"`
	MaxOutputBytes   int            `json:"max_output_bytes,omitempty"`
	AuditRequired    bool           `json:"audit_required,omitempty"`
	ApprovalRequired bool           `json:"approval_required,omitempty"`
	Enabled          bool           `json:"enabled"`
	MCP              *MCPToolConfig `json:"mcp,omitempty"`
}

// MCPToolConfig describes how the runtime reaches the remote MCP server.
// ToolDefinition.Name is the name exposed to the model; ToolName allows the
// business registry to use a different name on the MCP server.
type MCPToolConfig struct {
	Transport  string            `json:"transport,omitempty"` // streamable_http, sse, stdio
	ToolName   string            `json:"tool_name,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Command    string            `json:"command,omitempty"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	WorkingDir string            `json:"working_dir,omitempty"`
	MaxRetries int               `json:"max_retries,omitempty"`
}
type ApprovalRequest struct {
	ID          string         `json:"id"`
	RunID       string         `json:"run_id"`
	ToolCallID  string         `json:"tool_call_id"`
	ToolName    string         `json:"tool_name"`
	Arguments   string         `json:"arguments"`
	Status      ApprovalStatus `json:"status"`
	RequestedBy string         `json:"requested_by,omitempty"`
	ExpiresAt   time.Time      `json:"expires_at"`
	DecidedBy   string         `json:"decided_by,omitempty"`
	DecidedAt   *time.Time     `json:"decided_at,omitempty"`
	Reason      string         `json:"reason,omitempty"`
}
type AgentError struct {
	Code             string         `json:"code"`
	Category         string         `json:"category"`
	Message          string         `json:"message"`
	UserMessage      string         `json:"user_message,omitempty"`
	Retryable        bool           `json:"retryable"`
	RetryAfter       int            `json:"retry_after,omitempty"`
	ShouldCompress   bool           `json:"should_compress,omitempty"`
	ShouldFallback   bool           `json:"should_fallback,omitempty"`
	RequiresApproval bool           `json:"requires_approval,omitempty"`
	Details          map[string]any `json:"details,omitempty"`
}
type RecoveryDecision struct {
	Action string        `json:"action"`
	Delay  time.Duration `json:"delay,omitempty"`
	Reason string        `json:"reason,omitempty"`
}
type Usage struct {
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	TotalTokens      int     `json:"total_tokens"`
	EstimatedCost    float64 `json:"estimated_cost,omitempty"`
}
type RunEvent struct {
	ID        string    `json:"id"`
	RunID     string    `json:"run_id"`
	Type      string    `json:"type"`
	Data      any       `json:"data,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
type Run struct {
	ID               string           `json:"run_id"`
	SessionID        string           `json:"session_id"`
	TenantID         string           `json:"tenant_id"`
	BusinessID       string           `json:"business_id"`
	ApplicationID    string           `json:"application_id,omitempty"`
	AgentID          string           `json:"agent_id"`
	AgentVersion     string           `json:"agent_version"`
	Status           RunStatus        `json:"status"`
	Input            string           `json:"input"`
	FinalOutput      string           `json:"final_output,omitempty"`
	CurrentIteration int              `json:"current_iteration"`
	ModelCalls       int              `json:"model_calls"`
	ToolCalls        int              `json:"tool_calls"`
	PromptVersion    string           `json:"prompt_version,omitempty"`
	PromptHash       string           `json:"prompt_hash,omitempty"`
	Usage            Usage            `json:"usage"`
	Cost             float64          `json:"cost,omitempty"`
	Error            *AgentError      `json:"error,omitempty"`
	StartedAt        time.Time        `json:"started_at"`
	CompletedAt      *time.Time       `json:"completed_at,omitempty"`
	TaskState        TaskState        `json:"task_state"`
	PendingApproval  *ApprovalRequest `json:"pending_approval,omitempty"`
}
type Session struct {
	ID              string         `json:"session_id"`
	TenantID        string         `json:"tenant_id"`
	BusinessID      string         `json:"business_id"`
	AgentID         string         `json:"agent_id"`
	AgentVersion    string         `json:"agent_version"`
	UserID          string         `json:"user_id,omitempty"`
	Status          string         `json:"status"`
	ParentSessionID string         `json:"parent_session_id,omitempty"`
	CurrentRunID    string         `json:"current_run_id,omitempty"`
	Metadata        map[string]any `json:"metadata,omitempty"`
	Revision        int64          `json:"revision"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}
type ChatMessage struct {
	Role       MessageRole `json:"role"`
	Content    string      `json:"content,omitempty"`
	Name       string      `json:"name,omitempty"`
	ToolCallID string      `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`
}
type ChatRequest struct {
	Model       string           `json:"model"`
	Messages    []ChatMessage    `json:"messages"`
	Tools       []ToolDefinition `json:"tools,omitempty"`
	Temperature float64          `json:"temperature,omitempty"`
	MaxTokens   int              `json:"max_tokens,omitempty"`
}
type ChatResponse struct {
	ID           string      `json:"id"`
	Model        string      `json:"model"`
	Message      ChatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
	Usage        Usage       `json:"usage"`
}
type ChatEvent struct {
	Delta     string     `json:"delta,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	Done      bool       `json:"done,omitempty"`
}
type TokenCountRequest struct {
	Messages []ChatMessage `json:"messages"`
}
type PromptBlock struct {
	Layer     PromptLayer `json:"layer"`
	Source    string      `json:"source,omitempty"`
	Version   string      `json:"version,omitempty"`
	Trust     TrustLevel  `json:"trust_level"`
	Content   string      `json:"content"`
	MaxLength int         `json:"max_length,omitempty"`
	Sensitive bool        `json:"sensitive,omitempty"`
}
type PromptBuildInput struct {
	Request   RunRequest      `json:"request"`
	Agent     AgentDefinition `json:"agent"`
	Messages  []Message       `json:"messages"`
	TaskState TaskState       `json:"task_state"`
	Memory    []MemoryRecord  `json:"memory,omitempty"`
}
type BuiltPrompt struct {
	Messages     []ChatMessage `json:"messages"`
	Blocks       []PromptBlock `json:"blocks"`
	Version      string        `json:"version"`
	Hash         string        `json:"hash"`
	PromptTokens int           `json:"prompt_tokens"`
}
type CompressionInput struct {
	Messages            []Message `json:"messages"`
	MaxTokens           int       `json:"max_tokens"`
	ProtectRecentTokens int       `json:"protect_recent_tokens"`
	TaskState           TaskState `json:"task_state"`
}
type CompressionResult struct {
	Messages        []Message `json:"messages"`
	Summary         string    `json:"summary,omitempty"`
	Compressed      bool      `json:"compressed"`
	EstimatedTokens int       `json:"estimated_tokens"`
}
type AgentOutput struct {
	Text           string         `json:"text"`
	StructuredData map[string]any `json:"structured_data,omitempty"`
}
type CompletionDecision struct {
	Complete bool   `json:"complete"`
	Reason   string `json:"reason,omitempty"`
}
