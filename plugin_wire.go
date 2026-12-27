package main

// 插件系统的顶层接线：把 plugin.Manager 适配成 ui.PluginDeps，并把 manager 的
// 领域类型映射成界面视图模型（界面不直接依赖 plugin 包）。

import (
	"context"

	"github.com/egoist/mygo"

	"probe/plugin"
	appui "probe/ui"
)

// pluginDepsFor 把插件管理器适配成 ShellDeps.Plugin；m 为 nil 时返回零值
// （界面各功能显示「未接入」）。
func pluginDepsFor(m *plugin.Manager) appui.PluginDeps {
	if m == nil {
		return appui.PluginDeps{}
	}
	market := plugin.DefaultMarket()
	return appui.PluginDeps{
		List: func() ([]appui.PluginRow, error) {
			return mapPluginRows(m.List()), nil
		},
		Install: func(srcDir string) (*appui.PluginRow, error) {
			e, err := m.InstallDir(srcDir)
			if err != nil {
				return nil, err
			}
			row := mapPluginEntry(e)
			return &row, nil
		},
		Uninstall:      m.Uninstall,
		SetEnabled:     m.SetEnabled,
		SetPermissions: m.SetPermissions,
		SetSetting:     m.SetSetting,
		RunAction: func(ctx context.Context, id, actionID string) (string, error) {
			res, err := m.RunAction(ctx, id, actionID)
			if err != nil {
				return "", err
			}
			if res.TimedOut {
				return "（运行超时）", nil
			}
			out := res.Stdout
			if res.Stderr != "" {
				if out != "" {
					out += "；"
				}
				out += "stderr: " + res.Stderr
			}
			return out, nil
		},
		// 目录选择框在后台 goroutine 调用（Dialog.Open 会 postMain）。
		PickDir: func() (string, error) {
			dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Title:       "选择插件目录（含 plugin.json）",
				ButtonLabel: "选择",
				Directory:   true,
			})
			if err != nil {
				return "", err
			}
			if len(dirs) == 0 {
				return "", nil // 用户取消
			}
			return dirs[0], nil
		},
		SettingsSections: func() []appui.PluginSettingsSection {
			return mapPluginSections(m)
		},
		PlaybarWidgets: func() []appui.PluginPlaybarWidget {
			return mapPluginWidgets(m)
		},
		RenderPages:  func() []appui.PluginRenderPage { return mapPluginRenderPages(m) },
		ResolveAsset: m.ResolveAsset,
		DevDir:       func() string { return m.Root() },
		MarketList: func(ctx context.Context) ([]appui.PluginMarketRow, error) {
			entries, err := market.Catalog(ctx)
			if err != nil {
				return nil, err
			}
			installed := make(map[string]plugin.Entry)
			for _, e := range m.List() {
				installed[e.Manifest.ID] = e
			}
			out := make([]appui.PluginMarketRow, 0, len(entries))
			for _, e := range entries {
				row := appui.PluginMarketRow{
					ID: e.ID, Name: e.Name, Version: e.Version, Author: e.Author,
					Description: e.Description, Homepage: e.Homepage,
					Tags: append([]string(nil), e.Tags...), Score: e.Score,
					Installable: e.Installable, Reason: e.IncompatibleReason,
				}
				if inst, ok := installed[e.ID]; ok {
					row.Installed = true
					row.InstalledVersion = inst.Manifest.Version
					if cmp, ok := plugin.CompareVersions(e.Version, inst.Manifest.Version); ok && cmp > 0 {
						row.UpdateAvailable = true
					}
				}
				out = append(out, row)
			}
			return out, nil
		},
		MarketInstall: func(ctx context.Context, id string) error {
			_, err := market.Install(ctx, id, m)
			return err
		},
	}
}

func mapPluginRows(entries []plugin.Entry) []appui.PluginRow {
	out := make([]appui.PluginRow, 0, len(entries))
	for _, e := range entries {
		out = append(out, mapPluginEntry(e))
	}
	return out
}

