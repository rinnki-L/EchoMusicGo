package plugin

import (
	"fmt"
	"path"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// SchemaVersion 是当前清单格式版本。manifest.schema 必须等于它。
const SchemaVersion = 1

// 清单字段的长度与数量上限：防止超大/恶意清单撑爆内存或界面。
const (
	maxIDLen          = 64
	maxNameLen        = 100
	maxDescLen        = 1000
	maxBodyLen        = 4000
	maxListItem       = 64
	maxArgs           = 32
	maxArgLen         = 1024
	minTimeoutMS      = 100
	maxTimeoutMS      = 60000
	defaultTimeMS     = 5000
	maxDependencyItem = 128
	maxCapabilities   = 32
	maxCapabilityLen  = 64
	maxPlatforms      = 3
)

var (
	idPattern         = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	versionPattern    = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-.+][0-9A-Za-z.]+)?$`)
	capabilityPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{0,63}$`)
)

// 宿主实际实现的插件能力。清单里声明未知能力会直接拒绝，避免作者误以为
// 某个上游 QML SDK 能力在本仓库可用。
const (
	capSettings = "settings" // 声明式设置项
	capPlaybar  = "playbar"  // 播放栏小组件
	capPages    = "pages"    // 帮助页
	capRender   = "render"   // 声明式渲染页面（Phase 1，非 QML/JS）
	capActions  = "actions"  // 动作（builtin / command）
	capProcess  = "process"  // 受控子进程
	capStorage  = "storage"  // 插件私有数据存储
)

var supportedCapabilities = map[string]bool{
	capSettings: true,
	capPlaybar:  true,
	capPages:    true,
	capRender:   true,
	capActions:  true,
	capProcess:  true,
	capStorage:  true,
}

var supportedPlatforms = map[string]bool{
	"windows": true,
	"macos":   true,
	"linux":   true,
}

// SupportedCapabilities 返回宿主支持的插件能力（副本），用于文档与校验提示。
func SupportedCapabilities() []string {
	out := make([]string, 0, len(supportedCapabilities))
	for cap := range supportedCapabilities {
		out = append(out, cap)
	}
	sort.Strings(out)
	return out
}

// Manifest 是插件清单（plugin.json）。它是声明式数据，不含可执行代码；
// 宿主据此渲染设置项、播放栏小组件、帮助页与声明式渲染页，并按 Permissions
// 约束动作。
type Manifest struct {
	Schema      int             `json:"schema"`
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Author      string          `json:"author,omitempty"`
	Description string          `json:"description,omitempty"`
	Homepage    string          `json:"homepage,omitempty"`
	Permissions []string        `json:"permissions,omitempty"`
	Settings    []Setting       `json:"settings,omitempty"`
	Playbar     []PlaybarWidget `json:"playbar,omitempty"`
	Pages       []DeclaredPage  `json:"pages,omitempty"`
	Render      *RenderSpec     `json:"render,omitempty"`
	Actions     []Action        `json:"actions,omitempty"`

	// 依赖关系。键是插件 id，值是版本约束（如 ">=1.0.0 <2.0.0"）。
	// optionalDependencies 只在对应插件已启用时才约束版本；缺失不阻断。
	Dependencies         map[string]string `json:"dependencies,omitempty"`
	OptionalDependencies map[string]string `json:"optionalDependencies,omitempty"`
	Conflicts            map[string]string `json:"conflicts,omitempty"`
	// 加载顺序提示：只影响已安装/已启用插件之间的排序，不授予任何能力。
	LoadAfter  []string `json:"loadAfter,omitempty"`
	LoadBefore []string `json:"loadBefore,omitempty"`
	// Capabilities 是插件使用到的宿主能力；未知能力直接拒绝。
	Capabilities []string `json:"capabilities,omitempty"`
	// Platforms 声明支持的平台（windows/macos/linux）；空表示全平台。
	Platforms []string `json:"platforms,omitempty"`
}

