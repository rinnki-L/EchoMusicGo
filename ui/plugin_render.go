package ui

// 声明式渲染页面的宿主渲染器（Phase 1）。
//
// 插件清单里的 render.pages 已由 plugin 包按白名单严格校验；这里只负责把
// 受限原语翻译成 MyGo 原生控件。渲染器仍做一次防御性边界收敛（尺寸、颜色、
// 图片存在性），并且不执行任何插件代码。
//
// 图片是唯一的外部资源：plugin.ResolveAsset 只解析插件目录内的普通图片文件，
// 解码前再检查文件大小与像素尺寸，超限显示占位而不是让界面 OOM。

import (
	"bytes"
	"image"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
)

// pluginRenderContext 是一次页面渲染的上下文：按钮动作解析所需的插件身份
// 与动作表。
type pluginRenderContext struct {
	pluginID string
	actions  map[string]PluginAction
}

const (
	pluginImageMaxBytes  = 8 << 20
	pluginImageMaxSide   = 2048
	pluginImageMaxPixels = 4_000_000
	pluginImageDecodeMax = 768
)

// pluginRenderPageView 画当前打开的插件渲染页。
func (s *Shell) pluginRenderPageView(c *ui.Context) {
	page := s.pluginRenderView
	t := c.Theme()
	if page == nil {
		pageHeader(c, "插件页面", "")
		ui.Text(c, "没有可显示的插件页面").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	actions := make(map[string]PluginAction, len(page.Actions))
	for _, a := range page.Actions {
		actions[a.ID] = a
	}
	ctx := pluginRenderContext{pluginID: page.PluginID, actions: actions}
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, page.Title, page.Subtitle, func() {
			if pluginTextButton(c, t, "返回插件").Clicked() {
				s.pluginRenderView = nil
				s.navigate(pagePlugins)
			}
		})
		ui.Text(c, "来自插件："+page.PluginName+" · 声明式页面（无脚本）").
			FontSize(CaptionSize).TextColor(t.TextMuted).SingleLine()
		pageScroll(c, 10, func() {
			s.pluginRenderNode(c, t, ctx, page.Root)
		})
	})
}

// pluginRenderNode 递归绘制一个渲染节点。
func (s *Shell) pluginRenderNode(c *ui.Context, t *ui.Theme, ctx pluginRenderContext, n PluginRenderNode) {
	switch n.Type {
	case "stack":
		s.pluginRenderContainer(c, t, ctx, n, ui.Column(c))
	case "row":
		s.pluginRenderContainer(c, t, ctx, n, ui.Row(c))
	case "scroll":
		if n.Direction == "horizontal" {
			s.pluginRenderContainer(c, t, ctx, n, ui.ScrollHorizontal(c))
		} else {
			s.pluginRenderContainer(c, t, ctx, n, ui.Scroll(c))
		}
	case "text":
		s.pluginRenderText(c, t, n)
	case "image":
		s.pluginRenderImage(c, t, ctx, n)
	case "rect":
		s.pluginRenderRect(c, t, n)
	case "button":
		s.pluginRenderButton(c, t, ctx, n)
	default:
		// 清单校验已拒绝未知组件；手工构造的树仍不允许静默画成空。
		ui.Text(c, "不支持的渲染组件："+n.Type).FontSize(CaptionSize).TextColor(t.Danger).Wrap()
	}
}

func (s *Shell) pluginRenderContainer(c *ui.Context, t *ui.Theme, ctx pluginRenderContext, n PluginRenderNode, el ui.Element) {
	if n.Gap > 0 {
		el = el.Gap(float32(pluginClamp(n.Gap, 0, 64)))
	}
	if n.Padding > 0 {
		el = el.Padding(float32(pluginClamp(n.Padding, 0, 64)))
	}
	if n.Width > 0 {
		el = el.Width(float32(pluginClamp(n.Width, 1, 4096)))
	}
	if n.Height > 0 {
		el = el.Height(float32(pluginClamp(n.Height, 1, 4096)))
	}
	if n.Radius > 0 {
		el = el.Radius(float32(pluginClamp(n.Radius, 0, 256)))
	}
	if n.Background != "" {
		el = el.Background(pluginRenderColor(t, n.Background, ui.Transparent))
	}
	if n.BorderWidth > 0 && n.BorderColor != "" {
		el = el.Border(float32(pluginClamp(n.BorderWidth, 0, 8)),
			pluginRenderColor(t, n.BorderColor, t.Border))
	}
	el.Children(func() {
		for _, child := range n.Children {
			s.pluginRenderNode(c, t, ctx, child)
		}
	})
}

func (s *Shell) pluginRenderText(c *ui.Context, t *ui.Theme, n PluginRenderNode) {
	size := n.FontSize
	if size <= 0 {
		size = 14
	}
	el := ui.Text(c, n.Text).
		FontSize(float32(pluginClamp(size, 8, 48))).
		TextColor(pluginRenderColor(t, n.Color, t.Text))
	switch n.FontWeight {
	case "medium":
		el = el.FontWeight(500)
	case "semibold":
		el = el.FontWeight(600)
	case "bold":
		el = el.FontWeight(700)
	case "regular", "":
		el = el.FontWeight(400)
	}
	if n.Wrap {
		el = el.Wrap()
	} else {
		el = el.SingleLine()
	}
	switch n.Align {
	case "center":
		el = el.TextAlign(ui.Center)
	case "right":
		el = el.TextAlign(ui.End)
	}
	if n.Width > 0 {
		el = el.Width(float32(pluginClamp(n.Width, 1, 4096)))
	}
}

