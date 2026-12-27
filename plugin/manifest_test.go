package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validManifest 返回一份各字段都合法的清单，供各测试复用/改写。
func validManifest() Manifest {
	return Manifest{
		Schema:      SchemaVersion,
		ID:          "com.example.hello",
		Name:        "示例插件",
		Version:     "1.2.3",
		Author:      "示例作者",
		Description: "演示声明式扩展点",
		Homepage:    "https://example.com",
		Permissions: []string{string(PermReadLibrary), string(PermProcess)},
		Settings: []Setting{
			{ID: "show_badge", Label: "显示徽标", Default: true},
		},
		Playbar: []PlaybarWidget{{ID: "open", Label: "打开插件", Action: "greet"}},
		Pages: []DeclaredPage{{
			ID:    "help",
			Title: "帮助",
			Sections: []PageSection{
				{Heading: "用法", Body: "点播放栏按钮即可。"},
			},
		}},
		Actions: []Action{
			{ID: "greet", Label: "打招呼", Kind: ActionCommand, Command: &CommandSpec{Path: "run.sh", TimeoutMS: 2000}},
			{ID: "open_plugins", Label: "打开插件页", Kind: ActionBuiltin, Builtin: "open_plugins"},
		},
	}
}

func TestManifestValidateOK(t *testing.T) {
	if err := validManifest().Validate(); err != nil {
		t.Fatalf("合法清单不应报错: %v", err)
	}
}

func TestManifestValidateErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Manifest)
		field  string
	}{
		{"schema", func(m *Manifest) { m.Schema = 2 }, "schema"},
		{"id-empty", func(m *Manifest) { m.ID = "" }, "id"},
		{"id-uppercase", func(m *Manifest) { m.ID = "Bad" }, "id"},
		{"id-traversal", func(m *Manifest) { m.ID = "../evil" }, "id"},
		{"name-empty", func(m *Manifest) { m.Name = "  " }, "name"},
		{"version", func(m *Manifest) { m.Version = "v1" }, "version"},
		{"homepage", func(m *Manifest) { m.Homepage = "ftp://x" }, "homepage"},
		{"unknown-perm", func(m *Manifest) { m.Permissions = []string{"root"} }, "permissions[0]"},
		{"dup-perm", func(m *Manifest) { m.Permissions = []string{"network", "network"} }, "permissions[1]"},
		{"action-kind", func(m *Manifest) { m.Actions[0].Kind = "weird" }, "actions[0].kind"},
		{"builtin-unknown", func(m *Manifest) { m.Actions[1].Builtin = "nope" }, "actions[1].builtin"},
		{"command-abs", func(m *Manifest) { m.Actions[0].Command.Path = "/bin/sh" }, "actions[0].command.path"},
		{"command-traversal", func(m *Manifest) { m.Actions[0].Command.Path = "../x" }, "actions[0].command.path"},
		{"command-no-spec", func(m *Manifest) { m.Actions[0].Command = nil }, "actions[0].command"},
		{"command-timeout", func(m *Manifest) { m.Actions[0].Command.TimeoutMS = 5 }, "actions[0].command.timeout_ms"},
		{"dup-setting", func(m *Manifest) { m.Settings = append(m.Settings, Setting{ID: "show_badge", Label: "x"}) }, "settings[1].id"},
		{"playbar-action", func(m *Manifest) { m.Playbar[0].Action = "missing" }, "playbar[0].action"},
		{"dup-page", func(m *Manifest) { m.Pages = append(m.Pages, DeclaredPage{ID: "help", Title: "x"}) }, "pages[1].id"},
		{"dep-bad-id", func(m *Manifest) { m.Dependencies = map[string]string{"Bad": ">=1.0.0"} }, "dependencies.Bad"},
		{"dep-empty-range", func(m *Manifest) { m.Dependencies = map[string]string{"a.b": ""} }, "dependencies.a.b"},
		{"dep-bad-range", func(m *Manifest) { m.Dependencies = map[string]string{"a.b": "^1.0.0"} }, "dependencies.a.b"},
		{"dep-self", func(m *Manifest) { m.Dependencies = map[string]string{m.ID: ">=1.0.0"} }, "dependencies.com.example.hello"},
		{"optional-conflict", func(m *Manifest) {
			m.OptionalDependencies = map[string]string{"a.b": ">=1.0.0"}
			m.Conflicts = map[string]string{"a.b": "<2.0.0"}
		}, "optionalDependencies.a.b"},
		{"dep-optional-contradiction", func(m *Manifest) {
			m.Dependencies = map[string]string{"a.b": ">=1.0.0"}
			m.OptionalDependencies = map[string]string{"a.b": ">=1.0.0"}
		}, "dependencies.a.b"},
		{"dep-conflict-contradiction", func(m *Manifest) {
			m.Dependencies = map[string]string{"a.b": ">=1.0.0"}
			m.Conflicts = map[string]string{"a.b": "<2.0.0"}
		}, "dependencies.a.b"},
		{"load-after-bad", func(m *Manifest) { m.LoadAfter = []string{"Bad"} }, "loadAfter[0]"},
		{"load-after-self", func(m *Manifest) { m.LoadAfter = []string{m.ID} }, "loadAfter[0]"},
		{"load-after-dup", func(m *Manifest) { m.LoadAfter = []string{"a.b", "a.b"} }, "loadAfter[1]"},
		{"load-both", func(m *Manifest) {
			m.LoadAfter = []string{"a.b"}
			m.LoadBefore = []string{"a.b"}
		}, "loadAfter.a.b"},
		{"cap-unknown", func(m *Manifest) { m.Capabilities = []string{"graphics"} }, "capabilities[0]"},
		{"cap-dup", func(m *Manifest) { m.Capabilities = []string{"settings", "settings"} }, "capabilities[1]"},
		{"cap-process-no-perm", func(m *Manifest) {
			m.Permissions = []string{string(PermReadLibrary)}
			m.Capabilities = []string{"process"}
		}, "capabilities"},
		{"cap-storage-no-perm", func(m *Manifest) { m.Capabilities = []string{"storage"} }, "capabilities"},
		{"platform-unknown", func(m *Manifest) { m.Platforms = []string{"android"} }, "platforms[0]"},
		{"platform-dup", func(m *Manifest) { m.Platforms = []string{"linux", "linux"} }, "platforms[1]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validManifest()
			tc.mutate(&m)
			err := m.Validate()
			if err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
			var verrs ValidationErrors
			if !errors.As(err, &verrs) {
				t.Fatalf("错误类型应为 ValidationErrors，实际 %T", err)
			}
			found := false
			for _, ve := range verrs {
				if ve.Field == tc.field {
					found = true
				}
			}
			if !found {
				t.Fatalf("未命中字段 %q，实际错误: %v", tc.field, err)
			}
		})
	}
}

