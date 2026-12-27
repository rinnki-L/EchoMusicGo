package ui

// 插件管理页 + 插件扩展点的界面渲染。纯声明式：页面只展示插件清单里的数据，
// 不加载任何插件代码（见 plugin 包与 docs/architecture/15-plugins.md）。

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// PluginDeps 汇总插件系统的外部能力，作为一个整体字段挂在 ShellDeps 上，
// 避免把十几个函数平铺进 ShellDeps。字段为 nil 时对应功能显示「未接入」。
type PluginDeps struct {
	List             func() ([]PluginRow, error)
	Install          func(srcDir string) (*PluginRow, error)
	Uninstall        func(id string) error
	SetEnabled       func(id string, enabled bool) error
	SetPermissions   func(id string, granted []string) error
	SetSetting       func(id, key string, value bool) error
	RunAction        func(ctx context.Context, id, actionID string) (string, error)
	PickDir          func() (string, error)
	SettingsSections func() []PluginSettingsSection
	PlaybarWidgets   func() []PluginPlaybarWidget
	// RenderPages 汇总活动插件的声明式渲染页面（侧栏导航 + 页面渲染）。
	// ResolveAsset 把清单里的相对图片路径解析为插件目录内受控的绝对路径。
	RenderPages  func() []PluginRenderPage
	ResolveAsset func(pluginID, src string) (string, error)
	DevDir       func() string
	// MarketList 拉取官方插件市场（EchoMusicNextPlugins 索引 + 热度统计）。
	// MarketInstall 下载并安装/更新一个市场插件；两者为 nil 时「市场」页签
	// 显示未接入。
	MarketList    func(ctx context.Context) ([]PluginMarketRow, error)
	MarketInstall func(ctx context.Context, id string) error
}

// PluginMarketRow 是插件市场的一条界面视图。Installable=false 时 Reason
// 说明为何不能在本应用安装（例如 EchoMusicNext QML 插件格式不兼容）。
type PluginMarketRow struct {
	ID               string
	Name             string
	Version          string
	Author           string
	Description      string
	Homepage         string
	Tags             []string
	Score            int64
	Installed        bool
	InstalledVersion string
	UpdateAvailable  bool
	Installable      bool
	Reason           string
}

// PluginPermission 是权限的界面副本。
type PluginPermission struct {
	ID          string
	Label       string
	Description string
	Risk        string
	Granted     bool
}

// PluginSetting 是声明式设置项的界面副本。
type PluginSetting struct {
	ID          string
	Label       string
	Description string
	Value       bool
}

// PluginPlaybarWidget 是播放栏小组件的界面副本。
type PluginPlaybarWidget struct {
	PluginID   string
	PluginName string
	ID         string
	Label      string
	Icon       string
	Action     string
}

// PluginPageSection / PluginPage 是帮助页的界面副本。
type PluginPageSection struct {
	Heading string
	Body    string
}

type PluginPage struct {
	ID       string
	Title    string
	Subtitle string
	Sections []PluginPageSection
}

// PluginAction 是动作的界面副本。Builtin 只对 kind=builtin 有意义。
type PluginAction struct {
	ID      string
	Label   string
	Kind    string
	Builtin string
}

// PluginRenderNode 是声明式渲染树节点的界面副本。
type PluginRenderNode struct {
	Type string

	Children []PluginRenderNode
	Gap      float64
	Padding  float64
	Width    float64
	Height   float64
	Radius   float64

	Background  string
	BorderColor string
	BorderWidth float64

	Text       string
	FontSize   float64
	FontWeight string
	Color      string
	Wrap       bool
	Align      string

	Src string
	Fit string

	Label   string
	Action  string
	Variant string

	Direction string
}

// PluginRenderPage 是插件贡献的一个可导航声明式页面。Actions 随页面带给
// 界面，用于把按钮的 action id 解析成 command / builtin。
type PluginRenderPage struct {
	PluginID   string
	PluginName string
	ID         string
	Title      string
	Subtitle   string
	Root       PluginRenderNode
	Actions    []PluginAction
}

