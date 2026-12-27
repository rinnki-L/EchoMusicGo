package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validRenderManifest 在基础合法清单上挂一个使用全部原语的渲染页。
func validRenderManifest() Manifest {
	m := validManifest()
	y := true
	m.Render = &RenderSpec{Pages: []RenderPage{{
		ID:       "dashboard",
		Title:    "示例面板",
		Subtitle: "声明式渲染",
		Root: RenderNode{
			Type:       RenderStack,
			Gap:        8,
			Padding:    12,
			Background: "surface",
			Radius:     10,
			Children: []RenderNode{
				{Type: RenderText, Text: "你好", FontSize: 16, FontWeight: "semibold", Wrap: &y},
				{Type: RenderRow, Gap: 6, Children: []RenderNode{
					{Type: RenderImage, Src: "images/logo.png", Width: 64, Height: 64, Fit: "contain"},
					{Type: RenderRect, Width: 120, Height: 2, Color: "#334455"},
				}},
				{Type: RenderScroll, Direction: "vertical", Height: 120, Children: []RenderNode{
					{Type: RenderText, Text: "滚动内容", Color: "muted"},
				}},
				{Type: RenderButton, Label: "运行", Action: "greet", Variant: "primary"},
				{Type: RenderButton, Label: "打开插件页", Action: "open_plugins"},
			},
		},
	}}}
	return m
}

func TestRenderManifestValidateOK(t *testing.T) {
	if err := validRenderManifest().Validate(); err != nil {
		t.Fatalf("合法渲染清单不应报错: %v", err)
	}
}

