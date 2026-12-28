package plugin

// 声明式渲染扩展（Phase 1）：插件在清单里用 JSON 描述一棵受限的组件树，
// 宿主把这些原语翻译成 MyGo 原生控件。它不是 QML/JS 运行时，也不执行任何
// 插件代码：组件、属性、颜色、图片路径与动作引用全部按白名单严格校验，
// 未知组件或未知字段在解析清单时直接拒绝。
//
// 支持的原语（大小写不敏感地称为 Stack/Row/Text/Image/Rect/Button/Scroll，
// JSON 里统一用小写 type）：
//   stack   纵向排列（ui.Column）
//   row     横向排列（ui.Row）
//   text    文本
//   image   插件目录内的图片文件
//   rect    纯色/带边框的矩形
//   button  触发清单声明的动作或宿主内置动作
//   scroll  有界滚动区域（vertical / horizontal）
//
// 这是一个刻意很小的子集：没有脚本、没有事件系统、没有网络 URL、没有
// 任意坐标绘制，避免把一套通用 UI 运行时塞进插件边界。

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// 渲染组件的 type 值。
const (
	RenderStack  = "stack"
	RenderRow    = "row"
	RenderText   = "text"
	RenderImage  = "image"
	RenderRect   = "rect"
	RenderButton = "button"
	RenderScroll = "scroll"
)

// 渲染树限制：防止超大/深嵌套/恶意清单拖垮布局或内存。
const (
	maxRenderPages       = 16
	maxRenderNodes       = 256
	maxRenderDepth       = 12
	maxRenderChildren    = 32
	maxRenderImages      = 16
	maxRenderTextLen     = 2000
	maxRenderLabelLen    = 100
	maxRenderDimension   = 4096
	maxRenderFontSize    = 48
	maxRenderSpace       = 64
	maxRenderRadius      = 256
	maxRenderBorderWidth = 8
	maxRenderButtonWidth = 512
)

var (
	renderColorHex  = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	renderImageExts = map[string]bool{
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true,
	}
)

// 渲染颜色既可用主题语义 token，也可用 #RGB/#RGBA/#RRGGBB/#RRGGBBAA。
var renderColorTokens = map[string]bool{
	"text":         true,
	"muted":        true,
	"accent":       true,
	"accentText":   true,
	"surface":      true,
	"surfaceHover": true,
	"border":       true,
	"danger":       true,
	"background":   true,
	"transparent":  true,
}

// RenderSpec 是清单里的 render 段：页面的声明式渲染树。
type RenderSpec struct {
	Pages []RenderPage `json:"pages,omitempty"`
}

// RenderPage 是插件贡献的一个可导航页面。root 必须是一棵合法的渲染树。
type RenderPage struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Subtitle string     `json:"subtitle,omitempty"`
	Root     RenderNode `json:"root"`
}

// RenderNode 是渲染树的一个节点。为了避免不同组件共享一大坨宽松字段，
// UnmarshalJSON 按 type 精确限定允许出现的键：例如 text 节点写了 children
// 或 button 节点写了 src 都会直接报错。
type RenderNode struct {
	Type string `json:"type"`

	// 布局（stack / row / scroll，以及允许固定宽度的 text/button）。
	Children []RenderNode `json:"children,omitempty"`
	Gap      float64      `json:"gap,omitempty"`
	Padding  float64      `json:"padding,omitempty"`
	Width    float64      `json:"width,omitempty"`
	Height   float64      `json:"height,omitempty"`
	Radius   float64      `json:"radius,omitempty"`

	// 容器/矩形外观。
	Background  string  `json:"background,omitempty"`
	BorderColor string  `json:"borderColor,omitempty"`
	BorderWidth float64 `json:"borderWidth,omitempty"`

	// text。
	Text       string  `json:"text,omitempty"`
	FontSize   float64 `json:"fontSize,omitempty"`
	FontWeight string  `json:"fontWeight,omitempty"`
	Color      string  `json:"color,omitempty"`
	Wrap       *bool   `json:"wrap,omitempty"`
	Align      string  `json:"align,omitempty"`

	// image。
	Src string `json:"src,omitempty"`
	Fit string `json:"fit,omitempty"`

	// button。
	Label   string `json:"label,omitempty"`
	Action  string `json:"action,omitempty"`
	Variant string `json:"variant,omitempty"`

	// scroll。
	Direction string `json:"direction,omitempty"`
}