// PluginRow 是一个插件的界面视图（services 层的 plugin.Entry 由接线层映射而来，
// 界面不直接依赖 plugin 包）。
type PluginRow struct {
	ID          string
	Name        string
	Version     string
	Author      string
	Description string
	Homepage    string
	Enabled     bool
	Active      bool
	Permissions []PluginPermission
	Settings    []PluginSetting
	Playbar     []PluginPlaybarWidget
	Pages       []PluginPage
	RenderPages []PluginRenderPage
	Actions     []PluginAction
}

// NeedsAuth 报告插件是否已启用但仍有未授权权限（此时不会真正生效）。
func (r PluginRow) NeedsAuth() bool {
	if !r.Enabled {
		return false
	}
	for _, p := range r.Permissions {
		if !p.Granted {
			return true
		}
	}
	return false
}

// PluginSettingsSection 是设置页里一个插件贡献的设置分组。
type PluginSettingsSection struct {
	PluginID   string
	PluginName string
	Title      string
	Items      []PluginSetting
}

// shellPlugins 收纳 Shell 中插件领域的字段（匿名嵌入，s.field 访问不变）。
type shellPlugins struct {
	pluginState     searchState
	pluginErr       string
	pluginRows      []PluginRow
	pluginExpanded  string
	pluginConfirm   string // 待二次确认卸载的插件 id
	pluginBusy      bool
	pluginContribOK bool
	pluginSections  []PluginSettingsSection
	pluginWidgets   []PluginPlaybarWidget
	pluginPageView  *PluginPage
	pluginPageName  string

	// 声明式渲染页面（Phase 1）：导航条目、当前查看页与图片解码缓存。
	pluginRenderPages []PluginRenderPage
	pluginRenderView  *PluginRenderPage
	pluginImages      map[string]*ui.Bitmap
	pluginImageErrs   map[string]string

	// 插件市场页签：0=已安装 1=市场。网络拉取异步，状态与已安装列表分离。
	pluginTab          int
	pluginMarketState  searchState
	pluginMarketErr    string
	pluginMarketRows   []PluginMarketRow
	pluginMarketBusyID string
	pluginMarketLoaded bool
}

// ensurePluginContribs 只在首帧加载一次扩展点（本地内存读，快）。
func (s *Shell) ensurePluginContribs() {
	if s.pluginContribOK {
		return
	}
	s.pluginContribOK = true
	s.refreshPluginContribs()
}

func (s *Shell) refreshPluginContribs() {
	if s.deps.Plugin.SettingsSections != nil {
		s.pluginSections = s.deps.Plugin.SettingsSections()
	} else {
		s.pluginSections = nil
	}
	if s.deps.Plugin.PlaybarWidgets != nil {
		s.pluginWidgets = s.deps.Plugin.PlaybarWidgets()
	} else {
		s.pluginWidgets = nil
	}
	if s.deps.Plugin.RenderPages != nil {
		s.pluginRenderPages = s.deps.Plugin.RenderPages()
	} else {
		s.pluginRenderPages = nil
	}
	// 插件清单/启用状态变了，旧图片缓存可能对应已卸载的插件：整块丢弃。
	s.pluginImages = nil
	s.pluginImageErrs = nil
	// 当前查看的插件页：仍在则换成刷新后的副本（清单可能刚被手改），
	// 已停用/卸载则回到插件管理页。
	if s.pluginRenderView != nil {
		var current *PluginRenderPage
		for i := range s.pluginRenderPages {
			p := &s.pluginRenderPages[i]
			if p.PluginID == s.pluginRenderView.PluginID && p.ID == s.pluginRenderView.ID {
				copy := *p
				current = &copy
				break
			}
		}
		if current == nil {
			s.pluginRenderView = nil
			if s.page == pagePluginView {
				s.page = pagePlugins
			}
		} else {
			s.pluginRenderView = current
		}
	}
}

// openPluginRenderPage 打开插件的声明式渲染页。切页时丢掉上一页的图片缓存，
// 让解码内存只跟当前页面相关（单页图片节点数已由 schema 限制）。
func (s *Shell) openPluginRenderPage(p PluginRenderPage) {
	page := p
	s.pluginRenderView = &page
	s.pluginImages = nil
	s.pluginImageErrs = nil
	s.navigate(pagePluginView)
}

