package tool

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/example/agent-foundation/internal/permission"
	"github.com/example/agent-foundation/pkg/contracts"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMergeCommandEnvUsesUTF8DefaultsAndExplicitOverrides(t *testing.T) {
	env := mergeCommandEnv([]string{"PATH=bin", "PYTHONUTF8=0", "DUP=base"}, map[string]string{
		"PYTHONUTF8":       "1",
		"PYTHONIOENCODING": "utf-8",
	}, map[string]string{
		"DUP":          "override",
		"UNICODE_TEST": "中文",
	})
	joined := strings.Join(env, "\x00")
	if !strings.Contains(joined, "PYTHONUTF8=1") || !strings.Contains(joined, "PYTHONIOENCODING=utf-8") || !strings.Contains(joined, "DUP=override") || !strings.Contains(joined, "UNICODE_TEST=中文") {
		t.Fatalf("merged env = %#v", env)
	}
	if !utf8.ValidString(joined) {
		t.Fatal("merged environment is not valid UTF-8")
	}
	if runtime.GOOS == "windows" && strings.Count(strings.ToUpper(joined), "PYTHONUTF8=") != 1 {
		t.Fatalf("duplicate Windows environment key: %#v", env)
	}
	overridden := strings.Join(mergeCommandEnv(nil, map[string]string{"PYTHONUTF8": "1"}, map[string]string{"PYTHONUTF8": "0"}), "\x00")
	if overridden != "PYTHONUTF8=0" {
		t.Fatalf("explicit tool environment did not win: %q", overridden)
	}
}

func TestMCPStdioExecutorPreservesChineseToolResult(t *testing.T) {
	if os.Getenv("GO_AGENT_STDIO_MCP_CHILD") == "1" {
		runUTF8MCPChild()
		return
	}
	cmd := os.Args[0]
	result, err := (Executor{}).Execute(context.Background(), contracts.ToolCall{
		ID: "stdio-call-1", Name: "中文工具", Arguments: `{"question":"如何修改收货地址？"}`,
	}, contracts.ToolDefinition{
		Name: "中文工具", Version: "v1", Protocol: "mcp",
		Description: "根据用户问题查询业务 FAQ",
		MCP: &contracts.MCPToolConfig{
			Transport: "stdio", Command: cmd,
			Args: []string{"-test.run=TestMCPStdioExecutorPreservesChineseToolResult", "--"},
			Env:  map[string]string{"GO_AGENT_STDIO_MCP_CHILD": "1"},
		},
		Enabled: true, TimeoutMS: 5000, MaxOutputBytes: 4096,
	}, RunContext{PermissionDecision: permission.Decision{Allowed: true}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "收货地址") || !utf8.ValidString(result.Content) {
		t.Fatalf("MCP content lost UTF-8 text: %#v", result)
	}
}

func TestJavaScriptMCPStdioListToolsPreservesChinese(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve test file path")
	}
	serverDir := filepath.Join(filepath.Dir(currentFile), "..", "..", "demo", "mcp-server")
	if _, err := os.Stat(filepath.Join(serverDir, "node_modules", "@modelcontextprotocol", "server")); err != nil {
		t.Skip("demo/mcp-server dependencies are not installed; run npm ci")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "src/stdio-server.js")
	cmd.Dir = serverDir
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "go-agent-utf8-test", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var faq *mcp.Tool
	for _, candidate := range result.Tools {
		if candidate.Name == "faq_search" {
			faq = candidate
			break
		}
	}
	if faq == nil {
		t.Fatalf("faq_search missing from tools/list: %#v", result.Tools)
	}
	if faq.Title != "FAQ 查询" || faq.Description != "根据用户问题查询业务 FAQ" {
		t.Fatalf("Chinese tool metadata was corrupted: title=%q description=%q", faq.Title, faq.Description)
	}
	if !utf8.ValidString(faq.Title) || !utf8.ValidString(faq.Description) {
		t.Fatal("tools/list returned invalid UTF-8")
	}
}

func runUTF8MCPChild() {
	server := mcp.NewServer(&mcp.Implementation{Name: "中文 MCP 服务", Version: "1.0"}, nil)
	server.AddTool(&mcp.Tool{Name: "中文工具", Description: "查询中文业务 FAQ：收货地址", InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "工具结果：收货地址修改成功"}}}, nil
	})
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		os.Exit(2)
	}
}
