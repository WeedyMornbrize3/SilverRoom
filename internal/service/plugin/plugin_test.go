// internal/service/plugin/plugin_test.go
//
// 插件服务测试：manifest 校验、引擎版本匹配、启停与权限状态、plugin-data 原子存储、
// HTTP 白名单与权限撤销、卸载清理。用真实临时目录与临时库，不 mock 文件系统。

package plugin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"SilverRoom/internal/database"
	"github.com/wailsapp/wails/v3/pkg/services/sqlite"
)

func newPluginTestService(t *testing.T) *PluginService {
	t.Helper()
	dir := t.TempDir()
	raw := sqlite.NewWithConfig(&sqlite.Config{DBSource: filepath.Join(dir, "test.db")})
	if err := raw.Open(); err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	return &PluginService{DB: &database.SQLiteService{DB: raw}, BaseDir: dir}
}

// writeTestPlugin 在 <BaseDir>/plugins/<id>/ 下写 manifest.json 与 dist/index.js。
func writeTestPlugin(t *testing.T, svc *PluginService, id, manifest, entry, style string) string {
	t.Helper()
	dir := filepath.Join(svc.BaseDir, "plugins", id)
	if err := os.MkdirAll(filepath.Join(dir, "dist"), 0o755); err != nil {
		t.Fatalf("创建插件目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("写 manifest 失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dist", "index.js"), []byte(entry), 0o644); err != nil {
		t.Fatalf("写入口失败: %v", err)
	}
	if style != "" {
		if err := os.WriteFile(filepath.Join(dir, "dist", "style.css"), []byte(style), 0o644); err != nil {
			t.Fatalf("写样式失败: %v", err)
		}
	}
	return dir
}

func validManifest(id string) string {
	return fmt.Sprintf(`{
  "schemaVersion": 1,
  "id": %q,
  "name": "示例插件",
  "version": "1.0.0",
  "description": "测试",
  "entry": "dist/index.js",
  "style": "dist/style.css",
  "engines": { "silverroom": "^0.2.0" },
  "permissions": ["storage", "events", "host.todo.read", "network"],
  "network": { "hosts": ["127.0.0.1", "*.example.com"] },
  "contributes": {
    "pages": [{ "id": "page", "path": "/plugins/example", "title": "页面", "icon": "i-lucide-clock", "nav": "main", "order": 40, "component": "ClockPage" }],
    "homeWidgets": [{ "id": "widget", "title": "卡片", "icon": "i-lucide-clock", "defaultSize": { "w": 1, "h": 2 }, "component": "ClockWidget" }],
    "workTabs": [{ "id": "notes", "label": "笔记", "order": 60, "component": "WorkNotes" }],
    "settingsSections": [{ "id": "clock", "title": "示例", "icon": "i-lucide-puzzle", "component": "ClockSettings" }],
    "themes": [{ "id": "example-midnight", "name": "夜蓝", "description": "测试", "light": { "bgPrimary": "#ffffff", "bgSecondary": "#eeeeee", "bgTertiary": "#dddddd", "brand": "#112233" }, "dark": { "bgPrimary": "#000000", "bgSecondary": "#111111", "bgTertiary": "#222222", "brand": "#334455" } }]
  }
}`, id)
}

func TestVersionSatisfiesIgnoresPrerelease(t *testing.T) {
	cases := []struct {
		version    string
		constraint string
		want       bool
	}{
		{"0.2.0-beta", "^0.2.0", true},
		{"0.2.0-beta", "^0.2.1", false},
		{"0.2.0-beta", "~0.2.0", true},
		{"0.2.0-beta", ">=0.2.0 <0.3.0", true},
		{"0.1.0", "^0.2.0", false},
		{"1.5.2", "^1.2.0", true},
		{"2.0.0", "^1.2.0", false},
		{"0.0.3", "^0.0.1", false},
		{"0.0.2-beta", "^0.0.1", false},
		{"0.3.0-beta", "*", true},
	}
	for _, item := range cases {
		got, err := versionSatisfies(item.version, item.constraint)
		if err != nil {
			t.Errorf("versionSatisfies(%q, %q) 返回错误: %v", item.version, item.constraint, err)
			continue
		}
		if got != item.want {
			t.Errorf("versionSatisfies(%q, %q) = %v，期望 %v", item.version, item.constraint, got, item.want)
		}
	}
	if _, err := versionSatisfies("0.2.0", "not-a-version"); err == nil {
		t.Error("非法版本范围应报错")
	}
}

func TestValidateManifestCases(t *testing.T) {
	base := validManifest("example.clock")
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "dist", "index.js"), []byte("export default {}"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "dist", "style.css"), []byte(".x{}"), 0o644)

	manifest, err := parseManifest([]byte(base))
	if err != nil {
		t.Fatalf("解析基准 manifest 失败: %v", err)
	}
	if err := validateManifest(manifest, dir); err != nil {
		t.Fatalf("基准 manifest 应通过校验: %v", err)
	}

	badCases := []struct {
		name   string
		mutate func(*Manifest)
		want   string
	}{
		{"schemaVersion 过高", func(m *Manifest) { m.SchemaVersion = 2 }, "schemaVersion"},
		{"未知权限", func(m *Manifest) { m.Permissions = append(m.Permissions, "host.game.launch") }, "未知权限"},
		{"network 缺 hosts", func(m *Manifest) { m.Network.Hosts = nil }, "network.hosts"},
		{"engines 不兼容", func(m *Manifest) { m.Engines.SilverRoom = "^9.0.0" }, "不满足当前宿主版本"},
		{"路径越界", func(m *Manifest) { m.Entry = "../evil.js" }, "不能指向插件目录之外"},
		{"页面 path 前缀", func(m *Manifest) { m.Contributes.Pages[0].Path = "/example" }, "/plugins/"},
		{"首页组件尺寸", func(m *Manifest) { m.Contributes.HomeWidgets[0].DefaultSize.W = 3 }, "defaultSize.w"},
		{"局部 id 重复", func(m *Manifest) {
			m.Contributes.Pages = append(m.Contributes.Pages, m.Contributes.Pages[0])
		}, "重复"},
		{"主题颜色非法", func(m *Manifest) { m.Contributes.Themes[0].Light.Brand = "blue" }, "十六进制"},
	}
	for _, item := range badCases {
		manifest, _ := parseManifest([]byte(base))
		item.mutate(manifest)
		err := validateManifest(manifest, dir)
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("%s: 期望错误包含 %q，实际 %v", item.name, item.want, err)
		}
	}
}