func TestRenderUnknownFieldsRejected(t *testing.T) {
	cases := []struct {
		name string
		json string
		want string
	}{
		{
			name: "render-unknown-field",
			json: `{"schema":1,"id":"a.b","name":"x","version":"1.0.0","render":{"pages":[],"script":"alert(1)"}}`,
			want: "unknown field",
		},
		{
			name: "page-unknown-field",
			json: `{"schema":1,"id":"a.b","name":"x","version":"1.0.0","render":{"pages":[{"id":"p","title":"x","url":"https://x","root":{"type":"text","text":"x"}}]}}`,
			want: "unknown field",
		},
		{
			name: "node-unknown-field",
			json: `{"schema":1,"id":"a.b","name":"x","version":"1.0.0","render":{"pages":[{"id":"p","title":"x","root":{"type":"text","text":"x","src":"a.png"}}]}}`,
			want: `组件 text 含未知字段 "src"`,
		},
		{
			name: "node-unknown-component",
			json: `{"schema":1,"id":"a.b","name":"x","version":"1.0.0","render":{"pages":[{"id":"p","title":"x","root":{"type":"webview","text":"x"}}]}}`,
			want: "未知渲染组件",
		},
		{
			name: "node-missing-type",
			json: `{"schema":1,"id":"a.b","name":"x","version":"1.0.0","render":{"pages":[{"id":"p","title":"x","root":{"text":"x"}}]}}`,
			want: "缺少 type",
		},
		{
			name: "text-children",
			json: `{"schema":1,"id":"a.b","name":"x","version":"1.0.0","render":{"pages":[{"id":"p","title":"x","root":{"type":"text","text":"x","children":[]}}]}}`,
			want: `组件 text 含未知字段 "children"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var m Manifest
			err := decodeManifest([]byte(tc.json), &m)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("期望包含 %q 的错误，实际 %v", tc.want, err)
			}
		})
	}
}

func TestRenderValidationErrors(t *testing.T) {
	deep := RenderNode{Type: RenderText, Text: "底"}
	for i := 0; i < maxRenderDepth; i++ {
		deep = RenderNode{Type: RenderStack, Children: []RenderNode{deep}}
	}
	many := make([]RenderNode, 0, maxRenderChildren+1)
	for i := 0; i <= maxRenderChildren; i++ {
		many = append(many, RenderNode{Type: RenderText, Text: "x"})
	}
	cases := []struct {
		name   string
		mutate func(*Manifest)
		field  string
	}{
		{"page-id", func(m *Manifest) { m.Render.Pages[0].ID = "Bad" }, "render.pages[0].id"},
		{"dup-page", func(m *Manifest) {
			m.Render.Pages = append(m.Render.Pages, RenderPage{ID: "dashboard", Title: "x", Root: RenderNode{Type: RenderText, Text: "x"}})
		}, "render.pages[1].id"},
		{"page-title", func(m *Manifest) { m.Render.Pages[0].Title = " " }, "render.pages[0].title"},
		{"text-empty", func(m *Manifest) { m.Render.Pages[0].Root.Children[0].Text = " " }, "render.pages[0].root.children[0].text"},
		{"text-too-long", func(m *Manifest) {
			m.Render.Pages[0].Root.Children[0].Text = strings.Repeat("长", maxRenderTextLen+1)
		}, "render.pages[0].root.children[0].text"},
		{"font-too-big", func(m *Manifest) { m.Render.Pages[0].Root.Children[0].FontSize = 100 }, "render.pages[0].root.children[0].fontSize"},
		{"font-weight", func(m *Manifest) { m.Render.Pages[0].Root.Children[0].FontWeight = "black" }, "render.pages[0].root.children[0].fontWeight"},
		{"image-abs", func(m *Manifest) {
			m.Render.Pages[0].Root.Children[1].Children[0].Src = "/etc/passwd.png"
		}, "render.pages[0].root.children[1].children[0].src"},
		{"image-traversal", func(m *Manifest) {
			m.Render.Pages[0].Root.Children[1].Children[0].Src = "../outside.png"
		}, "render.pages[0].root.children[1].children[0].src"},
		{"image-extension", func(m *Manifest) {
			m.Render.Pages[0].Root.Children[1].Children[0].Src = "run.sh"
		}, "render.pages[0].root.children[1].children[0].src"},
		{"image-size", func(m *Manifest) { m.Render.Pages[0].Root.Children[1].Children[0].Width = 0 }, "render.pages[0].root.children[1].children[0].width"},
		{"rect-color", func(m *Manifest) { m.Render.Pages[0].Root.Children[1].Children[1].Color = "" }, "render.pages[0].root.children[1].children[1].color"},
		{"rect-color-bad", func(m *Manifest) { m.Render.Pages[0].Root.Children[1].Children[1].Color = "url(x)" }, "render.pages[0].root.children[1].children[1].color"},
		{"button-action", func(m *Manifest) { m.Render.Pages[0].Root.Children[3].Action = "missing" }, "render.pages[0].root.children[3].action"},
		{"button-label", func(m *Manifest) { m.Render.Pages[0].Root.Children[3].Label = "" }, "render.pages[0].root.children[3].label"},
		{"button-variant", func(m *Manifest) { m.Render.Pages[0].Root.Children[3].Variant = "ghost" }, "render.pages[0].root.children[3].variant"},
		{"scroll-direction", func(m *Manifest) { m.Render.Pages[0].Root.Children[2].Direction = "diagonal" }, "render.pages[0].root.children[2].direction"},
		{"gap", func(m *Manifest) { m.Render.Pages[0].Root.Gap = maxRenderSpace + 1 }, "render.pages[0].root.gap"},
		{"padding", func(m *Manifest) { m.Render.Pages[0].Root.Padding = -1 }, "render.pages[0].root.padding"},
		{"radius", func(m *Manifest) { m.Render.Pages[0].Root.Radius = maxRenderRadius + 1 }, "render.pages[0].root.radius"},
		{"children-limit", func(m *Manifest) { m.Render.Pages[0].Root.Children = many }, "render.pages[0].root.children"},
		{"image-limit", func(m *Manifest) {
			imgs := make([]RenderNode, 0, maxRenderImages+1)
			for i := 0; i <= maxRenderImages; i++ {
				imgs = append(imgs, RenderNode{Type: RenderImage, Src: "a.png", Width: 8, Height: 8})
			}
			m.Render.Pages[0].Root.Children = imgs
		}, "render.pages[0].root"},
		{"depth-limit", func(m *Manifest) { m.Render.Pages[0].Root = deep }, "render.pages[0].root"},
		{"too-many-pages", func(m *Manifest) {
			for i := 0; i < maxRenderPages; i++ {
				m.Render.Pages = append(m.Render.Pages, RenderPage{ID: "p" + strings.Repeat("x", i+1), Title: "x", Root: RenderNode{Type: RenderText, Text: "x"}})
			}
		}, "render.pages"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validRenderManifest()
			tc.mutate(&m)
			err := m.Validate()
			if err == nil {
				t.Fatal("期望校验失败，实际通过")
			}
			var verrs ValidationErrors
			if !errors.As(err, &verrs) {
				t.Fatalf("错误类型应为 ValidationErrors，实际 %T", err)
			}
			found := false
			for _, ve := range verrs {
				if ve.Field == tc.field || strings.HasPrefix(ve.Field, tc.field+".") {
					found = true
				}
			}
			if !found {
				t.Fatalf("未找到字段 %q，实际 %v", tc.field, verrs)
			}
		})
	}
}

func TestRenderPagesOnlyActive(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validRenderManifest()
	writePlugin(t, src, m)
	if err := os.MkdirAll(filepath.Join(src, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "images", "logo.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("InstallDir: %v", err)
	}
	if got := mgr.RenderPages(); len(got) != 0 {
		t.Fatalf("停用插件不应贡献渲染页: %+v", got)
	}
	if err := mgr.SetPermissions(m.ID, m.Permissions); err != nil {
		t.Fatal(err)
	}
	if err := mgr.SetEnabled(m.ID, true); err != nil {
		t.Fatal(err)
	}
	got := mgr.RenderPages()
	if len(got) != 1 || got[0].Page.ID != "dashboard" || got[0].PluginID != m.ID {
		t.Fatalf("活动插件应贡献渲染页: %+v", got)
	}
	if len(got[0].Actions) != len(m.Actions) {
		t.Fatalf("渲染页应带动作表: %+v", got[0].Actions)
	}
	if err := mgr.SetEnabled(m.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := mgr.RenderPages(); len(got) != 0 {
		t.Fatalf("停用后不应贡献渲染页: %+v", got)
	}
}

func TestResolveAssetControlled(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validRenderManifest()
	writePlugin(t, src, m)
	if err := os.MkdirAll(filepath.Join(src, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	imgPath := filepath.Join(src, "images", "logo.png")
	if err := os.WriteFile(imgPath, []byte("not really png"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr, err := OpenManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ResolveAsset(m.ID, "images/logo.png"); err == nil {
		t.Fatal("停用插件不应解析图片")
	}
	if err := mgr.SetPermissions(m.ID, m.Permissions); err != nil {
		t.Fatal(err)
	}
	if err := mgr.SetEnabled(m.ID, true); err != nil {
		t.Fatal(err)
	}
	got, err := mgr.ResolveAsset(m.ID, "images/logo.png")
	if err != nil {
		t.Fatalf("合法图片应解析成功: %v", err)
	}
	if !filepath.IsAbs(got) || !strings.HasSuffix(got, filepath.Join("images", "logo.png")) {
		t.Fatalf("解析结果不符: %s", got)
	}
	for _, bad := range []string{"../plugin.json", "/etc/passwd.png", `images\logo.png`, "images/logo.txt", ""} {
		if _, err := mgr.ResolveAsset(m.ID, bad); err == nil {
			t.Fatalf("非法图片路径应拒绝: %q", bad)
		}
	}
	// 符号链接即使扩展名合法也不能把读取带出插件目录。
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry, _ := mgr.Get(m.ID)
	link := filepath.Join(entry.Dir, "images", "link.png")
	if err := os.Symlink(outside, link); err == nil {
		if _, err := mgr.ResolveAsset(m.ID, "images/link.png"); err == nil {
			t.Fatal("符号链接不应被解析")
		}
	}
}

func TestRenderManifestJSONRoundTrip(t *testing.T) {
	m := validRenderManifest()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back Manifest
	if err := decodeManifest(data, &back); err != nil {
		t.Fatalf("序列化再解析失败: %v", err)
	}
	if back.Render == nil || len(back.Render.Pages) != 1 || back.Render.Pages[0].Root.Type != RenderStack {
		t.Fatalf("渲染页往返不符: %+v", back.Render)
	}
}