// renderNodeFields 是每种组件允许出现的 JSON 键（type 恒在）。
var renderNodeFields = map[string]map[string]bool{
	RenderStack:  fieldSet("children", "gap", "padding", "width", "height", "background", "radius", "borderColor", "borderWidth"),
	RenderRow:    fieldSet("children", "gap", "padding", "width", "height", "background", "radius", "borderColor", "borderWidth"),
	RenderScroll: fieldSet("children", "gap", "padding", "width", "height", "background", "radius", "borderColor", "borderWidth", "direction"),
	RenderText:   fieldSet("text", "fontSize", "fontWeight", "color", "wrap", "align", "width"),
	RenderImage:  fieldSet("src", "width", "height", "fit", "radius"),
	RenderRect:   fieldSet("width", "height", "color", "radius", "borderColor", "borderWidth"),
	RenderButton: fieldSet("label", "action", "variant", "width"),
}

func fieldSet(names ...string) map[string]bool {
	out := make(map[string]bool, len(names)+1)
	out["type"] = true
	for _, name := range names {
		out[name] = true
	}
	return out
}

// UnmarshalJSON 实现组件的严格联合解码：先按 type 检查字段集合，再解到
// 结构体。未知 type、缺少 type、不属于该组件的字段都直接报错。
func (n *RenderNode) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("render 节点必须是 JSON 对象: %w", err)
	}
	var kind string
	if v, ok := raw["type"]; !ok {
		return errors.New("render 节点缺少 type")
	} else if err := json.Unmarshal(v, &kind); err != nil || strings.TrimSpace(kind) == "" {
		return errors.New("render 节点的 type 必须是非空字符串")
	}
	kind = strings.TrimSpace(kind)
	allowed, ok := renderNodeFields[kind]
	if !ok {
		return fmt.Errorf("未知渲染组件 %q", kind)
	}
	for key := range raw {
		if !allowed[key] {
			return fmt.Errorf("组件 %s 含未知字段 %q", kind, key)
		}
	}
	type plain RenderNode
	var out plain
	if err := json.Unmarshal(data, &out); err != nil {
		return err
	}
	out.Type = kind
	*n = RenderNode(out)
	return nil
}

// validateRenderBlock 校验清单的 render 段。actionIDs 是已声明的动作集合。
func (m Manifest) validateRenderBlock(add func(field, msg string)) {
	if m.Render == nil {
		return
	}
	actionIDs := make(map[string]bool, len(m.Actions))
	for _, a := range m.Actions {
		actionIDs[a.ID] = true
	}
	if len(m.Render.Pages) > maxRenderPages {
		add("render.pages", fmt.Sprintf("最多 %d 个页面", maxRenderPages))
	}
	seen := map[string]bool{}
	for i, page := range m.Render.Pages {
		field := fmt.Sprintf("render.pages[%d]", i)
		if !idPattern.MatchString(page.ID) {
			add(field+".id", "id 非法")
		}
		if seen[page.ID] {
			add(field+".id", "重复页面 id "+page.ID)
		}
		seen[page.ID] = true
		if strings.TrimSpace(page.Title) == "" {
			add(field+".title", "不能为空")
		} else if len(page.Title) > maxNameLen {
			add(field+".title", fmt.Sprintf("不得超过 %d 字节", maxNameLen))
		}
		if len(page.Subtitle) > maxDescLen {
			add(field+".subtitle", "不能超过 1000 字节")
		}
		if n := countRenderImages(page.Root); n > maxRenderImages {
			add(field+".root", fmt.Sprintf("图片节点最多 %d 个", maxRenderImages))
		}
		count := 0
		validateRenderNode(page.Root, field+".root", 1, &count, actionIDs, add)
	}
}

// countRenderImages 统计一棵渲染树里的图片节点数（图片解码有内存成本）。
// 用显式栈而不是递归：恶意清单可以嵌套很深，计数不应先于深度校验把调用栈打爆。
func countRenderImages(root RenderNode) int {
	count := 0
	stack := []RenderNode{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n.Type == RenderImage {
			count++
		}
		stack = append(stack, n.Children...)
	}
	return count
}

