package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/example/agent-foundation/pkg/contracts"
)

func TestFAQStoreMatch(t *testing.T) {
	store := NewFAQStore()
	matched := store.Match("请问退款一般多久到账？")
	if matched == nil || matched.Answer != "通常退款会在 1-3 个工作日内到账。" {
		t.Fatalf("unexpected match: %#v", matched)
	}
	if store.Match("今天天气怎么样") != nil {
		t.Fatal("expected no FAQ match")
	}
}

func TestRuntimeClientRun(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/runs" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var request contracts.RunRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request.BusinessID != "qa-demo" || request.Prompt == nil || request.Prompt.BusinessContext == "" {
			t.Fatalf("request did not contain business context: %#v", request)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(contracts.RunResult{RunID: "run-1", SessionID: "session-1", Status: contracts.RunCompleted, FinalText: "answer"})
	}))
	defer server.Close()

	result, err := (&RuntimeClient{BaseURL: server.URL}).Run(context.Background(), contracts.RunRequest{TenantID: "demo-tenant", BusinessID: "qa-demo", AgentID: "default", Input: "question", Prompt: &contracts.PromptInput{BusinessContext: "faq"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.RunID != "run-1" || result.FinalText != "answer" {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestAskHandlerResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(contracts.RunResult{RunID: "run-2", SessionID: "session-2", Status: contracts.RunCompleted, FinalText: "模型回答"})
	}))
	defer server.Close()

	handler := NewHTTPHandler(&Server{Runtime: &RuntimeClient{BaseURL: server.URL}, FAQs: NewFAQStore()})
	req := httptest.NewRequest(http.MethodPost, "/v1/ask", strings.NewReader(`{"user_id":"u-1","question":"退款多久到账？"}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	var output AskResponse
	if err := json.NewDecoder(resp.Body).Decode(&output); err != nil {
		t.Fatal(err)
	}
	if output.RunID != "run-2" || output.SessionID != "session-2" || output.MatchedFAQ == nil {
		t.Fatalf("unexpected response: %#v", output)
	}
}

func TestDemoToolHandlers(t *testing.T) {
	handler := NewHTTPHandler(&Server{FAQs: NewFAQStore()})
	cases := []struct {
		path string
		body string
		want string
	}{
		{"/v1/tools/faq-search", `{"question":"如何修改收货地址？"}`, "订单发货前可以修改收货地址"},
		{"/v1/tools/order-lookup", `{"order_id":"ORDER-1001"}`, "已发货"},
		{"/v1/tools/customer-service-hours", `{}`, "09:00-18:00"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), tc.want) {
			t.Fatalf("%s: status=%d body=%s", tc.path, resp.Code, resp.Body.String())
		}
	}
}

func TestNewToolDefinitions(t *testing.T) {
	tools := NewToolDefinitions("http://localhost:8090")
	if len(tools) != 3 {
		t.Fatalf("tools = %#v", tools)
	}
	if tools[0].Name != "faq_search" || tools[1].Name != "order_lookup" || tools[2].Name != "customer_service_hours" {
		t.Fatalf("unexpected tools = %#v", tools)
	}
	if !strings.HasSuffix(tools[0].Endpoint, "/v1/tools/faq-search") || tools[1].Permission != "order.read" {
		t.Fatalf("unexpected definitions = %#v", tools)
	}
}