// ensurePlugins 进入插件页时按需加载（本地文件读取，同步完成）。
func (s *Shell) ensurePlugins() {
	if s.deps.Plugin.List == nil {
		s.pluginState = stateUnavailable
		s.pluginErr = "未接入插件服务"
		return
	}
	if s.pluginState != stateIdle {
		return
	}
	s.reloadPlugins()
}

// reloadPlugins 重新读取插件列表（本地操作，同步）。
func (s *Shell) reloadPlugins() {
	if s.deps.Plugin.List == nil {
		s.pluginState = stateUnavailable
		s.pluginErr = "未接入插件服务"
		return
	}
	rows, err := s.deps.Plugin.List()
	if err != nil {
		s.pluginState = stateError
		s.pluginErr = s.briefReason(err)
		return
	}
	s.pluginRows = rows
	if len(rows) == 0 {
		s.pluginState = stateEmpty
	} else {
		s.pluginState = stateLoaded
	}
	s.refreshPluginContribs()
}

// ---------------- 市场 ----------------

// ensurePluginMarket 首次切到市场页签时异步拉取官方索引与热度。
func (s *Shell) ensurePluginMarket() {
	if s.pluginMarketLoaded || s.pluginMarketState == stateLoading {
		return
	}
	if s.deps.Plugin.MarketList == nil {
		s.pluginMarketState = stateUnavailable
		s.pluginMarketErr = "未接入插件市场"
		return
	}
	s.pluginMarketState = stateLoading
	s.pluginMarketErr = ""
	s.refresh()
	load := s.deps.Plugin.MarketList
	go func() {
		rows, err := load(context.Background())
		s.update(func() {
			s.pluginMarketLoaded = true
			if err != nil {
				s.pluginMarketState = stateError
				s.pluginMarketErr = s.briefReason(err)
				s.refresh()
				return
			}
			s.pluginMarketRows = rows
			if len(rows) == 0 {
				s.pluginMarketState = stateEmpty
			} else {
				s.pluginMarketState = stateLoaded
			}
			s.refresh()
		})
	}()
}

// reloadPluginMarket 强制重新拉取（安装/更新后刷新已安装标记与版本）。
func (s *Shell) reloadPluginMarket() {
	s.pluginMarketLoaded = false
	s.pluginMarketState = stateIdle
	s.ensurePluginMarket()
}

// installPluginMarket 安装/更新市场插件；成功后刷新本地列表与市场状态。
func (s *Shell) installPluginMarket(row PluginMarketRow) {
	if s.pluginMarketBusyID != "" || !row.Installable || s.deps.Plugin.MarketInstall == nil {
		return
	}
	s.pluginMarketBusyID = row.ID
	install := s.deps.Plugin.MarketInstall
	go func() {
		err := install(context.Background(), row.ID)
		s.update(func() {
			s.pluginMarketBusyID = ""
			if err != nil {
				s.notice = "安装失败：" + pluginReason(err)
			} else if row.Installed {
				s.notice = "已更新插件 " + row.Name
			} else {
				s.notice = "已安装插件 " + row.Name + "，请授权后启用"
			}
			s.reloadPlugins()
			s.reloadPluginMarket()
			s.refresh()
		})
	}()
}

// ---------------- 生命周期动作 ----------------

// togglePluginEnabled 由开关驱动：启用前若权限未齐会失败并把该插件展开到授权区。
func (s *Shell) togglePluginEnabled(row *PluginRow, want bool) {
	if s.deps.Plugin.SetEnabled == nil {
		s.notice = "未接入插件服务：无法切换启停"
		return
	}
	if err := s.deps.Plugin.SetEnabled(row.ID, want); err != nil {
		s.notice = "启用插件失败：" + pluginReason(err)
		s.pluginExpanded = row.ID
		return
	}
	if want {
		s.notice = "已启用插件 " + row.Name
	} else {
		s.notice = "已停用插件 " + row.Name
	}
	s.reloadPlugins()
}

func (s *Shell) togglePluginPermission(row *PluginRow, idx int) {
	if s.deps.Plugin.SetPermissions == nil {
		s.notice = "未接入插件服务：无法修改授权"
		return
	}
	granted := make([]string, 0, len(row.Permissions))
	for i, p := range row.Permissions {
		if i == idx {
			// 开关已把该值翻转为新值。
			if p.Granted {
				granted = append(granted, p.ID)
			}
			continue
		}
		if p.Granted {
			granted = append(granted, p.ID)
		}
	}
	if err := s.deps.Plugin.SetPermissions(row.ID, granted); err != nil {
		s.notice = "修改授权失败：" + pluginReason(err)
	}
	s.reloadPlugins()
}