func TestListEnablePermissionAndBundle(t *testing.T) {
	svc := newPluginTestService(t)
	writeTestPlugin(t, svc, "example.clock", validManifest("example.clock"), "export default 1;", ".a{}")
	// 损坏的插件：缺 entry 文件
	if err := os.MkdirAll(filepath.Join(svc.BaseDir, "plugins", "broken.plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(svc.BaseDir, "plugins", "broken.plugin", "manifest.json"), []byte(`{"schemaVersion":1,"id":"broken.plugin"}`), 0o644)

	list, err := svc.List()
	if err != nil {
		t.Fatalf("List 失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应发现 2 个插件目录，实际 %d", len(list))
	}
	// 排序：broken.plugin 在 example.clock 之前
	if list[0].ID != "broken.plugin" || list[0].Error == "" {
		t.Errorf("损坏插件应有 Error: %+v", list[0])
	}
	clock := list[1]
	if clock.Error != "" || clock.Manifest == nil {
		t.Fatalf("示例插件应校验通过: %+v", clock)
	}
	if clock.Enabled {
		t.Error("新发现的插件默认应为禁用")
	}

	if err := svc.SetEnabled("example.clock", true); err != nil {
		t.Fatalf("启用失败: %v", err)
	}
	list, _ = svc.List()
	if !list[1].Enabled {
		t.Error("启用后应保持 enabled=true")
	}

	if err := svc.SetPermission("example.clock", PermissionNetwork, false); err != nil {
		t.Fatalf("撤销权限失败: %v", err)
	}
	list, _ = svc.List()
	if len(list[1].RevokedPermissions) != 1 || list[1].RevokedPermissions[0] != PermissionNetwork {
		t.Errorf("撤销列表不正确: %v", list[1].RevokedPermissions)
	}
	if err := svc.SetPermission("example.clock", "host.library.read", false); err == nil {
		t.Error("未声明的权限不应允许撤销")
	}
	if err := svc.SetPermission("example.clock", PermissionNetwork, true); err != nil {
		t.Fatalf("恢复权限失败: %v", err)
	}

	bundle, err := svc.GetBundle("example.clock")
	if err != nil {
		t.Fatalf("GetBundle 失败: %v", err)
	}
	if bundle.Entry != "export default 1;" || bundle.Style != ".a{}" {
		t.Errorf("Bundle 内容不正确: %+v", bundle)
	}
	if _, err := svc.GetBundle("../evil"); err == nil {
		t.Error("非法 id 应拒绝")
	}
}

func TestStorageAtomicAndUninstallCleanup(t *testing.T) {
	svc := newPluginTestService(t)
	dir := writeTestPlugin(t, svc, "example.clock", validManifest("example.clock"), "export default 1;", ".a{}")

	if value, err := svc.StorageGet("example.clock", "missing"); err != nil || value != "" {
		t.Fatalf("缺失键应返回空串: value=%q err=%v", value, err)
	}
	if err := svc.StorageSet("example.clock", "theme", `{"dark":true,"count":3}`); err != nil {
		t.Fatalf("StorageSet 失败: %v", err)
	}
	if err := svc.StorageSet("example.clock", "n", `42`); err != nil {
		t.Fatalf("StorageSet 失败: %v", err)
	}
	value, err := svc.StorageGet("example.clock", "theme")
	if err != nil {
		t.Fatalf("StorageGet 失败: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil || parsed["dark"] != true {
		t.Errorf("读回的值不正确: %q err=%v", value, err)
	}
	if err := svc.StorageSet("example.clock", "bad", "not-json"); err == nil {
		t.Error("非法 JSON 应拒绝")
	}
	if err := svc.StorageRemove("example.clock", "n"); err != nil {
		t.Fatalf("StorageRemove 失败: %v", err)
	}
	if value, _ := svc.StorageGet("example.clock", "n"); value != "" {
		t.Errorf("删除后应读不到: %q", value)
	}
	if err := svc.SetEnabled("example.clock", true); err != nil {
		t.Fatal(err)
	}

	if err := svc.Uninstall("example.clock"); err != nil {
		t.Fatalf("卸载失败: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("插件目录应被删除: %v", err)
	}
	dataPath := filepath.Join(svc.BaseDir, "plugin-data", "example.clock.json")
	if _, err := os.Stat(dataPath); !os.IsNotExist(err) {
		t.Errorf("插件数据文件应被删除: %v", err)
	}
	list, _ := svc.List()
	if len(list) != 0 {
		t.Errorf("卸载后列表应为空: %+v", list)
	}
}

func TestHTTPRequestWhitelistAndPermissionRevoke(t *testing.T) {
	svc := newPluginTestService(t)
	writeTestPlugin(t, svc, "example.clock", validManifest("example.clock"), "export default 1;", ".a{}")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test", "ok")
		_, _ = w.Write([]byte("hello " + r.URL.Path))
	}))
	defer server.Close()

	resp, err := svc.HTTPRequest("example.clock", HTTPRequest{URL: server.URL + "/ping", Headers: map[string]string{"X-From": "plugin"}})
	if err != nil {
		t.Fatalf("HTTPRequest 失败: %v", err)
	}
	if resp.Status != 200 || resp.Body != "hello /ping" || resp.Headers["X-Test"] != "ok" {
		t.Errorf("响应不正确: %+v", resp)
	}

	if _, err := svc.HTTPRequest("example.clock", HTTPRequest{URL: "https://evil.com/x"}); err == nil || !strings.Contains(err.Error(), "白名单") {
		t.Errorf("非白名单域名应拒绝: %v", err)
	}
	if _, err := svc.HTTPRequest("example.clock", HTTPRequest{URL: "file:///etc/passwd"}); err == nil {
		t.Error("非 http(s) 应拒绝")
	}
	if err := svc.SetPermission("example.clock", PermissionNetwork, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.HTTPRequest("example.clock", HTTPRequest{URL: server.URL + "/ping"}); err == nil || !strings.Contains(err.Error(), "撤销") {
		t.Errorf("权限撤销后应报错: %v", err)
	}
}

func TestHostAllowedWildcard(t *testing.T) {
	hosts := []string{"api.example.com", "*.foo.com"}
	if !hostAllowed("api.example.com", hosts) {
		t.Error("精确匹配应命中")
	}
	if !hostAllowed("a.foo.com", hosts) || !hostAllowed("a.b.foo.com", hosts) {
		t.Error("*.foo.com 应匹配子域")
	}
	if hostAllowed("foo.com", hosts) {
		t.Error("*.foo.com 不应匹配根域")
	}
	if hostAllowed("evil-example.com", hosts) {
		t.Error("不应命中后缀相似的域名")
	}
}

func TestHostInfo(t *testing.T) {
	svc := newPluginTestService(t)
	info, err := svc.HostInfo()
	if err != nil {
		t.Fatalf("HostInfo 失败: %v", err)
	}
	if info.APIVersion != APIVersion || info.AppVersion != AppVersion {
		t.Errorf("版本信息不正确: %+v", info)
	}
	if info.PluginsDir != filepath.Join(svc.BaseDir, "plugins") {
		t.Errorf("插件目录不正确: %q", info.PluginsDir)
	}
}
