package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStaleBySource(t *testing.T) {
	base := "http://127.0.0.1:7863/v1"
	cases := []struct {
		url, name string
		want      bool
	}{
		{base, "some-name", true},                                       // 同端点
		{"http://127.0.0.1:7863/opencode/v1", "opencode:GLM-5.2", true}, // 同 origin 不同路径（历史导入残留）
		{"http://127.0.0.1:7863", "", true},                             // 同 origin 无路径
		{"http://other/v1", "wb2a:cn:glm-5.2", true},                    // 本来源前缀残留
		{"http://other/v1", "other:glm-5.2", false},                     // 其他来源保留
		{"http://127.0.0.1:7864/v1", "x", false},                        // 不同端口
		{"https://127.0.0.1:7863/v1", "x", false},                       // 不同协议
		{"https://token.sensenova.cn/v1", "sensenova-6.8-flash", false}, // 外部来源
	}
	for _, c := range cases {
		if got := staleBySource(base, c.url, c.name); got != c.want {
			t.Errorf("staleBySource(%q,%q)=%v want %v", c.url, c.name, got, c.want)
		}
	}
}

func TestSameGatewaySource(t *testing.T) {
	base := "http://127.0.0.1:7863/v1"
	cases := []struct {
		candidate string
		want      bool
	}{
		{base, true},
		{"HTTP://127.0.0.1:7863/V1", true}, // 精确比较大小写不敏感
		{"http://127.0.0.1:7863/opencode/v1", true},
		{"http://127.0.0.1:7863", true},
		{"http://127.0.0.1:7863/v1/", true}, // 路径不同不影响 origin 判定
		{"http://127.0.0.1:7864/v1", false},
		{"https://127.0.0.1:7863/v1", false},
		{"not a url", false},
		{"", false},
	}
	for _, c := range cases {
		if got := sameGatewaySource(base, c.candidate); got != c.want {
			t.Errorf("sameGatewaySource(%q)=%v want %v", c.candidate, got, c.want)
		}
	}
	if sameGatewaySource("", base) {
		t.Error("空 base 不应命中任何条目")
	}
}

// TestWriteWorkBuddyEntries 验证写入 WorkBuddy 顶层数组、清理旧条目、前缀与备份。
func TestWriteWorkBuddyEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "models.json")
	old := []map[string]any{
		{"id": "old:1", "name": "wb2a:old", "url": "http://other/v1"},
		{"id": "legacy:x", "name": "opencode:x", "url": "http://127.0.0.1:7863/opencode/v1"},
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
	if res.RemovedOld != 2 || res.Added != 2 || res.Total != 3 {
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

func TestNormalizeQoderContextWindows(t *testing.T) {
	ptr := func(values ...int) *[]int {
		selected := values
		return &selected
	}
	cases := []struct {
		name     string
		selected *[]int
		want     []int
		wantErr  bool
	}{
		{name: "default 1M", want: []int{1_000_000}},
		{name: "empty", selected: ptr(), wantErr: true},
		{name: "dedupe and sort", selected: ptr(1_000_000, 200_000, 400_000, 200_000), want: []int{200_000, 400_000, 1_000_000}},
		{name: "unsupported", selected: ptr(300_000), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeQoderContextWindows(tc.selected)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v wantErr=%v", err, tc.wantErr)
			}
			if !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("windows=%v want %v", got, tc.want)
			}
		})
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
			"legacy-opencode": map[string]any{
				"baseUrl": "http://127.0.0.1:7863/opencode/v1",
				"models": []any{map[string]any{
					"displayName": "opencode:GLM-5.2",
					"model":       "glm-5.2",
				}},
			},
		},
	}
	raw, _ := json.Marshal(existing)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	tt := importTarget{ID: "qodercn", Kind: "qoder", ConfigPath: path}
	p := &Panel{}
	res := p.writeQoder(tt, []string{"trae:model-x"}, "http://127.0.0.1:7863/v1", "test_key", []int{200_000, 400_000, 1_000_000})
	if !res.OK || res.RemovedOld != 2 || res.Added != 3 || res.Total != 3 {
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
		if pm["model"] != "trae:model-x" {
			t.Errorf("provider model=%v", pm["model"])
		}
		models := pm["models"].([]any)
		if len(models) != 3 {
			t.Fatalf("want 3 context variants, got %d", len(models))
		}
		wantWindows := []int{200_000, 400_000, 1_000_000}
		wantLabels := []string{"200K", "400K", "1M"}
		for i, window := range wantWindows {
			model := models[i].(map[string]any)
			if model["model"] != "trae:model-x" || model["contextWindow"] != float64(window) {
				t.Errorf("model variant %d mismatch: %+v", i, model)
			}
			if want := "wb2a:trae:model-x (" + wantLabels[i] + ")"; model["displayName"] != want {
				t.Errorf("displayName=%v want %s", model["displayName"], want)
			}
		}
	}
}

// TestModelRealmAndActiveRealms 验证域取 id 首个冒号前前缀，并按域稳定计数。
func TestModelRealmAndActiveRealms(t *testing.T) {
	ids := []string{"cn:glm-5.2", "cn:kimi", "opencode:hy4", "qoder-cn:x", "trae:m", "no-colon"}
	got := activeRealms(ids)
	want := []importRealm{
		{ID: "cn", Count: 2},
		{ID: "opencode", Count: 1},
		{ID: "qoder-cn", Count: 1},
		{ID: "trae", Count: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("activeRealms=%+v want %+v", got, want)
	}
	if r := modelRealm("no-colon"); r != "" {
		t.Errorf("modelRealm(no-colon)=%q want empty", r)
	}
	if r := modelRealm(":bad"); r != "" {
		t.Errorf("modelRealm(:bad)=%q want empty", r)
	}
	if r := modelRealm("qoder-intl:qmodel"); r != "qoder-intl" {
		t.Errorf("modelRealm(qoder-intl)=%q", r)
	}
}

// TestNormalizeImportRealms 验证 nil 不过滤、空集报错、去空白去重。
func TestNormalizeImportRealms(t *testing.T) {
	ptr := func(v ...string) *[]string { s := v; return &s }
	if got, err := normalizeImportRealms(nil); err != nil || got != nil {
		t.Fatalf("nil -> %v,%v want nil,nil", got, err)
	}
	if _, err := normalizeImportRealms(ptr()); err == nil {
		t.Error("空域集合应报错")
	}
	got, err := normalizeImportRealms(ptr(" cn ", "cn", "", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"cn", "opencode"}) {
		t.Fatalf("normalize=%v", got)
	}
}

// TestFilterModelIDsByRealm 验证只保留域命中的 id。
func TestFilterModelIDsByRealm(t *testing.T) {
	ids := []string{"cn:glm", "opencode:hy4", "qoder-cn:x", "cn:kimi"}
	got := filterModelIDsByRealm(ids, []string{"cn"})
	if !reflect.DeepEqual(got, []string{"cn:glm", "cn:kimi"}) {
		t.Fatalf("filter cn=%v", got)
	}
	if got := filterModelIDsByRealm(ids, []string{"global"}); len(got) != 0 {
		t.Fatalf("filter global=%v want empty", got)
	}
}
