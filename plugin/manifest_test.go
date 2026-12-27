package plugin

import (
	"errors"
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
	if _, ok := LookupPermission("nope"); ok {
		t.Fatal("未知权限不应命中")
	}
	if len(AllPermissions()) != 7 {
		t.Fatalf("权限数量应为 7，实际 %d", len(AllPermissions()))
	}
}