func (s *Shell) grantAllPluginPermissions(row *PluginRow) {
	if s.deps.Plugin.SetPermissions == nil {
		s.notice = "未接入插件服务：无法授权"
		return
	}
	granted := make([]string, 0, len(row.Permissions))
	for _, p := range row.Permissions {
		granted = append(granted, p.ID)
	}
	if err := s.deps.Plugin.SetPermissions(row.ID, granted); err != nil {
		s.notice = "授权失败：" + pluginReason(err)
	} else {
		s.notice = "已授权全部权限，可启用该插件"
	}
	s.reloadPlugins()
}

func (s *Shell) requestPluginUninstall(id string) {
	s.pluginConfirm = id
	s.refresh()
}

func (s *Shell) cancelPluginUninstall() {
	s.pluginConfirm = ""
	s.refresh()
}

func (s *Shell) confirmPluginUninstall(id string) {
	s.pluginConfirm = ""
	if s.deps.Plugin.Uninstall == nil {
		s.notice = "未接入插件服务：无法卸载"
		return
	}
	if err := s.deps.Plugin.Uninstall(id); err != nil {
		s.notice = "卸载失败：" + pluginReason(err)
	} else {
		s.notice = "已卸载插件"
	}
	s.reloadPlugins()
}

// startPluginInstall 打开系统目录选择框并安装所选插件（后台 goroutine，
// 因为原生对话框会 postMain）。
func (s *Shell) startPluginInstall() {
	if s.pluginBusy {
		return
	}
	if s.deps.Plugin.PickDir == nil || s.deps.Plugin.Install == nil {
		s.notice = "未接入插件服务：无法安装"
		return
	}
	s.pluginBusy = true
	pick := s.deps.Plugin.PickDir
	install := s.deps.Plugin.Install
	go func() {
		dir, err := pick()
		if err != nil {
			s.update(func() { s.pluginBusy = false; s.notice = "选择目录失败：" + pluginReason(err); s.refresh() })
			return
		}
		if strings.TrimSpace(dir) == "" {
			s.update(func() { s.pluginBusy = false; s.refresh() })
			return
		}
		row, err := install(dir)
		s.update(func() {
			s.pluginBusy = false
			if err != nil {
				s.notice = "安装失败：" + pluginReason(err)
			} else if row != nil {
				s.notice = "已安装插件 " + row.Name + "，请授权后启用"
				s.pluginExpanded = row.ID
			}
			s.reloadPlugins()
			s.refresh()
		})
	}()
}

// runPluginAction 运行一个 command 动作（受 process.execute 约束）。
func (s *Shell) runPluginAction(id, actionID string) {
	if s.deps.Plugin.RunAction == nil {
		s.notice = "未接入插件服务：无法运行动作"
		return
	}
	run := s.deps.Plugin.RunAction
	go func() {
		out, err := run(context.Background(), id, actionID)
		s.update(func() {
			if err != nil {
				s.notice = "运行动作失败：" + pluginReason(err)
			} else if strings.TrimSpace(out) == "" {
				s.notice = "动作已执行"
			} else {
				s.notice = "动作输出：" + s.briefReason(fmt.Errorf("%s", out))
			}
			s.refresh()
		})
	}()
}

// runPluginBuiltin 解释宿主内置动作，返回是否已处理。内置动作不携代码。
func (s *Shell) runPluginBuiltin(name string) bool {
	switch name {
	case "open_plugins":
		s.navigate(pagePlugins)
		return true
	case "open_settings":
		s.navigate(pageSettings)
		return true
	case "none":
		return true
	}
	return false
}

// clickPluginWidget 处理播放栏小组件点击：内置 navigate 或运行插件动作。
func (s *Shell) clickPluginWidget(w PluginPlaybarWidget) {
	switch w.Action {
	case "", "open_plugins", "none":
		// 空动作沿用旧行为：落到插件管理页（"none" 在小组件上也是入口）。
		s.navigate(pagePlugins)
	case "open_settings":
		s.navigate(pageSettings)
	default:
		if !s.runPluginBuiltin(w.Action) {
			s.runPluginAction(w.PluginID, w.Action)
		}
	}
}