// Setting 是一个声明式布尔设置项，渲染到「设置 → 插件」分组里。
type Setting struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Default     bool   `json:"default,omitempty"`
}

// PlaybarWidget 是播放栏上的一个小组件：一个按钮，点击执行 Action。
type PlaybarWidget struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Icon   string `json:"icon,omitempty"`
	Action string `json:"action,omitempty"`
}

// DeclaredPage 是插件声明的一个帮助/说明页（纯文本区块，不含 HTML/脚本）。
type DeclaredPage struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Subtitle string        `json:"subtitle,omitempty"`
	Sections []PageSection `json:"sections,omitempty"`
}

// PageSection 是帮助页里的一节：标题 + 正文。
type PageSection struct {
	Heading string `json:"heading,omitempty"`
	Body    string `json:"body"`
}

// 动作类型。
const (
	ActionBuiltin = "builtin" // 由宿主内置实现（如打开插件页）；不携代码
	ActionCommand = "command" // 运行插件自带可执行文件（受 process.execute 约束）
)

// Action 是插件可被触发的动作。builtin 动作由宿主白名单解释；command 动作走
// 子进程隔离运行（见 runtime.go）。
type Action struct {
	ID      string       `json:"id"`
	Label   string       `json:"label"`
	Kind    string       `json:"kind"`
	Builtin string       `json:"builtin,omitempty"`
	Command *CommandSpec `json:"command,omitempty"`
}

// CommandSpec 描述一个可执行子进程。Path 必须是插件目录内的相对路径（不许
// 绝对路径、不许 .. 穿越），Args 原样传给 exec（不经 shell）。
type CommandSpec struct {
	Path      string   `json:"path"`
	Args      []string `json:"args,omitempty"`
	TimeoutMS int      `json:"timeout_ms,omitempty"`
}

// Timeout 返回命令超时（未设置时给默认值）。
func (c CommandSpec) TimeoutMSOrDefault() int {
	if c.TimeoutMS <= 0 {
		return defaultTimeMS
	}
	return c.TimeoutMS
}

// ValidationError 是清单的一项校验失败。
type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	if e.Field == "" {
		return "plugin 清单无效: " + e.Message
	}
	return "plugin 清单无效（" + e.Field + "): " + e.Message
}

// ValidationErrors 聚合多项校验失败，按字段名稳定排序。
type ValidationErrors []ValidationError

func (es ValidationErrors) Error() string {
	if len(es) == 0 {
		return "plugin 清单无效"
	}
	parts := make([]string, 0, len(es))
	for _, e := range es {
		parts = append(parts, e.Error())
	}
	return strings.Join(parts, "；")
}

