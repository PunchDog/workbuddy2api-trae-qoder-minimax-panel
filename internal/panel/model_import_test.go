package panel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/linguo2625469/workbuddy2api-panel/internal/modelswitch"
)

func TestStaleBySource(t *testing.T) {
	base := "http://127.0.0.1:7863/v1"
	cases := []struct {
		url, name string
		want      bool
	}{
		{base, "some-name", true},                    // 同端点
		{"http://other/v1", "wb2a:cn:glm-5.2", true}, // 本来源前缀残留
		{"http://other/v1", "other:glm-5.2", false},  // 其他来源保留
	}
	for _, c := range cases {
		if got := staleBySource(base, c.url, c.name); got != c.want {
			t.Errorf("staleBySource(%q,%q)=%v want %v", c.url, c.name, got, c.want)
		}
	}
}

// TestWriteWorkBuddyEntries 验证写入 WorkBuddy 顶层数组、清理旧条目、前缀与备份。
func TestWriteWorkBuddyEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "models.json")
	old := []map[string]any{
		{"id": "old:1", "name": "wb2a:old", "url": "http://other/v1"},
		{"id": "keep:1", "name": "other:keep", "url": "http://other/v1"},
	}
	raw, _ := json.Marshal(old)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	tt := importTarget{ID: "workbuddyai", Kind: "workbuddy", ConfigPath: path}
	p := &Panel{}
	res := p.writeWorkBuddy(tt, []string{"cn:glm-5.2", "opencode:hy4"}, "http://127.0.0.1:7863/v1", "test_key")
	if !res.OK {
		t.Fatalf("result not ok: %+v", res)
	}
	if res.RemovedOld != 1 || res.Added != 2 || res.Total != 3 {
		t.Fatalf("counts unexpected: %+v", res)
	}
	var out []map[string]any
	raw2, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw2, &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 {
		t.Fatalf("want 3 entries, got %d", len(out))
	}
	// 其他来源条目保留。
	foundKeep := false
	for _, e := range out {
		if e["id"] == "keep:1" {
			foundKeep = true
		}
	}
	if !foundKeep {
		t.Error("其他来源条目应保留")
	}
	// 写入条目带 wb2a: 前缀、思考模式 high。
	for _, e := range out {
		if e["id"] == "cn:glm-5.2" {
			if e["name"] != "wb2a:cn:glm-5.2" || e["apiKey"] != "test_key" {
				t.Errorf("entry mismatch: %+v", e)
			}
			if e["supportsReasoning"] != true {
				t.Error("应开启思考")
			}
		}
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Error("应生成 .bak 备份")
	}
}

func TestImportPlatformsAndFiltering(t *testing.T) {
	sw := modelswitch.New(filepath.Join(t.TempDir(), "model_switches.json"))
	if _, err := sw.Set(map[string]bool{"cn:closed": false, "opencode:closed": false}); err != nil {
		t.Fatal(err)
	}
	p := &Panel{cfg: Config{ModelSwitches: sw}}
	ids := []string{
		"cn:open", "cn:closed", "global:open", "qoder-cn:open", "trae:open",
		"minimax:open", "mm:open", "mms:open", "opencode:open", "opencode:closed", "future:open",
	}

	all := p.filterImportIDs(ids, nil)
	wantAll := []string{
		"cn:open", "global:open", "qoder-cn:open", "trae:open",
		"minimax:open", "mm:open", "mms:open", "opencode:open", "future:open",
	}
	if !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("全选筛选=%v want %v", all, wantAll)
	}

	selected, err := parseImportPlatforms([]string{"workbuddy-cn", "workbuddy-global", "minimax-api"})
	if err != nil {
		t.Fatal(err)
	}
	got := p.filterImportIDs(ids, selected)
	want := []string{"cn:open", "global:open", "mm:open", "mms:open"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("平台筛选=%v want %v", got, want)
	}
}

func TestParseImportPlatforms(t *testing.T) {
	selected, err := parseImportPlatforms(nil)
	if err != nil || selected != nil {
		t.Fatalf("空平台应兼容全选: selected=%v err=%v", selected, err)
	}
	if _, err := parseImportPlatforms([]string{"unknown"}); err == nil {
		t.Fatal("未知平台应返回错误")
	}
	if _, err := parseImportPlatforms([]string{""}); err == nil {
		t.Fatal("空平台 id 应返回错误")
	}
}

func TestImportRunAppliesPlatformAndSwitchFilters(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(home, ".workbuddy", "models.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	old := []map[string]any{
		{"id": "old:1", "name": "wb2a:old", "url": "http://127.0.0.1:7863/v1"},
		{"id": "keep:1", "name": "other:keep", "url": "http://other/v1"},
	}
	raw, _ := json.Marshal(old)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	sw := modelswitch.New(filepath.Join(home, "data", "model_switches.json"))
	if _, err := sw.Set(map[string]bool{"cn:closed": false}); err != nil {
		t.Fatal(err)
	}
	p := New(Config{
		ModelSwitches:  sw,
		GatewayBaseURL: "http://127.0.0.1:7863/v1",
		V1ModelIDs: func() []string {
			return []string{"cn:open", "cn:closed", "opencode:open"}
		},
		APIKey: "test_key",
	})
	req := httptest.NewRequest(http.MethodPost, "/panel/api/import/run",
		strings.NewReader(`{"target":"workbuddy","platforms":["workbuddy-cn"]}`))
	rec := httptest.NewRecorder()
	p.importRun(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import code=%d body=%s", rec.Code, rec.Body.String())
	}
	var res importRunResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.RemovedOld != 1 || res.Added != 1 || res.Total != 2 {
		t.Fatalf("导入计数异常: %+v", res)
	}
	var out []map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	got := []string{out[0]["id"].(string), out[1]["id"].(string)}
	if !reflect.DeepEqual(got, []string{"keep:1", "cn:open"}) {
		t.Fatalf("写入模型=%v", got)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("应生成 .bak 备份")
	}
}

// TestWriteQoderProvider 验证 Qoder providers 段写入格式与清理。
func TestWriteQoderProvider(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	existing := map[string]any{
		"providers": map[string]any{
			"old-provider": map[string]any{
				"baseUrl": "http://127.0.0.1:7863/v1",
				"models":  []any{},
			},
		},
	}
	raw, _ := json.Marshal(existing)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	tt := importTarget{ID: "qodercn", Kind: "qoder", ConfigPath: path}
	p := &Panel{}
	res := p.writeQoder(tt, []string{"trae:model-x"}, "http://127.0.0.1:7863/v1", "test_key")
	if !res.OK || res.RemovedOld != 1 || res.Added != 1 {
		t.Fatalf("result: %+v", res)
	}
	var settings map[string]any
	raw2, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw2, &settings); err != nil {
		t.Fatal(err)
	}
	providers := settings["providers"].(map[string]any)
	if len(providers) != 1 {
		t.Fatalf("want 1 provider, got %d", len(providers))
	}
	for _, pv := range providers {
		pm := pv.(map[string]any)
		if pm["type"] != "openai-compatible" || pm["baseUrl"] != "http://127.0.0.1:7863/v1" {
			t.Errorf("provider mismatch: %+v", pm)
		}
		models := pm["models"].([]any)
		first := models[0].(map[string]any)
		if first["displayName"] != "wb2a:trae:model-x" {
			t.Errorf("displayName=%v", first["displayName"])
		}
	}
}