// runPluginRenderAction 处理声明式页面按钮：action 可以是清单动作 id，
// 也可以直接写内置动作名。command 走受控子进程，builtin 由 UI 解释。
func (s *Shell) runPluginRenderAction(ctx pluginRenderContext, action string) {
	if a, ok := ctx.actions[action]; ok {
		if a.Kind == "builtin" {
			if !s.runPluginBuiltin(a.Builtin) {
				s.notice = "未知内置动作：" + a.Builtin
			}
			return
		}
		s.runPluginAction(ctx.pluginID, a.ID)
		return
	}
	if s.runPluginBuiltin(action) {
		return
	}
	s.notice = "该按钮引用了未知动作：" + action
}

// openPluginPage 打开插件的声明式帮助页。
func (s *Shell) openPluginPage(name string, page *PluginPage) {
	s.pluginPageView = page
	s.pluginPageName = name
	s.refresh()
}

// ---------------- 页面渲染 ----------------

func (s *Shell) pluginsPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		if s.pluginPageView != nil {
			s.pluginHelpPage(c, t)
			return
		}
		pageHeader(c, "插件", "声明式扩展：渲染页面、设置与播放栏", func() {
			if s.deps.Plugin.List != nil {
				if iconButton(c, iconRefresh, "刷新", "刷新插件列表").Clicked() {
					if s.pluginTab == 1 {
						s.reloadPluginMarket()
					} else {
						s.reloadPlugins()
					}
				}
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			for i, label := range []string{"已安装", "市场"} {
				i, label := i, label
				b := ui.ButtonBase(c).Height(32).PaddingX(14).Radius(16).Label(label)
				if i == s.pluginTab {
					b = b.Background(t.Accent)
				} else if b.Hovered() {
					b = b.Background(t.SurfaceHover)
				}
				b.Children(func() {
					col := t.TextMuted
					if i == s.pluginTab {
						col = ui.Hex("#ffffff")
					}
					ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(col)
				})
				if b.Clicked() {
					s.pluginTab = i
					if i == 1 {
						s.ensurePluginMarket()
					}
					s.refresh()
				}
			}
		})
		pageScroll(c, 12, func() {
			if s.pluginTab == 1 {
				s.pluginMarketBody(c, t)
				return
			}
			s.pluginInstallRow(c, t)
			s.pluginBody(c, t)
		})
	})
}

// pluginBody 按状态渲染主体。
func (s *Shell) pluginBody(c *ui.Context, t *ui.Theme) {
	if s.pluginState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 4, "插件加载中…")
		return
	}
	if stateView(c, s.pluginState, s.pluginErr, "还没有安装插件：点「从目录安装」选择含 plugin.json 的文件夹", stateViewText{
		loading:     "插件加载中…",
		errorMsg:    "插件列表加载失败：" + s.pluginErr + "。可点右上角刷新重试",
		unavailable: s.pluginErr,
		idle:        "尚未加载：点右上角刷新开始",
	}) {
		return
	}
	for i := range s.pluginRows {
		s.pluginCard(c, t, &s.pluginRows[i])
	}
}

// pluginMarketBody 渲染市场页签：加载/错误/空态与插件卡片。
func (s *Shell) pluginMarketBody(c *ui.Context, t *ui.Theme) {
	if s.pluginMarketState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 4, "正在读取插件市场…")
		return
	}
	if stateView(c, s.pluginMarketState, s.pluginMarketErr, "市场暂无插件", stateViewText{
		loading:     "正在读取插件市场…",
		errorMsg:    "插件市场加载失败：" + s.pluginMarketErr + "。请检查网络后点右上角刷新",
		unavailable: s.pluginMarketErr,
		idle:        "尚未加载：点右上角刷新",
	}) {
		return
	}
	ui.Text(c, "数据来自 EchoMusicNext 官方插件索引与公开热度统计；仅「声明式 plugin.json」插件可在本应用安装。").
		FontSize(CaptionSize).TextColor(t.TextMuted).Wrap()
	for i := range s.pluginMarketRows {
		s.pluginMarketCard(c, t, &s.pluginMarketRows[i])
	}
}

