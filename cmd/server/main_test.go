package main

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestBindUTF8JSONPreservesChinese(t *testing.T) {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest("POST", "/v1/tools/register", strings.NewReader(`{"description":"根据用户问题查询业务 FAQ"}`))
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	var body struct {
		Description string `json:"description"`
	}
	if err := bindUTF8JSON(context, &body); err != nil {
		t.Fatal(err)
	}
	if body.Description != "根据用户问题查询业务 FAQ" {
		t.Fatalf("description = %q", body.Description)
	}
}

func TestBindUTF8JSONRejectsLegacyCodePageBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// D6 D0 is "中" in GBK, but it is not valid UTF-8. Previously encoding/json
	// silently stored replacement characters, which later appeared in /v1/tools.
	raw := append([]byte(`{"description":"`), 0xD6, 0xD0)
	raw = append(raw, []byte(`"}`)...)
	request := httptest.NewRequest("POST", "/v1/tools/register", bytes.NewReader(raw))
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = request
	var body map[string]any
	err := bindUTF8JSON(context, &body)
	if err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("expected UTF-8 validation error, got %v", err)
	}
}