// Validate 校验清单，返回 nil 或 *ValidationErrors。纯函数，方便测试与安装前把关。
func (m Manifest) Validate() error {
	var errs ValidationErrors
	add := func(field, msg string) { errs = append(errs, ValidationError{Field: field, Message: msg}) }

	if m.Schema != SchemaVersion {
		add("schema", fmt.Sprintf("必须为 %d（当前 %d）", SchemaVersion, m.Schema))
	}
	if !idPattern.MatchString(m.ID) {
		add("id", "必须是 1–64 位小写字母/数字/点/下划线/连字符，且以字母或数字开头")
	}
	if s := strings.TrimSpace(m.Name); s == "" {
		add("name", "不能为空")
	} else if len(s) > maxNameLen {
		add("name", fmt.Sprintf("不得超过 %d 字节", maxNameLen))
	}
	if !versionPattern.MatchString(strings.TrimSpace(m.Version)) {
		add("version", "必须是形如 1.2.3 的版本号")
	}
	if len(m.Author) > maxNameLen {
		add("author", fmt.Sprintf("不得超过 %d 字节", maxNameLen))
	}
	if len(m.Description) > maxDescLen {
		add("description", fmt.Sprintf("不得超过 %d 字节", maxDescLen))
	}
	if m.Homepage != "" && !strings.HasPrefix(m.Homepage, "https://") && !strings.HasPrefix(m.Homepage, "http://") {
		add("homepage", "必须以 http:// 或 https:// 开头")
	}

	// 权限：未知权限直接拒；重复只报一次。
	if len(m.Permissions) > maxListItem {
		add("permissions", fmt.Sprintf("最多 %d 项", maxListItem))
	}
	seenPerm := map[string]bool{}
	for i, p := range m.Permissions {
		if _, ok := LookupPermission(p); !ok {
			add(fmt.Sprintf("permissions[%d]", i), "未知权限 "+p)
		}
		if seenPerm[p] {
			add(fmt.Sprintf("permissions[%d]", i), "重复权限 "+p)
		}
		seenPerm[p] = true
	}

	// 依赖 / 可选依赖 / 冲突：键必须是合法插件 id，值必须是版本约束。
	validateDependencyMap := func(field string, deps map[string]string) {
		if len(deps) > maxDependencyItem {
			add(field, fmt.Sprintf("最多 %d 项", maxDependencyItem))
		}
		keys := make([]string, 0, len(deps))
		for id := range deps {
			keys = append(keys, id)
		}
		sort.Strings(keys)
		for _, id := range keys {
			if !idPattern.MatchString(id) {
				add(field+"."+id, "依赖目标 id 非法")
			}
			if id == m.ID {
				add(field+"."+id, "不能依赖或冲突自身")
			}
			if !ValidVersionRange(deps[id]) {
				add(field+"."+id, "版本约束非法："+strings.TrimSpace(deps[id]))
			}
		}
	}
	validateDependencyMap("dependencies", m.Dependencies)
	validateDependencyMap("optionalDependencies", m.OptionalDependencies)
	validateDependencyMap("conflicts", m.Conflicts)

	// 同一个 id 不能同时出现在互斥的依赖声明里。
	for id := range m.Dependencies {
		if _, ok := m.OptionalDependencies[id]; ok {
			add("dependencies."+id, "不能同时声明为必需与可选依赖")
		}
		if _, ok := m.Conflicts[id]; ok {
			add("dependencies."+id, "不能同时声明为依赖与冲突")
		}
	}
	for id := range m.OptionalDependencies {
		if _, ok := m.Conflicts[id]; ok {
			add("optionalDependencies."+id, "不能同时声明为可选依赖与冲突")
		}
	}

	// 加载顺序：目标 id 合法、不指向自身、不重复，也不能同时要求前/后。
	validateLoadOrder := func(field string, ids []string) map[string]bool {
		if len(ids) > maxDependencyItem {
			add(field, fmt.Sprintf("最多 %d 项", maxDependencyItem))
		}
		seen := map[string]bool{}
		for i, id := range ids {
			key := fmt.Sprintf("%s[%d]", field, i)
			if !idPattern.MatchString(id) {
				add(key, "目标 id 非法")
			}
			if id == m.ID {
				add(key, "不能指向插件自身")
			}
			if seen[id] {
				add(key, "重复目标 "+id)
			}
			seen[id] = true
		}
		return seen
	}
	afterSet := validateLoadOrder("loadAfter", m.LoadAfter)
	beforeSet := validateLoadOrder("loadBefore", m.LoadBefore)
	for id := range afterSet {
		if beforeSet[id] {
			add("loadAfter."+id, "不能同时声明 loadAfter 与 loadBefore")
		}
	}

	// 能力：必须是宿主已知能力；声明即校验，未知能力拒绝而不是静默忽略。
	if len(m.Capabilities) > maxCapabilities {
		add("capabilities", fmt.Sprintf("最多 %d 项", maxCapabilities))
	}
	seenCap := map[string]bool{}
	for i, cap := range m.Capabilities {
		key := fmt.Sprintf("capabilities[%d]", i)
		if strings.TrimSpace(cap) == "" || len(cap) > maxCapabilityLen || !capabilityPattern.MatchString(cap) {
			add(key, "能力名非法")
		}
		if seenCap[cap] {
			add(key, "重复能力 "+cap)
		}
		seenCap[cap] = true
		if _, ok := supportedCapabilities[cap]; !ok && capabilityPattern.MatchString(cap) {
			add(key, "未知能力 "+cap)
		}
	}
	if seenCap[capProcess] && !seenPerm[string(PermProcess)] {
		add("capabilities", "process 能力必须同时声明 process.execute 权限")
	}
	if seenCap[capStorage] && !seenPerm[string(PermStorage)] {
		add("capabilities", "storage 能力必须同时声明 storage 权限")
	}

	// 平台：仅允许三大桌面平台，空列表表示不限制。
	if len(m.Platforms) > maxPlatforms {
		add("platforms", fmt.Sprintf("最多 %d 项", maxPlatforms))
	}
	seenPlatform := map[string]bool{}
	for i, p := range m.Platforms {
		key := fmt.Sprintf("platforms[%d]", i)
		if _, ok := supportedPlatforms[p]; !ok {
			add(key, "未知平台 "+p)
		}
		if seenPlatform[p] {
			add(key, "重复平台 "+p)
		}
		seenPlatform[p] = true
	}

	actionIDs := map[string]bool{}
	// 动作。
	if len(m.Actions) > maxListItem {
		add("actions", fmt.Sprintf("最多 %d 项", maxListItem))
	}
	for i, a := range m.Actions {
		field := fmt.Sprintf("actions[%d]", i)
		if !idPattern.MatchString(a.ID) {
			add(field+".id", "id 非法")
		}
		if actionIDs[a.ID] {
			add(field+".id", "重复动作 id "+a.ID)
		}
		actionIDs[a.ID] = true
		if strings.TrimSpace(a.Label) == "" {
			add(field+".label", "不能为空")
		}
		switch a.Kind {
		case ActionBuiltin:
			if strings.TrimSpace(a.Builtin) == "" {
				add(field+".builtin", "builtin 动作必须给出 builtin 名字")
			} else if !KnownBuiltinAction(a.Builtin) {
				add(field+".builtin", "未知内置动作 "+a.Builtin)
			}
		case ActionCommand:
			if a.Command == nil {
				add(field+".command", "command 动作必须给出 command 定义")
				break
			}
			if err := validateCommandPath(a.Command.Path); err != "" {
				add(field+".command.path", err)
			}
			if len(a.Command.Args) > maxArgs {
				add(field+".command.args", fmt.Sprintf("最多 %d 个参数", maxArgs))
			}
			for j, arg := range a.Command.Args {
				if len(arg) > maxArgLen {
					add(fmt.Sprintf("%s.command.args[%d]", field, j), "参数过长")
				}
			}
			if a.Command.TimeoutMS != 0 && (a.Command.TimeoutMS < minTimeoutMS || a.Command.TimeoutMS > maxTimeoutMS) {
				add(field+".command.timeout_ms", fmt.Sprintf("须在 %d–%d 毫秒之间", minTimeoutMS, maxTimeoutMS))
			}
		default:
			add(field+".kind", "只能是 builtin 或 command")
		}
	}

	// 设置项。
	settingIDs := map[string]bool{}
	if len(m.Settings) > maxListItem {
		add("settings", fmt.Sprintf("最多 %d 项", maxListItem))
	}
	for i, s := range m.Settings {
		field := fmt.Sprintf("settings[%d]", i)
		if !idPattern.MatchString(s.ID) {
			add(field+".id", "id 非法")
		}
		if settingIDs[s.ID] {
			add(field+".id", "重复设置 id "+s.ID)
		}
		settingIDs[s.ID] = true
		if strings.TrimSpace(s.Label) == "" {
			add(field+".label", "不能为空")
		}
		if len(s.Description) > maxDescLen {
			add(field+".description", "说明过长")
		}
	}

	// 播放栏小组件。
	widgetIDs := map[string]bool{}
	if len(m.Playbar) > maxListItem {
		add("playbar", fmt.Sprintf("最多 %d 项", maxListItem))
	}
	for i, w := range m.Playbar {
		field := fmt.Sprintf("playbar[%d]", i)
		if !idPattern.MatchString(w.ID) {
			add(field+".id", "id 非法")
		}
		if widgetIDs[w.ID] {
			add(field+".id", "重复小组件 id "+w.ID)
		}
		widgetIDs[w.ID] = true
		if strings.TrimSpace(w.Label) == "" {
			add(field+".label", "不能为空")
		}
		if w.Action != "" && !actionIDs[w.Action] && !knownBuiltins[w.Action] {
			add(field+".action", "引用了不存在的动作或内置动作 "+w.Action)
		}
	}

	// 帮助页。
	pageIDs := map[string]bool{}
	if len(m.Pages) > maxListItem {
		add("pages", fmt.Sprintf("最多 %d 项", maxListItem))
	}
	for i, p := range m.Pages {
		field := fmt.Sprintf("pages[%d]", i)
		if !idPattern.MatchString(p.ID) {
			add(field+".id", "id 非法")
		}
		if pageIDs[p.ID] {
			add(field+".id", "重复页面 id "+p.ID)
		}
		pageIDs[p.ID] = true
		if strings.TrimSpace(p.Title) == "" {
			add(field+".title", "不能为空")
		}
		if len(p.Sections) > maxListItem {
			add(field+".sections", fmt.Sprintf("最多 %d 节", maxListItem))
		}
		for j, sec := range p.Sections {
			if len(sec.Heading) > maxNameLen {
				add(fmt.Sprintf("%s.sections[%d].heading", field, j), "标题过长")
			}
			if len(sec.Body) > maxBodyLen {
				add(fmt.Sprintf("%s.sections[%d].body", field, j), "正文过长")
			}
		}
	}

	// 声明式渲染页面（Phase 1）。动作已解析完，按钮可以引用它们。
	m.validateRenderBlock(add)

	if len(errs) == 0 {
		return nil
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Field < errs[j].Field })
	return errs
}

