package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"unicode/utf8"

	"github.com/example/agent-foundation/internal/config"
	"github.com/example/agent-foundation/internal/model"
	runtimepkg "github.com/example/agent-foundation/internal/runtime"
	"github.com/example/agent-foundation/pkg/contracts"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	gin.SetMode(cfg.GinMode)

	var provider model.Provider = &model.MockProvider{}
	if cfg.ModelBaseURL != "" {
		provider = model.NewOpenAICompatible(cfg.ModelBaseURL, cfg.ModelAPIKey, &http.Client{Timeout: cfg.ModelRequestTimeout})
	}

	rt := runtimepkg.New(cfg, provider)
	rt.RegisterAgent(contracts.AgentDefinition{
		AgentID: "default", Version: "v1", Name: "Default Agent", Enabled: true,
		ModelPolicy:    contracts.ModelPolicy{Model: cfg.ModelName},
		PromptPolicy:   contracts.PromptPolicy{Version: "v1", AgentInstruction: "Solve the user's request using the available authorized tools."},
		ContextPolicy:  contracts.ContextPolicy{MaxInputTokens: cfg.MaxInputTokens, CompressionEnabled: cfg.CompressionEnabled, CompressionThreshold: cfg.CompressionThreshold, ProtectRecentTokens: cfg.ProtectRecentTokens},
		RecoveryPolicy: contracts.RecoveryPolicy{MaxModelRetries: 3, MaxToolRetries: 2, MaxContinuations: 3},
	})

	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		if err := provider.Health(c); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready", "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})
	r.GET("/metrics", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/plain; version=0.0.4", []byte("# HELP agent_runtime_up Agent runtime availability\n# TYPE agent_runtime_up gauge\nagent_runtime_up 1\n"))
	})

	v1 := r.Group("/v1")
	v1.POST("/runs", func(c *gin.Context) {
		var req contracts.RunRequest
		if err := bindUTF8JSON(c, &req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": err.Error()}})
			return
		}
		res, err := rt.Run(c, req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_request", "message": err.Error()}})
			return
		}
		code := http.StatusOK
		if res.Status == contracts.RunWaitingApproval {
			code = http.StatusAccepted
		}
		c.JSON(code, res)
	})
	v1.GET("/runs/:run_id", func(c *gin.Context) {
		run, err := rt.GetRun(c, c.Param("run_id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "not_found", "message": err.Error()}})
			return
		}
		c.JSON(http.StatusOK, run)
	})
	v1.POST("/runs/:run_id/cancel", func(c *gin.Context) {
		if err := rt.Cancel(c, c.Param("run_id")); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "not_found", "message": err.Error()}})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"run_id": c.Param("run_id"), "status": "cancellation_requested"})
	})
	v1.GET("/runs/:run_id/events", func(c *gin.Context) {
		events := rt.Events(c.Param("run_id"))
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		for _, event := range events {
			data, _ := json.Marshal(event.Data)
			_, _ = c.Writer.WriteString("id: " + event.ID + "\n")
			_, _ = c.Writer.WriteString("event: " + event.Type + "\n")
			_, _ = c.Writer.WriteString("data: " + string(data) + "\n\n")
			c.Writer.Flush()
		}
	})

	v1.POST("/sessions", func(c *gin.Context) {
		var req struct {
			TenantID     string         `json:"tenant_id"`
			BusinessID   string         `json:"business_id"`
			AgentID      string         `json:"agent_id"`
			AgentVersion string         `json:"agent_version"`
			UserID       string         `json:"user_id"`
			Metadata     map[string]any `json:"metadata,omitempty"`
		}
		if err := bindUTF8JSON(c, &req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		s, err := rt.CreateSession(c, contracts.RunRequest{TenantID: req.TenantID, BusinessID: req.BusinessID, AgentID: req.AgentID, AgentVersion: req.AgentVersion, UserID: req.UserID, Metadata: req.Metadata})
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, s)
	})
	v1.GET("/sessions", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"sessions": rt.Sessions()}) })
	v1.GET("/sessions/:session_id", func(c *gin.Context) {
		s, ok := rt.GetSession(c.Param("session_id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		c.JSON(http.StatusOK, s)
	})
	v1.POST("/sessions/:session_id/reset", func(c *gin.Context) {
		if !rt.ResetSession(c.Param("session_id")) {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "reset"})
	})
	v1.GET("/sessions/:session_id/messages", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"messages": rt.Messages(c.Param("session_id"))}) })

	v1.POST("/tools/register", func(c *gin.Context) {
		var t contracts.ToolDefinition
		if err := bindUTF8JSON(c, &t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := rt.Tools().Register(c, t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, t)
	})
	v1.GET("/tools", func(c *gin.Context) { ts, _ := rt.Tools().List(c); c.JSON(http.StatusOK, gin.H{"tools": ts}) })
	v1.PUT("/tools/:tool_id", func(c *gin.Context) {
		var t contracts.ToolDefinition
		if err := bindUTF8JSON(c, &t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		t.ID = c.Param("tool_id")
		if err := rt.Tools().Update(c, t); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, t)
	})
	v1.DELETE("/tools/:tool_id", func(c *gin.Context) {
		if err := rt.Tools().Delete(c, c.Param("tool_id")); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
	})
	v1.GET("/tools/:tool_id", func(c *gin.Context) {
		for _, t := range mustTools(rt) {
			if t.ID == c.Param("tool_id") || t.Name == c.Param("tool_id") {
				c.JSON(http.StatusOK, t)
				return
			}
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "tool not found"})
	})
	v1.POST("/agents/:agent_id/tools", func(c *gin.Context) {
		var req struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := bindUTF8JSON(c, &req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err := rt.Tools().Bind(c.Param("agent_id"), req.Name, req.Version); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"status": "bound"})
	})
	v1.DELETE("/agents/:agent_id/tools/:tool_id", func(c *gin.Context) {
		rt.Tools().Unbind(c.Param("agent_id"), c.Param("tool_id"), "v1")
		c.JSON(http.StatusOK, gin.H{"status": "unbound"})
	})

	v1.GET("/approvals/:approval_id", func(c *gin.Context) {
		a, ok := rt.Approvals().Get(c.Param("approval_id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "approval not found"})
			return
		}
		c.JSON(http.StatusOK, a)
	})
	v1.POST("/approvals/:approval_id/approve", func(c *gin.Context) {
		a, err := rt.Approvals().Decide(c.Param("approval_id"), contracts.ApprovalApproved, "api", "")
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, a)
	})
	v1.POST("/approvals/:approval_id/reject", func(c *gin.Context) {
		a, err := rt.Approvals().Decide(c.Param("approval_id"), contracts.ApprovalRejected, "api", "")
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, a)
	})

	log.Printf("agent foundation listening on %s", cfg.HTTPAddr)
	if err := r.Run(cfg.HTTPAddr); err != nil {
		log.Fatal(err)
	}
}

func mustTools(rt *runtimepkg.Runtime) []contracts.ToolDefinition {
	ts, _ := rt.Tools().List(context.Background())
	return ts
}

// bindUTF8JSON rejects legacy-code-page request bodies before encoding/json
// can silently replace invalid bytes with U+FFFD. All public JSON APIs use
// UTF-8, including tool descriptions and JSON Schema text.
func bindUTF8JSON(c *gin.Context, dst any) error {
	raw, err := c.GetRawData()
	if err != nil {
		return err
	}
	if !utf8.Valid(raw) {
		return fmt.Errorf("request body must be UTF-8 encoded JSON")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return err
	}
	return nil
}
