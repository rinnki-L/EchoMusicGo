package plugin

// 四类声明式扩展点的聚合视图：页面 / 渲染页 / 设置 / 播放栏。只有「已启用且已
// 完整授权」的插件的扩展点才会出现在这里，保证停用或未授权的插件不干扰界面。

// SettingsSection 是一个插件贡献的设置分组（渲染到「设置 → 插件」）。
type SettingsSection struct {
	PluginID   string
	PluginName string
	Title      string
	Items      []Setting
}

// PlaybarContribution 是一个插件贡献的播放栏小组件。
type PlaybarContribution struct {
	PluginID   string
	PluginName string
	Widget     PlaybarWidget
}

// PageContribution 是一个插件贡献的帮助页。
type PageContribution struct {
	PluginID   string
	PluginName string
	Page       DeclaredPage
}

// RenderPageContribution 是一个插件贡献的声明式渲染页面。Actions 随页面
// 一起带给界面，供按钮解析 action 的 kind 与 builtin 名称（界面不 import
// plugin 包）。
type RenderPageContribution struct {
	PluginID   string
	PluginName string
	Page       RenderPage
	Actions    []Action
}

// SettingsSections 汇总全部活动插件的设置分组（每个插件一组）。
func (m *Manager) SettingsSections() []SettingsSection {
	var out []SettingsSection
	for _, e := range m.ActiveEntries() {
		if len(e.Manifest.Settings) == 0 {
			continue
		}
		out = append(out, SettingsSection{
			PluginID:   e.Manifest.ID,
			PluginName: e.Manifest.Name,
			Title:      e.Manifest.Name,
			Items:      append([]Setting(nil), e.Manifest.Settings...),
		})
	}
	return out
}

// PlaybarWidgets 汇总全部活动插件的播放栏小组件。
func (m *Manager) PlaybarWidgets() []PlaybarContribution {
	var out []PlaybarContribution
	for _, e := range m.ActiveEntries() {
		for _, w := range e.Manifest.Playbar {
			out = append(out, PlaybarContribution{
				PluginID:   e.Manifest.ID,
				PluginName: e.Manifest.Name,
				Widget:     w,
			})
		}
	}
	return out
}

// Pages 汇总全部活动插件的帮助页。
func (m *Manager) Pages() []PageContribution {
	var out []PageContribution
	for _, e := range m.ActiveEntries() {
		for _, p := range e.Manifest.Pages {
			out = append(out, PageContribution{
				PluginID:   e.Manifest.ID,
				PluginName: e.Manifest.Name,
				Page:       p,
			})
		}
	}
	return out
}

// ResolveAction 查找某插件的动作声明。
func (m *Manager) ResolveAction(pluginID, actionID string) (Action, bool) {
	e, ok := m.Get(pluginID)
	if !ok {
		return Action{}, false
	}
	for _, a := range e.Manifest.Actions {
		if a.ID == actionID {
			return a, true
		}
	}
	return Action{}, false
}
