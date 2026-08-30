package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/example/agent-foundation/pkg/contracts"
	"github.com/gin-gonic/gin"
)

const faqBusinessInstructions = `你是一个企业 FAQ 问答助手。
请优先基于提供的 FAQ 和已验证业务上下文回答用户问题，不要编造业务规则。
如果 FAQ 没有覆盖问题，请明确说明“暂未找到相关 FAQ”，并建议用户联系人工客服。
回答使用简洁、友好的中文。`

type FAQ struct {
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Keywords []string `json:"keywords,omitempty"`
}

type FAQStore struct {
	items []FAQ
}

func NewFAQStore() *FAQStore {
	return &FAQStore{items: []FAQ{
		{Question: "退款多久到账？", Answer: "通常退款会在 1-3 个工作日内到账。", Keywords: []string{"退款", "到账", "退钱"}},
		{Question: "如何修改收货地址？", Answer: "订单发货前可以修改收货地址，发货后需要联系人工客服处理。", Keywords: []string{"修改地址", "收货地址", "配送地址"}},
		{Question: "客服工作时间？", Answer: "人工客服工作时间为工作日 09:00-18:00。", Keywords: []string{"客服", "工作时间", "人工"}},
		{Question: "如何查询订单？", Answer: "你可以在订单页面查看物流和订单状态；如果无法找到订单，请联系人工客服。", Keywords: []string{"订单查询", "查询订单", "订单状态", "物流"}},
	}}
}

// Match returns the highest-scoring FAQ. It is intentionally small and deterministic;
// a production business service can replace it with a database or retrieval service.
func (s *FAQStore) Match(question string) *FAQ {
	question = strings.TrimSpace(strings.ToLower(question))
	if question == "" {
		return nil
	}
	var best *FAQ
	bestScore := 0
	for i := range s.items {
		score := 0
		faqQuestion := strings.TrimRight(strings.ToLower(s.items[i].Question), "？！?!")
		if strings.Contains(question, faqQuestion) {
			score += 3
		}
		for _, keyword := range s.items[i].Keywords {
			if strings.Contains(question, strings.ToLower(keyword)) {
				score++
			}
		}
		if score > bestScore {
			best = &s.items[i]
			bestScore = score
		}
	}
	return best
}

func (s *FAQStore) Context(matched *FAQ) string {
	if matched == nil {
		return "暂无与当前问题直接匹配的 FAQ。"
	}
	return fmt.Sprintf("匹配到的 FAQ：\n问题：%s\n答案：%s", matched.Question, matched.Answer)
}

type RuntimeClient struct {
	BaseURL string
	Client  *http.Client
}

func (c *RuntimeClient) RegisterTool(ctx context.Context, tool contracts.ToolDefinition) error {
	var response contracts.ToolDefinition
	return c.doJSON(ctx, http.MethodPost, "/v1/tools/register", tool, &response)
}

func (c *RuntimeClient) BindTool(ctx context.Context, agentID string, tool contracts.ToolDefinition) error {
	var response map[string]any
	return c.doJSON(ctx, http.MethodPost, "/v1/agents/"+url.PathEscape(agentID)+"/tools", map[string]string{"name": tool.Name, "version": tool.Version}, &response)
}

func (c *RuntimeClient) doJSON(ctx context.Context, method, path string, requestBody any, responseBody any) error {
	if strings.TrimSpace(c.BaseURL) == "" {
		return errors.New("agent runtime base URL is empty")
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("marshal runtime request: %w", err)
	}
	httpClient := c.Client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create runtime request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("call agent runtime: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		var detail map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&detail)
		return fmt.Errorf("agent runtime returned status %d: %v", resp.StatusCode, detail)
	}
	if responseBody != nil {
		if err := json.NewDecoder(resp.Body).Decode(responseBody); err != nil {
			return fmt.Errorf("decode runtime response (status %d): %w", resp.StatusCode, err)
		}
	}
	return nil
}