// pluginMarketCard 画市场插件卡片：名称/版本/作者/热度 + 安装或更新按钮。
func (s *Shell) pluginMarketCard(c *ui.Context, t *ui.Theme, row *PluginMarketRow) {
	card := ui.Column(c).FillWidth().Background(t.Surface).Radius(PaneRadius).
		Border(0.5, t.Border).Padding(14, 16).Gap(8)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, row.Name).FontSize(15).FontWeight(600).SingleLine()
				meta := ""
				if row.Version != "" {
					meta = "v" + row.Version + " · "
				}
				if row.Author != "" {
					meta += row.Author
				}
				if row.Score > 0 {
					if meta != "" {
						meta += " · "
					}
					meta += "热度 " + fmt.Sprintf("%d", row.Score)
				}
				if meta != "" {
					ui.Text(c, meta).FontSize(CaptionSize).TextColor(t.TextMuted).SingleLine()
				}
			})
			if !row.Installable {
				ui.Text(c, "不兼容").FontSize(CaptionSize).TextColor(t.Danger)
				return
			}
			label := "安装"
			if row.Installed && row.UpdateAvailable {
				label = "更新"
			} else if row.Installed {
				label = "已安装"
			}
			if s.pluginMarketBusyID == row.ID {
				label = "处理中…"
			}
			if label == "已安装" {
				ui.Text(c, "已安装 v"+row.InstalledVersion).FontSize(CaptionSize).TextColor(t.TextMuted)
				return
			}
			if s.pluginMarketBusyID == "" && primaryButton(c, label).Clicked() {
				s.installPluginMarket(*row)
			}
		})
		if row.Description != "" {
			ui.Text(c, row.Description).FontSize(BodySize).TextColor(t.TextMuted).Wrap()
		}
		if len(row.Tags) > 0 {
			ui.Text(c, "标签："+strings.Join(row.Tags, " · ")).FontSize(CaptionSize).TextColor(t.TextMuted).SingleLine()
		}
		if row.Homepage != "" {
			ui.Text(c, row.Homepage).FontSize(CaptionSize).TextColor(t.Accent).SingleLine()
		}
		if !row.Installable && row.Reason != "" {
			ui.Text(c, row.Reason).FontSize(CaptionSize).TextColor(t.TextMuted).Wrap()
		}
	})
}

// pluginInstallRow 是“从目录安装 + 开发目录”提示行。
func (s *Shell) pluginInstallRow(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		label := "从目录安装"
		if s.pluginBusy {
			label = "安装中…"
		}
		if s.deps.Plugin.PickDir == nil {
			ui.Text(c, "未接入插件服务").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if primaryButton(c, label).Clicked() && !s.pluginBusy {
			s.startPluginInstall()
		}
		if s.deps.Plugin.DevDir != nil {
			if dir := s.deps.Plugin.DevDir(); dir != "" {
				ui.Text(c, "开发目录："+dir).TextColor(t.TextMuted).FontSize(CaptionSize).
					SingleLine().Grow(1).Tooltip(dir)
			}
		}
	})
}