func mapPluginEntry(e plugin.Entry) appui.PluginRow {
	row := appui.PluginRow{
		ID:          e.Manifest.ID,
		Name:        e.Manifest.Name,
		Version:     e.Manifest.Version,
		Author:      e.Manifest.Author,
		Description: e.Manifest.Description,
		Homepage:    e.Manifest.Homepage,
		Enabled:     e.Enabled,
		Active:      e.Active(),
	}
	for _, p := range e.Manifest.Permissions {
		info, _ := plugin.LookupPermission(p)
		row.Permissions = append(row.Permissions, appui.PluginPermission{
			ID:          p,
			Label:       info.Label,
			Description: info.Description,
			Risk:        info.Risk.String(),
			Granted:     e.Granted[p],
		})
	}
	for _, s := range e.Manifest.Settings {
		value, _ := e.SettingValue(s.ID)
		row.Settings = append(row.Settings, appui.PluginSetting{
			ID: s.ID, Label: s.Label, Description: s.Description, Value: value,
		})
	}
	for _, w := range e.Manifest.Playbar {
		row.Playbar = append(row.Playbar, appui.PluginPlaybarWidget{
			PluginID: e.Manifest.ID, PluginName: e.Manifest.Name,
			ID: w.ID, Label: w.Label, Icon: w.Icon, Action: w.Action,
		})
	}
	for _, p := range e.Manifest.Pages {
		page := appui.PluginPage{ID: p.ID, Title: p.Title, Subtitle: p.Subtitle}
		for _, sec := range p.Sections {
			page.Sections = append(page.Sections, appui.PluginPageSection{Heading: sec.Heading, Body: sec.Body})
		}
		row.Pages = append(row.Pages, page)
	}
	if e.Manifest.Render != nil {
		for _, p := range e.Manifest.Render.Pages {
			row.RenderPages = append(row.RenderPages, appui.PluginRenderPage{
				PluginID: e.Manifest.ID, PluginName: e.Manifest.Name,
				ID: p.ID, Title: p.Title, Subtitle: p.Subtitle,
				Root:    mapPluginRenderNode(p.Root),
				Actions: mapPluginActions(e.Manifest.Actions),
			})
		}
	}
	for _, a := range e.Manifest.Actions {
		row.Actions = append(row.Actions, appui.PluginAction{ID: a.ID, Label: a.Label, Kind: a.Kind, Builtin: a.Builtin})
	}
	return row
}

func mapPluginActions(actions []plugin.Action) []appui.PluginAction {
	out := make([]appui.PluginAction, 0, len(actions))
	for _, a := range actions {
		out = append(out, appui.PluginAction{ID: a.ID, Label: a.Label, Kind: a.Kind, Builtin: a.Builtin})
	}
	return out
}

func mapPluginRenderNode(n plugin.RenderNode) appui.PluginRenderNode {
	out := appui.PluginRenderNode{
		Type: n.Type, Gap: n.Gap, Padding: n.Padding, Width: n.Width, Height: n.Height,
		Radius: n.Radius, Background: n.Background, BorderColor: n.BorderColor,
		BorderWidth: n.BorderWidth, Text: n.Text, FontSize: n.FontSize,
		FontWeight: n.FontWeight, Color: n.Color, Align: n.Align,
		Src: n.Src, Fit: n.Fit, Label: n.Label, Action: n.Action,
		Variant: n.Variant, Direction: n.Direction,
	}
	// 默认换行：插件不写 wrap 时长文本也按阅读排版换行。
	out.Wrap = n.Wrap == nil || *n.Wrap
	for _, child := range n.Children {
		out.Children = append(out.Children, mapPluginRenderNode(child))
	}
	return out
}

func mapPluginRenderPages(m *plugin.Manager) []appui.PluginRenderPage {
	contribs := m.RenderPages()
	out := make([]appui.PluginRenderPage, 0, len(contribs))
	for _, c := range contribs {
		out = append(out, appui.PluginRenderPage{
			PluginID: c.PluginID, PluginName: c.PluginName,
			ID: c.Page.ID, Title: c.Page.Title, Subtitle: c.Page.Subtitle,
			Root:    mapPluginRenderNode(c.Page.Root),
			Actions: mapPluginActions(c.Actions),
		})
	}
	return out
}

func mapPluginSections(m *plugin.Manager) []appui.PluginSettingsSection {
	sections := m.SettingsSections()
	out := make([]appui.PluginSettingsSection, 0, len(sections))
	for _, sec := range sections {
		e, _ := m.Get(sec.PluginID)
		item := appui.PluginSettingsSection{
			PluginID: sec.PluginID, PluginName: sec.PluginName, Title: sec.Title,
		}
		for _, s := range sec.Items {
			value, _ := e.SettingValue(s.ID)
			item.Items = append(item.Items, appui.PluginSetting{
				ID: s.ID, Label: s.Label, Description: s.Description, Value: value,
			})
		}
		out = append(out, item)
	}
	return out
}

func mapPluginWidgets(m *plugin.Manager) []appui.PluginPlaybarWidget {
	ws := m.PlaybarWidgets()
	out := make([]appui.PluginPlaybarWidget, 0, len(ws))
	for _, w := range ws {
		out = append(out, appui.PluginPlaybarWidget{
			PluginID: w.PluginID, PluginName: w.PluginName,
			ID: w.Widget.ID, Label: w.Widget.Label, Icon: w.Widget.Icon, Action: w.Widget.Action,
		})
	}
	return out
}
