package panel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/linguo2625469/workbuddy2api-panel/internal/modelswitch"
)

// TestModelSwitchAndImportRoutes 验证新增端点已注册（.withAuth）且返回结构正确（FR-02/04/06）。
// 用 httptest 直接打 Panel mux，不启动真实进程、不写用户目录（import/run 用 --dry 语义：
// 这里只验证 GET 端点与开关写入，import/run 走不支持的 target 提前返回，不触碰配置）。
func TestModelSwitchAndImportRoutes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sw := modelswitch.New(filepath.Join(t.TempDir(), "model_switches.json"))
	p := New(Config{
		ModelSwitches:  sw,
		GatewayBaseURL: "http://127.0.0.1:7863/v1",
		V1ModelIDs:     func() []string { return []string{"cn:glm-5.2", "opencode:hy4"} },
		APIKey:         "test_key",
	})

	authReq := func(method, path, body string) *http.Request {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer test_key")
		return req
	}

	// GET model_switches：默认全开空集。
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, authReq(http.MethodGet, "/panel/api/model_switches", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET model_switches code=%d body=%s", rec.Code, rec.Body.String())
	}
	var swResp struct {
		OK      bool            `json:"ok"`
		Default bool            `json:"default"`
		Models  map[string]bool `json:"models"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &swResp); err != nil {
		t.Fatal(err)
	}
	if !swResp.OK || !swResp.Default {
		t.Errorf("switches resp: %+v", swResp)
	}

	// POST model_switches：写入关闭项。
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, authReq(http.MethodPost, "/panel/api/model_switches", `{"updates":{"cn:glm-5.2":false}}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST model_switches code=%d body=%s", rec.Code, rec.Body.String())
	}
	if sw.Enabled("cn:glm-5.2") {
		t.Error("关闭项应立即生效到台账")
	}

	// GET import/targets：工具列表。
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, authReq(http.MethodGet, "/panel/api/import/targets", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET import/targets code=%d", rec.Code)
	}
	var tResp struct {
		OK      bool           `json:"ok"`
		Targets []importTarget `json:"targets"`
		Realms  []importRealm  `json:"realms"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tResp); err != nil {
		t.Fatal(err)
	}
	targets := make(map[string]importTarget, len(tResp.Targets))
	for _, tt := range tResp.Targets {
		targets[tt.ID] = tt
	}
	for _, want := range []string{"workbuddy", "workbuddyai", "codebuddy", "qoder", "qodercn"} {
		if _, ok := targets[want]; !ok {
			t.Errorf("target %q 缺失", want)
		}
	}
	codebuddy, ok := targets["codebuddy"]
	if !ok {
		t.Fatal("CodeBuddy target 缺失")
	}
	if wantPath := filepath.Join(home, ".codebuddy", "models.json"); codebuddy.Kind != "workbuddy" || codebuddy.ConfigPath != wantPath {
		t.Errorf("CodeBuddy target=%+v，期望 kind=workbuddy path=%s", codebuddy, wantPath)
	}

	// import/targets 附带域及激活模型数：V1ModelIDs 的 cn:glm-5.2 / opencode:hy4 各计 1。
	realmCounts := make(map[string]int, len(tResp.Realms))
	for _, rl := range tResp.Realms {
		realmCounts[rl.ID] = rl.Count
	}
	if realmCounts["cn"] != 1 || realmCounts["opencode"] != 1 || len(realmCounts) != 2 {
		t.Errorf("realms=%+v，期望 cn=1 opencode=1", tResp.Realms)
	}

	// POST import/run：非法 target 提前返回 400，不触碰用户配置。
	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, authReq(http.MethodPost, "/panel/api/import/run", `{"target":"nonexistent"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST import/run(invalid) code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestImportRunCodeBuddy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	configPath := filepath.Join(home, ".codebuddy", "models.json")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := []map[string]any{
		{"id": "old:1", "name": "wb2a:old", "url": "http://other/v1"},
		{"id": "legacy:x", "name": "opencode:x", "url": "http://127.0.0.1:7863/opencode/v1"},
		{"id": "keep:1", "name": "other:keep", "url": "http://other/v1"},
	}
	raw, err := json.Marshal(existing)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	original := append([]byte(nil), raw...)

	p := New(Config{
		GatewayBaseURL: "http://127.0.0.1:7863/v1",
		V1ModelIDs:     func() []string { return []string{"cn:glm-5.2", "opencode:hy4"} },
		APIKey:         "test_key",
	})
	req := httptest.NewRequest(http.MethodPost, "/panel/api/import/run", strings.NewReader(`{"target":"codebuddy"}`))
	req.Header.Set("Authorization", "Bearer test_key")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST import/run(codebuddy) code=%d body=%s", rec.Code, rec.Body.String())
	}
	var res importRunResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.RemovedOld != 2 || res.Added != 2 || res.Total != 3 || res.ConfigPath != configPath {
		t.Fatalf("result unexpected: %+v", res)
	}

	raw, err = os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var models []map[string]any
	if err := json.Unmarshal(raw, &models); err != nil {
		t.Fatal(err)
	}
	if len(models) != 3 || models[0]["id"] != "keep:1" || models[1]["id"] != "cn:glm-5.2" || models[2]["id"] != "opencode:hy4" {
		t.Fatalf("models unexpected: %+v", models)
	}
	if models[1]["name"] != "wb2a:cn:glm-5.2" || models[1]["url"] != "http://127.0.0.1:7863/v1" || models[1]["apiKey"] != "test_key" {
		t.Errorf("imported model mismatch: %+v", models[1])
	}
	backup, err := os.ReadFile(configPath + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if string(backup) != string(original) {
		t.Error("备份内容应与导入前配置一致")
	}
}

// TestImportRunRealmFilter 验证按域过滤：只写所选域下的激活模型；空域/无模型域拒绝；不传 realms 兼容全量。
func TestImportRunRealmFilter(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	p := New(Config{
		GatewayBaseURL: "http://127.0.0.1:7863/v1",
		V1ModelIDs:     func() []string { return []string{"cn:glm-5.2", "opencode:hy4", "qoder-cn:q1"} },
		APIKey:         "test_key",
	})
	run := func(body string) (*httptest.ResponseRecorder, importRunResult) {
		req := httptest.NewRequest(http.MethodPost, "/panel/api/import/run", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer test_key")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		var res importRunResult
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		return rec, res
	}

	// 只选 opencode：仅写该域模型。
	rec, res := run(`{"target":"codebuddy","realms":["opencode"]}`)
	if rec.Code != http.StatusOK || !res.OK || res.Added != 1 {
		t.Fatalf("filter opencode: code=%d res=%+v", rec.Code, res)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".codebuddy", "models.json"))
	if err != nil {
		t.Fatal(err)
	}
	var models []map[string]any
	if err := json.Unmarshal(raw, &models); err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0]["id"] != "opencode:hy4" {
		t.Fatalf("models=%+v，期望仅 opencode:hy4", models)
	}

	// 显式空域：400，且不写配置。
	rec, _ = run(`{"target":"codebuddy","realms":[]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("空域 code=%d want 400", rec.Code)
	}

	// 所选域无激活模型：400。
	rec, _ = run(`{"target":"codebuddy","realms":["global"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("无模型域 code=%d want 400", rec.Code)
	}

	// 不传 realms：兼容旧行为，导入全部激活模型。
	rec, res = run(`{"target":"codebuddy"}`)
	if rec.Code != http.StatusOK || !res.OK || res.Added != 3 {
		t.Fatalf("不传 realms: code=%d res=%+v want added=3", rec.Code, res)
	}
}

func TestImportRunQoderContextWindows(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		wantWindows []int
	}{
		{name: "default 1M", body: `{"target":"qoder"}`, wantWindows: []int{1_000_000}},
		{name: "all variants", body: `{"target":"qoder","context_windows":[1000000,200000,400000,200000]}`, wantWindows: []int{200_000, 400_000, 1_000_000}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			p := New(Config{
				GatewayBaseURL: "http://127.0.0.1:7863/v1",
				V1ModelIDs:     func() []string { return []string{"cn:glm-5.2"} },
				APIKey:         "test_key",
			})
			req := httptest.NewRequest(http.MethodPost, "/panel/api/import/run", strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer test_key")
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST import/run code=%d body=%s", rec.Code, rec.Body.String())
			}
			var res importRunResult
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
			if !res.OK || res.Added != len(tc.wantWindows) || res.Total != len(tc.wantWindows) {
				t.Fatalf("result unexpected: %+v", res)
			}
			raw, err := os.ReadFile(filepath.Join(home, ".qoder", "settings.json"))
			if err != nil {
				t.Fatal(err)
			}
			var settings struct {
				Providers map[string]struct {
					Models []struct {
						Model         string `json:"model"`
						ContextWindow int    `json:"contextWindow"`
					} `json:"models"`
				} `json:"providers"`
			}
			if err := json.Unmarshal(raw, &settings); err != nil {
				t.Fatal(err)
			}
			if len(settings.Providers) != 1 {
				t.Fatalf("want 1 provider, got %d", len(settings.Providers))
			}
			for _, provider := range settings.Providers {
				if len(provider.Models) != len(tc.wantWindows) {
					t.Fatalf("want %d models, got %d", len(tc.wantWindows), len(provider.Models))
				}
				for i, window := range tc.wantWindows {
					if provider.Models[i].Model != "cn:glm-5.2" || provider.Models[i].ContextWindow != window {
						t.Errorf("model %d mismatch: %+v", i, provider.Models[i])
					}
				}
			}
		})
	}
}

func TestImportRunQoderRejectsInvalidContextWindows(t *testing.T) {
	for _, body := range []string{
		`{"target":"qoder","context_windows":[]}`,
		`{"target":"qoder","context_windows":[300000]}`,
	} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		p := New(Config{
			V1ModelIDs: func() []string { return []string{"cn:glm-5.2"} },
			APIKey:     "test_key",
		})
		req := httptest.NewRequest(http.MethodPost, "/panel/api/import/run", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer test_key")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body=%s code=%d want 400", body, rec.Code)
		}
		if _, err := os.Stat(filepath.Join(home, ".qoder", "settings.json")); !os.IsNotExist(err) {
			t.Errorf("body=%s 不应写入 Qoder 配置，err=%v", body, err)
		}
	}
}