// pluginCard 画一个插件卡片。
func (s *Shell) pluginCard(c *ui.Context, t *ui.Theme, row *PluginRow) {
	expanded := s.pluginExpanded == row.ID
	card := ui.Column(c).FillWidth().Background(t.Surface).Radius(PaneRadius).
		Border(0.5, t.Border).Padding(14, 16).Gap(10)
	card.Children(func() {
		// 标题行：名称 + 版本 + 状态 + 开关。
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, row.Name).FontSize(15).FontWeight(600).SingleLine()
				meta := "v" + row.Version
				if row.Author != "" {
					meta += " · " + row.Author
				}
				meta += " · " + pluginStatusText(row)
				ui.Text(c, meta).FontSize(CaptionSize).TextColor(pluginStatusColor(t, row)).SingleLine()
			})
			// 详情展开 / 收起。
			if pluginTextButton(c, t, map[bool]string{true: "收起", false: "详情"}[expanded]).Clicked() {
				if expanded {
					s.pluginExpanded = ""
				} else {
					s.pluginExpanded = row.ID
				}
				s.refresh()
			}
			// 启停开关。
			if s.deps.Plugin.SetEnabled != nil {
				want := row.Enabled
				if settingSwitch(c, &want).Changed() {
					s.togglePluginEnabled(row, want)
				}
			}
		})
		if row.Description != "" {
			ui.Text(c, row.Description).FontSize(BodySize).TextColor(t.TextMuted).Wrap()
		}
		if expanded {
			s.pluginDetail(c, t, row)
		}
		// 卸载（二次确认）。
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c).Grow(1)
			if s.pluginConfirm == row.ID {
				ui.Text(c, "确认卸载？").FontSize(CaptionSize).TextColor(t.Danger)
				if dangerButton(c, "确认卸载").Clicked() {
					s.confirmPluginUninstall(row.ID)
				}
				if pluginTextButton(c, t, "取消").Clicked() {
					s.cancelPluginUninstall()
				}
			} else if s.deps.Plugin.Uninstall != nil {
				if pluginTextButton(c, t, "卸载").Clicked() {
					s.requestPluginUninstall(row.ID)
				}
			}
		})
	})
}

// pluginDetail 画展开后的权限 / 扩展点信息。
func (s *Shell) pluginDetail(c *ui.Context, t *ui.Theme, row *PluginRow) {
	if row.Homepage != "" {
		ui.Text(c, row.Homepage).FontSize(CaptionSize).TextColor(t.Accent).SingleLine()
	}
	// 权限与授权。
	if len(row.Permissions) > 0 {
		ui.Text(c, "权限").FontSize(13).FontWeight(600).TextColor(t.TextMuted)
		for i := range row.Permissions {
			p := &row.Permissions[i]
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, p.Label+"（"+p.Risk+"）").FontSize(13.5).
						TextColor(pluginRiskColor(t, p.Risk)).SingleLine()
					if p.Description != "" {
						ui.Text(c, p.Description).FontSize(12).TextColor(t.TextMuted).Wrap()
					}
				})
				if s.deps.Plugin.SetPermissions != nil {
					if settingSwitch(c, &p.Granted).Changed() {
						s.togglePluginPermission(row, i)
					}
				}
			})
		}
		if row.NeedsAuth() && s.deps.Plugin.SetPermissions != nil {
			if primaryButton(c, "授权全部权限").Clicked() {
				s.grantAllPluginPermissions(row)
			}
		}
	}
	// 扩展点摘要。
	var ext []string
	if len(row.Settings) > 0 {
		ext = append(ext, fmt.Sprintf("设置项 %d", len(row.Settings)))
	}
	if len(row.Playbar) > 0 {
		ext = append(ext, fmt.Sprintf("播放栏小组件 %d", len(row.Playbar)))
	}
	if len(row.Pages) > 0 {
		ext = append(ext, fmt.Sprintf("帮助页 %d", len(row.Pages)))
	}
	if len(row.RenderPages) > 0 {
		ext = append(ext, fmt.Sprintf("渲染页面 %d", len(row.RenderPages)))
	}
	if len(row.Actions) > 0 {
		ext = append(ext, fmt.Sprintf("动作 %d", len(row.Actions)))
	}
	if len(ext) > 0 {
		ui.Text(c, "扩展点："+strings.Join(ext, " · ")).FontSize(CaptionSize).TextColor(t.TextMuted).Wrap()
	}
	// 声明式渲染页面入口（活动插件才可打开；页面也出现在侧栏导航）。
	if len(row.RenderPages) > 0 && row.Active {
		for i := range row.RenderPages {
			pg := row.RenderPages[i]
			if pluginTextButton(c, t, "打开页面："+pg.Title).Clicked() {
				s.openPluginRenderPage(pg)
			}
		}
	}
	// 帮助页入口。
	for i := range row.Pages {
		pg := row.Pages[i]
		if pluginTextButton(c, t, "查看帮助："+pg.Title).Clicked() {
			page := pg
			s.openPluginPage(row.Name, &page)
		}
	}
	// 可运行命令动作。
	for i := range row.Actions {
		a := row.Actions[i]
		if a.Kind == "command" && s.deps.Plugin.RunAction != nil {
			if !row.Active {
				ui.Text(c, "动作「"+a.Label+"」需启用并授权后可用").FontSize(CaptionSize).TextColor(t.TextMuted)
				continue
			}
			if pluginTextButton(c, t, "运行："+a.Label).Clicked() {
				s.runPluginAction(row.ID, a.ID)
			}
		}
	}
}

