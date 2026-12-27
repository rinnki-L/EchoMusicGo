package plugin

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// SchemaVersion 是当前清单格式版本。manifest.schema 必须等于它。
const SchemaVersion = 1

// 清单字段的长度与数量上限：防止超大/恶意清单撑爆内存或界面。
const (
	maxIDLen      = 64
	maxNameLen    = 100
	maxDescLen    = 1000
	maxBodyLen    = 4000
	maxListItem   = 64
	maxArgs       = 32
	maxArgLen     = 1024
	minTimeoutMS  = 100
	maxTimeoutMS  = 60000
	defaultTimeMS = 5000
)

var (
	idPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-.+][0-9A-Za-z.]+)?$`)
)

// Manifest 是插件清单（plugin.json）。它是声明式数据，不含可执行代码；
// 宿主据此渲染设置项、播放栏小组件与帮助页，并按 Permissions 约束动作。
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
	Actions     []Action        `json:"actions,omitempty"`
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

// knownBuiltins 是宿主支持的 builtin 动作名（白名单）。它们不携代码。
var knownBuiltins = map[string]bool{
	"open_plugins": true, // 打开插件管理页
	"none":         true, // 无操作（占位）
}

// KnownBuiltinAction 报告 builtin 名字是否在宿主白名单内。
func KnownBuiltinAction(name string) bool { return knownBuiltins[name] }
