package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/example/agent-foundation/internal/config"
	"github.com/example/agent-foundation/pkg/contracts"
	"github.com/gin-gonic/gin"
)

func main() {
	_ = config.LoadDotEnv()
	gin.SetMode(config.NormalizeGinMode(env("GIN_MODE", gin.ReleaseMode)))
	addr := env("QA_HTTP_ADDR", ":8090")
	runtimeURL := env("AGENT_RUNTIME_URL", "http://localhost:8080")
	runtimeTimeoutSeconds := envInt("AGENT_RUNTIME_TIMEOUT_SECONDS", 120)
	maxRunDurationSeconds := envInt("QA_RUN_MAX_DURATION_SECONDS", 90)
	timeout := time.Duration(runtimeTimeoutSeconds) * time.Second

	runtimeClient := &RuntimeClient{BaseURL: runtimeURL, Client: &http.Client{Timeout: timeout}}
	server := &Server{Runtime: runtimeClient, FAQs: NewFAQStore(), MaxRunDurationSeconds: maxRunDurationSeconds}
	toolBaseURL := env("QA_TOOL_BASE_URL", "")
	if toolBaseURL == "" {
		toolBaseURL = inferToolBaseURL(addr)
	}
	if err := registerDemoTools(runtimeClient, toolBaseURL, "default"); err != nil {
		log.Printf("warning: demo tools were not registered: %v", err)
	}
	httpServer := &http.Server{Addr: addr, Handler: NewHTTPHandler(server), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("qa business demo listening on %s, agent runtime=%s, runtime timeout=%ds, run timeout=%ds", addr, runtimeURL, runtimeTimeoutSeconds, maxRunDurationSeconds)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func inferToolBaseURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr
	}
	return "http://" + addr
}

func registerDemoTools(client *RuntimeClient, toolBaseURL, agentID string) error {
	tools := NewToolDefinitions(toolBaseURL)
	var lastErr error
	// `go run` may still be compiling or starting the Runtime when the QA Demo
	// starts. Retry registration so a normal two-terminal startup does not leave
	// the Agent with an empty tool registry just because of a transient race.
	for attempt := 1; attempt <= 15; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := registerAndBindTools(ctx, client, tools, agentID)
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt < 15 {
			time.Sleep(time.Second)
		}
	}
	return lastErr
}

func registerAndBindTools(ctx context.Context, client *RuntimeClient, tools []contracts.ToolDefinition, agentID string) error {
	for _, tool := range tools {
		if err := client.RegisterTool(ctx, tool); err != nil {
			return fmt.Errorf("register %s: %w", tool.Name, err)
		}
		if err := client.BindTool(ctx, agentID, tool); err != nil {
			return fmt.Errorf("bind %s: %w", tool.Name, err)
		}
	}
	return nil
}