func (c *RuntimeClient) Run(ctx context.Context, req contracts.RunRequest) (*contracts.RunResult, error) {
	if strings.TrimSpace(c.BaseURL) == "" {
		return nil, errors.New("agent runtime base URL is empty")
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal runtime request: %w", err)
	}
	httpClient := c.Client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/v1/runs", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create runtime request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call agent runtime: %w", err)
	}
	defer resp.Body.Close()

	var result contracts.RunResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode runtime response (status %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		message := "agent runtime returned an error"
		if result.Error != nil {
			message = result.Error.Message
		}
		return nil, fmt.Errorf("%s (status %d)", message, resp.StatusCode)
	}
	return &result, nil
}

type AskRequest struct {
	UserID    string `json:"user_id" binding:"required"`
	SessionID string `json:"session_id,omitempty"`
	Question  string `json:"question" binding:"required"`
	UseTools  bool   `json:"use_tools,omitempty"`
}

type AskResponse struct {
	Answer     string              `json:"answer,omitempty"`
	RunID      string              `json:"run_id,omitempty"`
	SessionID  string              `json:"session_id,omitempty"`
	Status     contracts.RunStatus `json:"status,omitempty"`
	MatchedFAQ *FAQ                `json:"matched_faq,omitempty"`
	Usage      contracts.Usage     `json:"usage,omitempty"`
	Error      string              `json:"error,omitempty"`
}

type Server struct {
	Runtime               *RuntimeClient
	FAQs                  *FAQStore
	MaxRunDurationSeconds int
}

func (s *Server) maxRunDurationSeconds() int {
	if s.MaxRunDurationSeconds > 0 {
		return s.MaxRunDurationSeconds
	}
	// Keep manually-created Server values safe; production startup injects the
	// value from QA_RUN_MAX_DURATION_SECONDS.
	return 90
}

func (s *Server) Ask(c *gin.Context) {
	var input AskRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id and question are required", "details": err.Error()})
		return
	}
	input.Question = strings.TrimSpace(input.Question)
	if input.Question == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "question must not be empty"})
		return
	}

	matched := s.FAQs.Match(input.Question)
	if input.UseTools {
		// When testing tool calling, do not pre-resolve the FAQ locally. This
		// gives the model a reason to call faq_search through the Runtime.
		matched = nil
	}
	businessContext := s.FAQs.Context(matched)
	toolGuidance := ""
	if input.UseTools {
		businessContext = "请使用已注册的业务工具查询实时信息，不要凭空编造订单或客服数据。"
		toolGuidance = "可用工具：faq_search（查询 FAQ）、order_lookup（查询演示订单）、customer_service_hours（查询人工客服工作时间）。当问题需要实时业务数据时，请优先调用对应工具。"
	}
	runResult, err := s.Runtime.Run(c.Request.Context(), contracts.RunRequest{
		TenantID:      "demo-tenant",
		BusinessID:    "qa-demo",
		ApplicationID: "qa-business",
		AgentID:       "default",
		AgentVersion:  "v1",
		SessionID:     input.SessionID,
		UserID:        input.UserID,
		Input:         input.Question,
		Permissions:   []string{"faq.read", "order.read"},
		Prompt: &contracts.PromptInput{
			BusinessInstructions: faqBusinessInstructions,
			BusinessContext:      businessContext,
			ToolGuidance:         toolGuidance,
			Version:              "qa-demo-v1",
		},
		Context: []contracts.ContextBlock{{
			Name:    "faq_match",
			Content: businessContext,
			Trust:   contracts.TrustVerifiedData,
		}},
		ToolPolicy: func() *contracts.ToolPolicy {
			if !input.UseTools {
				return nil
			}
			return &contracts.ToolPolicy{AllowedTools: []string{"faq_search", "order_lookup", "customer_service_hours"}}
		}(),
		RunOptions: &contracts.RunOptions{MaxIterations: 5, MaxDurationSeconds: s.maxRunDurationSeconds()},
		Metadata: map[string]any{
			"demo":        true,
			"faq_matched": matched != nil,
		},
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, AskResponse{Error: err.Error()})
		return
	}

	status := http.StatusOK
	if runResult.Status == contracts.RunWaitingApproval {
		status = http.StatusAccepted
	}
	c.JSON(status, AskResponse{
		Answer:     runResult.FinalText,
		RunID:      runResult.RunID,
		SessionID:  runResult.SessionID,
		Status:     runResult.Status,
		MatchedFAQ: matched,
		Usage:      runResult.Usage,
		Error:      agentErrorMessage(runResult.Error),
	})
}

