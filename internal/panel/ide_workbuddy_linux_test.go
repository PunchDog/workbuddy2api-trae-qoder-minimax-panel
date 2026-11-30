//go:build linux

package panel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/ideauth"
)

func TestWorkBuddyStartOpensSystemBrowser(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"state":"state-1","authUrl":"https://example.test/auth?state=state-1"}}`))
	}))
	defer upstream.Close()
	oldEndpoint := ideauth.WorkBuddyEndpoints[ideauth.WorkBuddyCN]
	ideauth.WorkBuddyEndpoints[ideauth.WorkBuddyCN] = upstream.URL
	t.Cleanup(func() { ideauth.WorkBuddyEndpoints[ideauth.WorkBuddyCN] = oldEndpoint })

	dir := t.TempDir()
	capture := filepath.Join(dir, "opened-url")
	opener := filepath.Join(dir, "xdg-open")
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nprintf '%s' \"$1\" > \"$OPEN_URL_CAPTURE\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("OPEN_URL_CAPTURE", capture)

	req := httptest.NewRequest(http.MethodPost, "/panel/api/ide/workbuddy/start", strings.NewReader(`{"edition":"cn","openBrowser":true}`))
	rec := httptest.NewRecorder()
	(&Panel{}).workbuddyStart(rec, req)

	var resp struct {
		OK           bool   `json:"ok"`
		State        string `json:"state"`
		AuthURL      string `json:"authUrl"`
		BrowserError string `json:"browserError"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v；body=%s", err, rec.Body.String())
	}
	if !resp.OK || resp.State != "state-1" || !strings.HasPrefix(resp.AuthURL, "https://example.test/auth?state=state-1") {
		t.Fatalf("登录初始化响应异常: %+v", resp)
	}
	if resp.BrowserError != "" {
		t.Fatalf("打开系统浏览器失败: %s", resp.BrowserError)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(capture)
		if err == nil {
			if string(raw) != resp.AuthURL {
				t.Fatalf("浏览器 URL = %q，期望 %q", raw, resp.AuthURL)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("xdg-open 未收到授权 URL")
}