func validateRenderNode(n RenderNode, field string, depth int, count *int, actionIDs map[string]bool, add func(string, string)) {
	*count++
	if *count > maxRenderNodes {
		add(field, fmt.Sprintf("页面节点总数不得超过 %d", maxRenderNodes))
		return
	}
	if depth > maxRenderDepth {
		add(field, fmt.Sprintf("嵌套深度不得超过 %d 层", maxRenderDepth))
		return
	}
	switch n.Type {
	case RenderStack, RenderRow, RenderScroll:
		if len(n.Children) > maxRenderChildren {
			add(field+".children", fmt.Sprintf("最多 %d 个子节点", maxRenderChildren))
		}
		for i, child := range n.Children {
			validateRenderNode(child, fmt.Sprintf("%s.children[%d]", field, i), depth+1, count, actionIDs, add)
		}
		if n.Type == RenderScroll && n.Direction != "" && n.Direction != "vertical" && n.Direction != "horizontal" {
			add(field+".direction", "只能是 vertical 或 horizontal")
		}
	case RenderText:
		if strings.TrimSpace(n.Text) == "" {
			add(field+".text", "不能为空")
		} else if len([]rune(n.Text)) > maxRenderTextLen {
			add(field+".text", fmt.Sprintf("不得超过 %d 个字符", maxRenderTextLen))
		}
		if n.FontSize != 0 && (n.FontSize < 8 || n.FontSize > maxRenderFontSize) {
			add(field+".fontSize", fmt.Sprintf("须在 8–%d 之间", maxRenderFontSize))
		}
		if n.FontWeight != "" && !validFontWeight(n.FontWeight) {
			add(field+".fontWeight", "只能是 regular / medium / semibold / bold")
		}
		if n.Align != "" && n.Align != "left" && n.Align != "center" && n.Align != "right" {
			add(field+".align", "只能是 left / center / right")
		}
	case RenderImage:
		if msg := validateRenderAssetPath(n.Src); msg != "" {
			add(field+".src", msg)
		}
		if n.Width <= 0 || n.Width > maxRenderDimension {
			add(field+".width", fmt.Sprintf("图片宽必须在 1–%d 之间", maxRenderDimension))
		}
		if n.Height <= 0 || n.Height > maxRenderDimension {
			add(field+".height", fmt.Sprintf("图片高必须在 1–%d 之间", maxRenderDimension))
		}
		if n.Fit != "" && n.Fit != "cover" && n.Fit != "contain" && n.Fit != "fill" {
			add(field+".fit", "只能是 cover / contain / fill")
		}
	case RenderRect:
		if n.Width <= 0 || n.Width > maxRenderDimension {
			add(field+".width", fmt.Sprintf("矩形宽必须在 1–%d 之间", maxRenderDimension))
		}
		if n.Height <= 0 || n.Height > maxRenderDimension {
			add(field+".height", fmt.Sprintf("矩形高必须在 1–%d 之间", maxRenderDimension))
		}
		if strings.TrimSpace(n.Color) == "" {
			add(field+".color", "矩形必须给出颜色")
		} else if !validRenderColor(n.Color) {
			add(field+".color", "颜色必须是主题 token 或 #RGB/#RRGGBB/#RRGGBBAA")
		}
	case RenderButton:
		if strings.TrimSpace(n.Label) == "" {
			add(field+".label", "不能为空")
		} else if len([]rune(n.Label)) > maxRenderLabelLen {
			add(field+".label", fmt.Sprintf("不得超过 %d 个字符", maxRenderLabelLen))
		}
		if strings.TrimSpace(n.Action) == "" {
			add(field+".action", "按钮必须给出 action")
		} else if !actionIDs[n.Action] && !KnownBuiltinAction(n.Action) {
			add(field+".action", "引用了不存在的动作或内置动作 "+n.Action)
		}
		if n.Variant != "" && n.Variant != "primary" && n.Variant != "secondary" && n.Variant != "danger" {
			add(field+".variant", "只能是 primary / secondary / danger")
		}
		if n.Width < 0 || n.Width > maxRenderButtonWidth {
			add(field+".width", fmt.Sprintf("按钮宽必须在 0–%d 之间", maxRenderButtonWidth))
		}
	default:
		add(field+".type", "未知渲染组件 "+n.Type)
		return
	}
	// 所有组件共享的尺寸/间距边界。字段只在该组件的白名单里出现，这里统一
	// 兜住数值范围，避免程序里手工构造的 RenderNode 绕过解码期检查。
	if n.Width < 0 || n.Width > maxRenderDimension {
		add(field+".width", fmt.Sprintf("宽度须在 0–%d 之间", maxRenderDimension))
	}
	if n.Height < 0 || n.Height > maxRenderDimension {
		add(field+".height", fmt.Sprintf("高度须在 0–%d 之间", maxRenderDimension))
	}
	if n.Gap < 0 || n.Gap > maxRenderSpace {
		add(field+".gap", fmt.Sprintf("间距须在 0–%d 之间", maxRenderSpace))
	}
	if n.Padding < 0 || n.Padding > maxRenderSpace {
		add(field+".padding", fmt.Sprintf("内边距须在 0–%d 之间", maxRenderSpace))
	}
	if n.Radius < 0 || n.Radius > maxRenderRadius {
		add(field+".radius", fmt.Sprintf("圆角须在 0–%d 之间", maxRenderRadius))
	}
	if n.BorderWidth < 0 || n.BorderWidth > maxRenderBorderWidth {
		add(field+".borderWidth", fmt.Sprintf("边框宽须在 0–%d 之间", maxRenderBorderWidth))
	}
	if n.Background != "" && !validRenderColor(n.Background) {
		add(field+".background", "颜色必须是主题 token 或 #RGB/#RRGGBB/#RRGGBBAA")
	}
	if n.BorderColor != "" && !validRenderColor(n.BorderColor) {
		add(field+".borderColor", "颜色必须是主题 token 或 #RGB/#RRGGBB/#RRGGBBAA")
	}
	if n.Color != "" && !validRenderColor(n.Color) {
		add(field+".color", "颜色必须是主题 token 或 #RGB/#RRGGBB/#RRGGBBAA")
	}
}