// validateCommandPath 校验命令路径：只允许插件目录内的相对可执行文件路径。
func validateCommandPath(p string) string {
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
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "不能跳出插件目录"
	}
	return ""
}

// CurrentPlatform 返回清单平台标识对应的当前系统（windows/macos/linux）。
func CurrentPlatform() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "macos"
	case "linux":
		return "linux"
	default:
		return runtime.GOOS
	}
}

// SupportsPlatform 报告清单是否声明支持 platform；空 platforms 表示全平台。
func (m Manifest) SupportsPlatform(platform string) bool {
	if len(m.Platforms) == 0 {
		return true
	}
	for _, p := range m.Platforms {
		if p == platform {
			return true
		}
	}
	return false
}

// SupportsCurrentPlatform 报告插件是否支持当前系统。
func (m Manifest) SupportsCurrentPlatform() bool {
	return m.SupportsPlatform(CurrentPlatform())
}

// PlatformLabel 返回平台列表的中文展示文案。
func (m Manifest) PlatformLabel() string {
	names := make([]string, 0, len(m.Platforms))
	for _, p := range m.Platforms {
		switch p {
		case "windows":
			names = append(names, "Windows")
		case "macos":
			names = append(names, "macOS")
		case "linux":
			names = append(names, "Linux")
		default:
			names = append(names, p)
		}
	}
	return strings.Join(names, "、")
}

// knownBuiltins 是宿主支持的 builtin 动作名（白名单）。它们不携代码。
var knownBuiltins = map[string]bool{
	"open_plugins":  true, // 打开插件管理页
	"open_settings": true, // 打开设置页
	"none":          true, // 无操作（占位）
}

// KnownBuiltinAction 报告 builtin 名字是否在宿主白名单内。
func KnownBuiltinAction(name string) bool { return knownBuiltins[name] }