func (s *Shell) pluginRenderImage(c *ui.Context, t *ui.Theme, ctx pluginRenderContext, n PluginRenderNode) {
	w := float32(pluginClamp(n.Width, 1, 4096))
	h := float32(pluginClamp(n.Height, 1, 4096))
	radius := float32(pluginClamp(n.Radius, 0, 256))
	bm, reason := s.pluginBitmap(ctx.pluginID, n.Src)
	if bm == nil {
		ui.Column(c).Width(w).Height(h).Background(t.Surface).Border(0.5, t.Border).
			Radius(radius).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "图片不可用").FontSize(CaptionSize).TextColor(t.TextMuted)
			if reason != "" {
				ui.Text(c, reason).FontSize(11).TextColor(t.TextMuted).Wrap()
			}
		})
		return
	}
	el := ui.Image(c, bm).Width(w).Height(h)
	switch n.Fit {
	case "contain":
		el = el.Fit(ui.Contain)
	case "fill":
		el = el.Fit(ui.FillBox)
	default:
		el = el.Fit(ui.Cover)
	}
	if radius > 0 {
		el = el.Radius(radius)
	}
}

func (s *Shell) pluginRenderRect(c *ui.Context, t *ui.Theme, n PluginRenderNode) {
	w := float32(pluginClamp(n.Width, 1, 4096))
	h := float32(pluginClamp(n.Height, 1, 4096))
	el := ui.Box(c).Width(w).Height(h).
		Background(pluginRenderColor(t, n.Color, t.Surface))
	if n.Radius > 0 {
		el = el.Radius(float32(pluginClamp(n.Radius, 0, 256)))
	}
	if n.BorderWidth > 0 && n.BorderColor != "" {
		el = el.Border(float32(pluginClamp(n.BorderWidth, 0, 8)),
			pluginRenderColor(t, n.BorderColor, t.Border))
	}
}

func (s *Shell) pluginRenderButton(c *ui.Context, t *ui.Theme, ctx pluginRenderContext, n PluginRenderNode) {
	label := n.Label
	b := ui.ButtonBase(c).Height(34).PaddingX(14).Radius(8).Label(label)
	bg := t.SurfaceHover
	fg := t.Text
	switch n.Variant {
	case "primary":
		bg = t.Accent
		fg = t.AccentText
	case "danger":
		bg = t.Danger
		fg = ui.Hex("#ffffff")
	}
	if n.Variant == "" || n.Variant == "secondary" {
		b = b.Border(0.5, t.Border)
	}
	b = b.Background(bg)
	if n.Width > 0 {
		b = b.Width(float32(pluginClamp(n.Width, 0, 512)))
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		s.runPluginRenderAction(ctx, n.Action)
	}
}

// pluginBitmap 读取并缓存插件图片。key 由插件 id 与相对路径组成；失败原因
// 也缓存，避免每帧重复读盘/解码。
func (s *Shell) pluginBitmap(pluginID, src string) (*ui.Bitmap, string) {
	key := pluginID + "\x00" + src
	if s.pluginImages != nil {
		if bm, ok := s.pluginImages[key]; ok {
			return bm, ""
		}
	}
	if s.pluginImageErrs != nil {
		if reason, ok := s.pluginImageErrs[key]; ok {
			return nil, reason
		}
	}
	fail := func(reason string) (*ui.Bitmap, string) {
		if s.pluginImageErrs == nil {
			s.pluginImageErrs = map[string]string{}
		}
		s.pluginImageErrs[key] = reason
		return nil, reason
	}
	if s.deps.Plugin.ResolveAsset == nil {
		return fail("未接入插件资源服务")
	}
	path, err := s.deps.Plugin.ResolveAsset(pluginID, src)
	if err != nil {
		return fail(s.briefReason(err))
	}
	info, err := os.Stat(path)
	if err != nil {
		return fail("读取图片失败")
	}
	if info.Size() > pluginImageMaxBytes {
		return fail("图片文件过大")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fail("读取图片失败")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fail("图片格式无法解码")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > pluginImageMaxSide ||
		cfg.Height > pluginImageMaxSide ||
		int64(cfg.Width)*int64(cfg.Height) > pluginImageMaxPixels {
		return fail("图片尺寸过大")
	}
	bm, err := ui.DecodeBitmapScaled(data, pluginImageDecodeMax)
	if err != nil {
		return fail("图片解码失败")
	}
	if s.pluginImages == nil {
		s.pluginImages = map[string]*ui.Bitmap{}
	}
	s.pluginImages[key] = bm
	return bm, ""
}

// pluginRenderColor 把清单里的颜色 token / 十六进制转换成当前主题颜色。
// 校验层已经拒绝非法值；这里遇到意外值退回 fallback，不让 ui.Hex panic。
func pluginRenderColor(t *ui.Theme, value string, fallback ui.Color) ui.Color {
	value = strings.TrimSpace(value)
	switch value {
	case "":
		return fallback
	case "text":
		return t.Text
	case "muted":
		return t.TextMuted
	case "accent":
		return t.Accent
	case "accentText":
		return t.AccentText
	case "surface":
		return t.Surface
	case "surfaceHover":
		return t.SurfaceHover
	case "border":
		return t.Border
	case "danger":
		return t.Danger
	case "background":
		return t.Background
	case "transparent":
		return ui.Transparent
	}
	if pluginValidHexColor(value) {
		return ui.Hex(value)
	}
	return fallback
}

func pluginValidHexColor(s string) bool {
	if len(s) < 4 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	switch len(s) - 1 {
	case 3, 4, 6, 8:
		return true
	}
	return false
}

func pluginClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