// pluginHelpPage 渲染插件的声明式帮助页。
func (s *Shell) pluginHelpPage(c *ui.Context, t *ui.Theme) {
	page := s.pluginPageView
	pageHeader(c, page.Title, page.Subtitle, func() {
		if pluginTextButton(c, t, "返回插件").Clicked() {
			s.pluginPageView = nil
			s.pluginPageName = ""
			s.refresh()
		}
	})
	pageScroll(c, 10, func() {
		ui.Text(c, "来自插件："+s.pluginPageName).FontSize(CaptionSize).TextColor(t.TextMuted)
		for _, sec := range page.Sections {
			ui.Column(c).FillWidth().Background(t.Surface).Radius(PaneRadius).
				Border(0.5, t.Border).Padding(14, 16).Gap(6).Children(func() {
				if sec.Heading != "" {
					ui.Text(c, sec.Heading).FontSize(14).FontWeight(600)
				}
				if sec.Body != "" {
					ui.Text(c, sec.Body).FontSize(BodySize).TextColor(t.TextMuted).Wrap()
				}
			})
		}
		if len(page.Sections) == 0 {
			ui.Text(c, "该帮助页没有内容").FontSize(CaptionSize).TextColor(t.TextMuted)
		}
	})
}

// pluginSettingsSection 在设置页渲染「插件」分组：管理入口 + 各活动插件的声明式设置。
func (s *Shell) pluginSettingsSection(c *ui.Context, k *settingsKit) {
	if s.deps.Plugin.List == nil {
		return
	}
	k.group(c, "插件", func() {
		k.row(c, "插件管理", "安装、启停、授权与卸载插件", func() {
			if pluginTextButton(c, c.Theme(), "打开").Clicked() {
				s.navigate(pagePlugins)
			}
		})
		for si := range s.pluginSections {
			section := &s.pluginSections[si]
			for ii := range section.Items {
				item := &section.Items[ii]
				k.row(c, item.Label, item.Description, func() {
					val := item.Value
					if settingSwitch(c, &val).Changed() {
						if s.deps.Plugin.SetSetting != nil {
							if err := s.deps.Plugin.SetSetting(section.PluginID, item.ID, val); err != nil {
								s.notice = "保存插件设置失败：" + pluginReason(err)
							} else {
								item.Value = val
								s.refreshPluginContribs()
							}
						}
					}
				})
			}
		}
	})
}

// ---------------- 小组件 / 状态辅助 ----------------

// pluginReason 保留插件依赖/冲突错误的完整原因（可能有多项）。briefReason 按
// 80 字节截断，中文错误容易把说明切坏；这里按 rune 限制到 240 字。
func pluginReason(err error) string {
	if err == nil {
		return ""
	}
	text := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
	const maxRunes = 240
	runes := []rune(text)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return text
}

// pluginTextButton 是一个紧凑的文字按钮（用于卡片内的次要动作）。
func pluginTextButton(c *ui.Context, t *ui.Theme, label string) ui.Element {
	b := ui.ButtonBase(c).Height(30).PaddingX(12).Radius(ControlRadius).
		AlignItems(ui.Center).Label(label)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.Text).SingleLine()
	})
	return b
}

func pluginStatusText(row *PluginRow) string {
	switch {
	case row.Active:
		return "已启用"
	case row.Enabled && row.NeedsAuth():
		return "需授权"
	case row.Enabled:
		return "已启用"
	default:
		return "已停用"
	}
}

func pluginStatusColor(t *ui.Theme, row *PluginRow) ui.Color {
	switch {
	case row.Active:
		return t.Accent
	case row.Enabled && row.NeedsAuth():
		return t.Danger
	default:
		return t.TextMuted
	}
}

func pluginRiskColor(t *ui.Theme, risk string) ui.Color {
	if strings.Contains(risk, "高") {
		return t.Danger
	}
	return t.Text
}