func agentErrorMessage(err *contracts.AgentError) string {
	if err == nil {
		return ""
	}
	if err.UserMessage != "" {
		return err.UserMessage
	}
	return err.Message
}

type FAQSearchRequest struct {
	Question string `json:"question"`
}

type OrderLookupRequest struct {
	OrderID string `json:"order_id"`
}

func (s *Server) FAQSearchTool(c *gin.Context) {
	var req FAQSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Question) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "question is required"})
		return
	}
	matched := s.FAQs.Match(req.Question)
	if matched == nil {
		c.JSON(http.StatusOK, gin.H{"matched": false, "question": req.Question, "message": "暂无匹配的 FAQ"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"matched": true, "question": matched.Question, "answer": matched.Answer})
}

func (s *Server) OrderLookupTool(c *gin.Context) {
	var req OrderLookupRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.OrderID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order_id is required"})
		return
	}
	orders := map[string]map[string]any{
		"ORDER-1001": {"order_id": "ORDER-1001", "status": "已发货", "物流": "顺丰速运 SF123456789", "message": "包裹预计明天送达"},
		"ORDER-1002": {"order_id": "ORDER-1002", "status": "待支付", "message": "订单尚未完成支付"},
	}
	order, ok := orders[strings.ToUpper(strings.TrimSpace(req.OrderID))]
	if !ok {
		c.JSON(http.StatusOK, gin.H{"found": false, "order_id": req.OrderID, "message": "未找到演示订单"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"found": true, "order": order})
}

func (s *Server) CustomerServiceHoursTool(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"business_days": "工作日", "hours": "09:00-18:00", "timezone": "Asia/Shanghai", "message": "人工客服工作时间为工作日 09:00-18:00"})
}

func NewToolDefinitions(baseURL string) []contracts.ToolDefinition {
	return []contracts.ToolDefinition{
		{Name: "faq_search", Version: "v1", Description: "根据用户问题查询企业 FAQ。", Protocol: "http", Endpoint: strings.TrimRight(baseURL, "/") + "/v1/tools/faq-search", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"question": map[string]any{"type": "string", "description": "用户的问题"}}, "required": []any{"question"}}, Permission: "faq.read", RiskLevel: contracts.RiskLow, Idempotency: contracts.IdempotentReadOnly, TimeoutMS: 3000, MaxOutputBytes: 32768, Enabled: true},
		{Name: "order_lookup", Version: "v1", Description: "查询演示订单的状态和物流信息。", Protocol: "http", Endpoint: strings.TrimRight(baseURL, "/") + "/v1/tools/order-lookup", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"order_id": map[string]any{"type": "string", "description": "订单号，例如 ORDER-1001"}}, "required": []any{"order_id"}}, Permission: "order.read", RiskLevel: contracts.RiskLow, Idempotency: contracts.IdempotentReadOnly, TimeoutMS: 3000, MaxOutputBytes: 32768, Enabled: true},
		{Name: "customer_service_hours", Version: "v1", Description: "查询人工客服工作时间。", Protocol: "http", Endpoint: strings.TrimRight(baseURL, "/") + "/v1/tools/customer-service-hours", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}, Permission: "faq.read", RiskLevel: contracts.RiskLow, Idempotency: contracts.IdempotentReadOnly, TimeoutMS: 3000, MaxOutputBytes: 32768, Enabled: true},
	}
}

func NewHTTPHandler(server *Server) http.Handler {
	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ready"}) })
	r.POST("/v1/ask", server.Ask)
	r.POST("/v1/tools/faq-search", server.FAQSearchTool)
	r.POST("/v1/tools/order-lookup", server.OrderLookupTool)
	r.POST("/v1/tools/customer-service-hours", server.CustomerServiceHoursTool)
	return r
}
