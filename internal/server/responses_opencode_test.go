package server

// responses_opencode_test.go /v1/responses 走 opencode 通道的回归。
//
// responses 是协议适配层，内部把请求翻成 chat 形态后交回 chatCompletions，
// 因此 opencode 分流应当天然生效；这里锁住三件事：上游拿到裸模型 ID 与配置里的
// opencode Key、响应被翻回 Responses 形态、流式产出 Responses 具名事件。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const responsesOpencodeChatJSON = `{"id":"chatcmpl-r1","object":"chat.completion",` +
	`"choices":[{"index":0,"message":{"role":"assistant","content":"你好"},"finish_reason":"stop"}],` +
	`"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`

// TestResponsesOpencodeNonStream /v1/responses + opencode: 前缀（非流式）：
// 上游收到 /chat/completions 与裸模型 ID，客户端拿到 object=response 的物品数组。
func TestResponsesOpencodeNonStream(t *testing.T) {
	t.Setenv("OPEN_CODE_TOKEN_PLAN_API_KEY", "")
	var gotPath, gotModel, gotAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		var obj map[string]any
		_ = json.Unmarshal(b, &obj)
		gotModel, _ = obj["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, responsesOpencodeChatJSON)
	}))
	defer up.Close()

	h := NewHandler(Config{
		APIKey:   "sk-gateway",
		OpenCode: OpenCodeConfig{Enabled: true, BaseURL: up.URL, APIKey: "sk-opencode"},
	})
	req := httptest.NewRequest("POST", "/v1/responses",
		strings.NewReader(`{"model":"opencode:hy4-flash-free","input":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer sk-gateway")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotPath != "/chat/completions" {
		t.Errorf("上游路径=%q want /chat/completions", gotPath)
	}
	if gotModel != "hy4-flash-free" {
		t.Errorf("上游模型=%q want hy4-flash-free（opencode: 前缀应被剥掉）", gotModel)
	}
	if gotAuth != "Bearer sk-opencode" {
		t.Errorf("上游 Authorization=%q want Bearer sk-opencode", gotAuth)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应非法 JSON: %v body=%s", err, rec.Body.String())
	}
	if resp["object"] != "response" {
		t.Errorf("object=%v want response", resp["object"])
	}
	out, _ := resp["output"].([]any)
	if len(out) == 0 {
		t.Fatalf("output 为空: %s", rec.Body.String())
	}
	found := false
	for _, it := range out {
		m, _ := it.(map[string]any)
		if m["type"] != "message" {
			continue
		}
		found = true
		b, _ := json.Marshal(m["content"])
		if !strings.Contains(string(b), "你好") {
			t.Errorf("message 物品缺文本: %s", b)
		}
	}
	if !found {
		t.Errorf("output 缺 message 物品: %s", rec.Body.String())
	}
}

// TestResponsesOpencodeStream /v1/responses + opencode: 前缀（流式）：
// 上游 chat SSE 必须被翻成 Responses 具名事件，而不是原样透传。
func TestResponsesOpencodeStream(t *testing.T) {
	t.Setenv("OPEN_CODE_TOKEN_PLAN_API_KEY", "")
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"你好\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],"+
			"\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2,\"total_tokens\":5}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer up.Close()

	h := NewHandler(Config{OpenCode: OpenCodeConfig{Enabled: true, BaseURL: up.URL}})
	req := httptest.NewRequest("POST", "/v1/responses",
		strings.NewReader(`{"model":"opencode:x","input":"hi","stream":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	got := rec.Body.String()
	for _, want := range []string{"response.created", "response.output_text.delta", "response.completed"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺 Responses 事件 %s: %s", want, got)
		}
	}
	if strings.Contains(got, "chat.completion.chunk") {
		t.Errorf("chat 形态 SSE 被原样透传: %s", got)
	}
	if !strings.Contains(got, "你好") {
		t.Errorf("正文未透出: %s", got)
	}
}
