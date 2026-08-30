package model

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/example/agent-foundation/pkg/contracts"
	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
)

type Provider interface {
	Chat(context.Context, contracts.ChatRequest) (*contracts.ChatResponse, error)
	CountTokens(context.Context, contracts.TokenCountRequest) (int, error)
	Health(context.Context) error
}

// OpenAICompatible uses the official OpenAI Go SDK while keeping the runtime's
// provider contract independent from any particular model vendor.
//
// BaseURL should normally include the API prefix, for example:
//
//	https://api.openai.com/v1
//
// or an OpenAI-compatible endpoint such as:
//
//	http://localhost:8000/v1
type OpenAICompatible struct {
	BaseURL string
	APIKey  string
	Client  *http.Client

	mu  sync.Mutex
	sdk *openai.Client
}

func NewOpenAICompatible(baseURL, apiKey string, client *http.Client) *OpenAICompatible {
	return &OpenAICompatible{BaseURL: baseURL, APIKey: apiKey, Client: client}
}

func (p *OpenAICompatible) sdkClient() *openai.Client {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sdk != nil {
		return p.sdk
	}
	if p.Client == nil {
		p.Client = &http.Client{}
	}
	p.sdk = newOpenAIClient(p.BaseURL, p.APIKey, p.Client)
	return p.sdk
}

func newOpenAIClient(baseURL, apiKey string, client *http.Client) *openai.Client {
	opts := []option.RequestOption{option.WithHTTPClient(client)}
	if strings.TrimSpace(baseURL) != "" {
		opts = append(opts, option.WithBaseURL(strings.TrimRight(baseURL, "/")+"/"))
	}
	if apiKey != "" {
		opts = append(opts, option.WithAPIKey(apiKey))
	}
	clientValue := openai.NewClient(opts...)
	return &clientValue
}

func (p *OpenAICompatible) Chat(ctx context.Context, req contracts.ChatRequest) (*contracts.ChatResponse, error) {
	if strings.TrimSpace(p.BaseURL) == "" {
		return nil, fmt.Errorf("model provider is not configured")
	}
	params := openai.ChatCompletionNewParams{
		Model:    req.Model,
		Messages: toOpenAIMessages(req.Messages),
		Tools:    toOpenAITools(req.Tools),
	}
	if req.Temperature != 0 {
		params.Temperature = param.NewOpt(req.Temperature)
	}
	if req.MaxTokens > 0 {
		params.MaxTokens = param.NewOpt(int64(req.MaxTokens))
	}
	completion, err := p.sdkClient().Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, normalizeOpenAIError(err)
	}
	if len(completion.Choices) == 0 {
		return nil, fmt.Errorf("model returned no choices")
	}
	choice := completion.Choices[0]
	message := contracts.ChatMessage{Role: contracts.RoleAssistant, Content: choice.Message.Content}
	for _, call := range choice.Message.ToolCalls {
		if call.Type != "function" {
			continue
		}
		fn := call.AsFunction()
		message.ToolCalls = append(message.ToolCalls, contracts.ToolCall{ID: fn.ID, Name: fn.Function.Name, Arguments: fn.Function.Arguments})
	}
	return &contracts.ChatResponse{
		ID:           completion.ID,
		Model:        completion.Model,
		Message:      message,
		FinishReason: choice.FinishReason,
		Usage: contracts.Usage{
			PromptTokens:     int(completion.Usage.PromptTokens),
			CompletionTokens: int(completion.Usage.CompletionTokens),
			TotalTokens:      int(completion.Usage.TotalTokens),
		},
	}, nil
}

func toOpenAITools(tools []contracts.ToolDefinition) []openai.ChatCompletionToolUnionParam {
	out := make([]openai.ChatCompletionToolUnionParam, 0, len(tools))
	for _, tool := range tools {
		if tool.Name == "" {
			continue
		}
		parameters := openai.FunctionParameters(tool.InputSchema)
		if parameters == nil {
			parameters = openai.FunctionParameters{"type": "object"}
		}
		out = append(out, openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
			Name:        tool.Name,
			Description: param.NewOpt(tool.Description),
			Parameters:  parameters,
		}))
	}
	return out
}

func toOpenAIMessages(messages []contracts.ChatMessage) []openai.ChatCompletionMessageParamUnion {
	out := make([]openai.ChatCompletionMessageParamUnion, 0, len(messages))
	for _, message := range messages {
		switch message.Role {
		case contracts.RoleSystem, contracts.RoleInternal:
			out = append(out, openai.SystemMessage(message.Content))
		case contracts.RoleUser:
			out = append(out, openai.UserMessage(message.Content))
		case contracts.RoleAssistant:
			assistant := openai.ChatCompletionAssistantMessageParam{}
			if message.Content != "" {
				assistant.Content.OfString = param.NewOpt(message.Content)
			}
			for _, call := range message.ToolCalls {
				assistant.ToolCalls = append(assistant.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
					OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
						ID: call.ID,
						Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
							Name:      call.Name,
							Arguments: call.Arguments,
						},
					},
				})
			}
			out = append(out, openai.ChatCompletionMessageParamUnion{OfAssistant: &assistant})
		case contracts.RoleTool:
			out = append(out, openai.ToolMessage(message.Content, message.ToolCallID))
		default:
			out = append(out, openai.UserMessage(message.Content))
		}
	}
	return out
}

func normalizeOpenAIError(err error) error {
	var apiErr *openai.Error
	if errors.As(err, &apiErr) && apiErr != nil {
		return &HTTPError{StatusCode: apiErr.StatusCode, Body: apiErr.Error()}
	}
	return err
}

func (p *OpenAICompatible) CountTokens(ctx context.Context, req contracts.TokenCountRequest) (int, error) {
	_ = ctx
	n := 0
	for _, m := range req.Messages {
		n += (len([]rune(m.Content)) + 3) / 4
		for _, tc := range m.ToolCalls {
			n += (len(tc.Name) + len(tc.Arguments) + 8) / 4
		}
	}
	return n, nil
}

func (p *OpenAICompatible) Health(ctx context.Context) error {
	if strings.TrimSpace(p.BaseURL) == "" {
		return fmt.Errorf("model provider is not configured")
	}
	return nil
}

type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("model provider returned %d: %s", e.StatusCode, e.Body)
}

type MockProvider struct {
	Calls       int
	Responses   []contracts.ChatResponse
	DefaultText string
}

func (m *MockProvider) Chat(ctx context.Context, req contracts.ChatRequest) (*contracts.ChatResponse, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	m.Calls++
	if len(m.Responses) > 0 {
		r := m.Responses[0]
		m.Responses = m.Responses[1:]
		return &r, nil
	}
	text := m.DefaultText
	if text == "" {
		text = "Mock model completed the request."
	}
	return &contracts.ChatResponse{ID: fmt.Sprintf("mock-%d", m.Calls), Model: req.Model, Message: contracts.ChatMessage{Role: contracts.RoleAssistant, Content: text}, FinishReason: "stop", Usage: contracts.Usage{PromptTokens: estimate(req.Messages), CompletionTokens: (len([]rune(text)) + 3) / 4, TotalTokens: estimate(req.Messages) + (len([]rune(text))+3)/4}}, nil
}
func (m *MockProvider) CountTokens(ctx context.Context, req contracts.TokenCountRequest) (int, error) {
	return estimate(req.Messages), nil
}
func (m *MockProvider) Health(ctx context.Context) error { return nil }
func estimate(ms []contracts.ChatMessage) int {
	n := 0
	for _, m := range ms {
		n += (len([]rune(m.Content)) + 3) / 4
	}
	return n
}