func TestManifestValidateAggregatesMultiple(t *testing.T) {
	m := validManifest()
	m.Name = ""
	m.Version = "bad"
	m.Permissions = []string{"root"}
	err := m.Validate()
	var verrs ValidationErrors
	if !errors.As(err, &verrs) {
		t.Fatalf("应为聚合错误，实际 %T", err)
	}
	if len(verrs) < 3 {
		t.Fatalf("应聚合 ≥3 条错误，实际 %d: %v", len(verrs), err)
	}
	if !strings.Contains(err.Error(), "name") {
		t.Fatalf("聚合错误应含 name 字段: %v", err)
	}
}

func TestPermissionLookup(t *testing.T) {
	if info, ok := LookupPermission(string(PermProcess)); !ok || info.Risk != RiskHigh {
		t.Fatalf("process.execute 应为高风险，实际 %+v ok=%v", info, ok)
	}
	if info, ok := LookupPermission(string(PermStorage)); !ok || info.Risk != RiskLow {
		t.Fatalf("storage 应为低风险，实际 %+v ok=%v", info, ok)
	}
	if _, ok := LookupPermission("nope"); ok {
		t.Fatal("未知权限不应命中")
	}
	if len(AllPermissions()) != 8 {
		t.Fatalf("权限数量应为 8，实际 %d", len(AllPermissions()))
	}
}

func TestManifestDependencyFieldsValid(t *testing.T) {
	m := validManifest()
	m.Dependencies = map[string]string{"base.lib": ">=1.0.0 <2.0.0"}
	m.OptionalDependencies = map[string]string{"extra.ui": "1.2.3"}
	m.Conflicts = map[string]string{"old.plugin": "<0.9.0"}
	m.LoadAfter = []string{"base.lib"}
	m.LoadBefore = []string{"extra.ui"}
	m.Capabilities = []string{"settings", "playbar", "pages", "actions", "process"}
	m.Platforms = []string{"linux", "windows"}
	if err := m.Validate(); err != nil {
		t.Fatalf("合法依赖字段不应报错: %v", err)
	}
}

func TestManifestSupportsPlatform(t *testing.T) {
	m := validManifest()
	if !m.SupportsPlatform("windows") {
		t.Fatal("空 platforms 应表示全平台")
	}
	m.Platforms = []string{"linux", "macos"}
	if !m.SupportsPlatform("linux") || m.SupportsPlatform("windows") {
		t.Fatalf("平台判断不符: %v", m.Platforms)
	}
	if got := m.PlatformLabel(); got != "Linux、macOS" {
		t.Fatalf("平台文案不符: %q", got)
	}
	other := "windows"
	if CurrentPlatform() == "windows" {
		other = "linux"
	}
	m.Platforms = []string{other}
	if m.SupportsCurrentPlatform() {
		t.Fatalf("当前平台 %s 不应被仅 %s 的列表支持", CurrentPlatform(), other)
	}
}

func TestSupportedCapabilities(t *testing.T) {
	caps := SupportedCapabilities()
	if len(caps) != 7 {
		t.Fatalf("能力数量应为 7，实际 %v", caps)
	}
	for _, want := range []string{"actions", "pages", "playbar", "process", "render", "settings", "storage"} {
		found := false
		for _, cap := range caps {
			if cap == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("缺少能力 %s: %v", want, caps)
		}
	}
}

func TestReadManifestRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	cases := []string{
		`{"schema":1,"id":"com.example.hello","name":"x","version":"1.0.0","render":{"type":"qml"}}`,
		`{"schema":1,"id":"com.example.hello","name":"x","version":"1.0.0","windows":[]}`,
		`{"schema":1,"id":"com.example.hello","name":"x","version":"1.0.0"} {}`,
	}
	for i, body := range cases {
		if err := os.WriteFile(filepath.Join(dir, manifestFileName), []byte(body), 0o600); err != nil {
			t.Fatalf("写清单失败: %v", err)
		}
		if _, err := readManifest(dir); err == nil {
			t.Fatalf("第 %d 个非法清单应被拒绝", i)
		}
	}
}