func validFontWeight(w string) bool {
	switch w {
	case "regular", "medium", "semibold", "bold":
		return true
	}
	return false
}

// validRenderColor 接受主题 token 或十六进制颜色。
func validRenderColor(s string) bool {
	s = strings.TrimSpace(s)
	return renderColorTokens[s] || renderColorHex.MatchString(s)
}

// validateRenderAssetPath 校验图片路径：只能是插件目录内的相对图片文件。
// 与 command 路径同一套边界（不许绝对路径、盘符、反斜杠、.. 穿越），另外
// 只接受常见位图扩展名，避免让宿主去解析任意文件。
func validateRenderAssetPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "不能为空"
	}
	if strings.ContainsAny(p, "\\:") {
		return "必须是相对路径（不含反斜杠或盘符）"
	}
	if path.IsAbs(p) {
		return "不能是绝对路径"
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "不能跳出插件目录"
	}
	if strings.HasPrefix(clean, "/") {
		return "不能是绝对路径"
	}
	ext := strings.ToLower(path.Ext(clean))
	if !renderImageExts[ext] {
		return "只支持 png/jpg/jpeg/gif/webp/bmp 图片"
	}
	return ""
}

// RenderPages 汇总全部活动插件的声明式渲染页面（按启用拓扑序）。
func (m *Manager) RenderPages() []RenderPageContribution {
	var out []RenderPageContribution
	for _, e := range m.ActiveEntries() {
		if e.Manifest.Render == nil {
			continue
		}
		for _, p := range e.Manifest.Render.Pages {
			out = append(out, RenderPageContribution{
				PluginID:   e.Manifest.ID,
				PluginName: e.Manifest.Name,
				Page:       p,
				Actions:    append([]Action(nil), e.Manifest.Actions...),
			})
		}
	}
	return out
}

// ResolveAsset 把插件清单里的相对图片路径解析成插件目录内的真实文件路径。
// 要求插件处于活动态；拒绝越界路径、非普通文件与超大文件（符号链接经
// EvalSymlinks 后仍须落在插件目录内）。
func (m *Manager) ResolveAsset(pluginID, rel string) (string, error) {
	e, ok := m.Get(pluginID)
	if !ok {
		return "", ErrNotFound
	}
	if !e.Active() {
		return "", fmt.Errorf("plugin: 插件未启用或权限未授权")
	}
	if msg := validateRenderAssetPath(rel); msg != "" {
		return "", fmt.Errorf("plugin: 图片路径无效：%s", msg)
	}
	full := filepath.Join(e.Dir, filepath.FromSlash(rel))
	rootReal, err := filepath.EvalSymlinks(e.Dir)
	if err != nil {
		return "", fmt.Errorf("plugin: 插件目录不可用: %w", err)
	}
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", fmt.Errorf("plugin: 图片文件不可用: %w", err)
	}
	if !isSubdir(rootReal, real) {
		return "", errors.New("plugin: 图片路径越界")
	}
	fi, err := os.Lstat(real)
	if err != nil {
		return "", fmt.Errorf("plugin: 图片文件不可用: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return "", errors.New("plugin: 图片必须是普通文件")
	}
	if fi.Size() > maxPluginFileBytes {
		return "", errors.New("plugin: 图片文件过大")
	}
	return real, nil
}
