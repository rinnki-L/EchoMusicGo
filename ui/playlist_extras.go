package ui

// B2：歌单分类标签（playlist_tags）、导入歌单（import_playlist）、歌单库排序
// （playlist_sort）三块界面。全部沿用既有三态（stateView）与请求代号纪律：
// 网络在 goroutine，结果经注入的 update 回主线程，迟到响应按 generation 丢弃。
//
// 依赖方向：ui 只依赖 domain（含共享 DTO，如 domain.PlaylistCard），不 import
// services，也不直接 import api 子包。

import (
	"context"
	"fmt"
	"log"
	"probe/domain"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ---------------- view model ----------------

// PlaylistTag 是一个子标签（可点击筛选）。
type PlaylistTag struct {
	ID   string
	Name string
}

// PlaylistTagGroup 是一个标签分组（父标签 + 子标签）。服务层从
// playlist_tags.Category 映射而来。
type PlaylistTagGroup struct {
	ID       string
	Name     string
	Children []PlaylistTag
}

// ImportTaskRow 是一个导入任务的界面 view model（服务端字段可选，缺省保持 nil）。
type ImportTaskRow struct {
	TaskID      uint64
	CloudListID uint64
	Title       string
	Status      *int32
	Total       *uint64
	Matched     *uint64
	Imported    *uint64
	Missed      *uint64
	Message     string
}

// LibrarySortOrder 是歌单库排序的一格：歌单 ID + 归属 + 目标位置。
// 接线层映射成 services.LibrarySortTarget（Kind 由 "owned"/"collected" 转枚举）。
type LibrarySortOrder struct {
	CloudListID uint64
	Kind        string
	Position    uint32
}

// ---------------- 歌单分类标签（playlist_tags）----------------

// ensurePlaylistTags 只在第一次进入「歌单分类」页时加载标签。
func (s *Shell) ensurePlaylistTags() {
	if s.tagLoaded {
		return
	}
	s.tagLoaded = true
	s.loadPlaylistTags()
}

func (s *Shell) loadPlaylistTags() {
	s.tagGen++
	gen := s.tagGen
	s.tagErr = ""
	if s.deps.PlaylistTags == nil {
		s.tagState = stateUnavailable
		s.tagErr = "未接入歌单标签服务"
		return
	}
	s.tagState = stateLoading
	fetch := s.deps.PlaylistTags
	go func() {
		groups, err := fetch(context.Background())
		s.update(func() { s.applyPlaylistTags(gen, groups, err) })
	}()
}

func (s *Shell) applyPlaylistTags(gen uint64, groups []PlaylistTagGroup, err error) {
	if gen != s.tagGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌单标签加载失败: %v", err)
		s.tagState = stateError
		s.tagErr = s.briefReason(err)
		return
	}
	if len(groups) == 0 {
		s.tagState = stateEmpty
		return
	}
	s.tagGroups = groups
	s.tagState = stateLoaded
}

// selectTag 选中一个子标签并按分类拉推荐歌单。
func (s *Shell) selectTag(tagID string) {
	s.tagSelected = tagID
	s.loadTagPlaylists(tagID)
}

func (s *Shell) loadTagPlaylists(tagID string) {
	s.tagCardGen++
	gen := s.tagCardGen
	s.tagCardErr = ""
	if s.deps.PlaylistsByCategory == nil {
		s.tagCardState = stateUnavailable
		s.tagCardErr = "未接入按分类推荐歌单服务"
		return
	}
	s.tagCardState = stateLoading
	fetch := s.deps.PlaylistsByCategory
	go func() {
		cards, err := fetch(context.Background(), tagID)
		s.update(func() { s.applyTagPlaylists(gen, cards, err) })
	}()
}

func (s *Shell) applyTagPlaylists(gen uint64, cards []domain.PlaylistCard, err error) {
	if gen != s.tagCardGen {
		return
	}
	if err != nil {
		log.Printf("ui: 按分类加载歌单失败: %v", err)
		s.tagCardState = stateError
		s.tagCardErr = s.briefReason(err)
		return
	}
	if len(cards) == 0 {
		s.tagCardState = stateEmpty
		return
	}
	s.tagCards = cards
	s.tagCardState = stateLoaded
	s.tagCardGrid = ui.GridState{}
}

func (s *Shell) playlistTagsPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "歌单分类", "按标签浏览推荐歌单", func() {
			if iconButton(c, iconRefresh, "刷新", "刷新歌单分类标签").Clicked() {
				s.loadPlaylistTags()
			}
		})

		if stateView(c, s.tagState, s.tagErr, "服务端没有返回歌单分类",
			stateViewText{loading: "分类标签加载中…", errorMsg: "标签加载失败：" + s.tagErr + "。可点「刷新」重试"}) {
			return
		}

		pageScroll(c, pageGap, func() {
			for _, group := range s.tagGroups {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					if group.Name != "" {
						cloudySectionTitle(c, group.Name)
					}
					ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
						for _, tag := range group.Children {
							child := tag
							selected := child.ID != "" && child.ID == s.tagSelected
							var btn ui.Element
							if selected {
								btn = primaryButton(c, child.Name)
							} else {
								btn = pillButton(c, nil, child.Name, t.SurfaceHover, t.Text)
							}
							if btn.Clicked() && !selected {
								s.selectTag(child.ID)
							}
						}
					})
				})
			}

			if s.tagSelected == "" {
				ui.Text(c, "选择一个标签查看对应推荐歌单").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			}
			ui.Divider(c)
			if stateView(c, s.tagCardState, s.tagCardErr, "这个标签下没有推荐歌单",
				stateViewText{loading: "歌单加载中…", errorMsg: "歌单加载失败：" + s.tagCardErr}) {
				return
			}
			s.tagCardGrid.Selected = &s.tagCardPick
			grid := ui.GridView(c, &s.tagCardGrid, len(s.tagCards), 150,
				contentCardHeight(150, CoverCard), func(i int) {
					card := s.tagCards[i]
					meta := card.Creator
					if card.SongCount != nil {
						if meta != "" {
							meta += " · "
						}
						meta += fmt.Sprintf("%d 首", *card.SongCount)
					}
					if meta == "" {
						meta = "歌单"
					}
					s.contentCard(c, t, ContentCard{
						Title:    card.Title,
						Subtitle: meta,
						CoverURL: card.CoverURL,
						Width:    150,
						Cover:    CoverCard,
						Selected: i == s.tagCardPick,
						OnClick:  func() { s.openTopPlaylist(card) },
					})
				}).FillWidth().Height(440)
			_ = grid
		})
	})
}

// ---------------- 导入歌单（import_playlist）----------------

func (s *Shell) importPlaylistPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "导入歌单", "粘贴酷狗歌单分享链接，导入到我的歌单")

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "未登录：导入歌单需要酷狗账号。").TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		ui.Row(c).Gap(8).Children(func() {
			in := ui.TextInput(c, &s.importURL).
				Placeholder("https://music.kugou.com/...").Label("歌单分享链接").Width(420)
			submit := primaryButton(c, "导入").Clicked() || in.Submitted()
			if s.importBusy {
				ui.Text(c, "提交中…").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			}
			if submit {
				s.submitImport()
			}
		})

		if msg, show := stateMessage(s.importState, s.importErr, ""); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}

		if s.importTask != nil {
			s.importTaskCard(c, t)
		}
	})
}

// submitImport 校验链接并异步发起导入。
func (s *Shell) submitImport() {
	if s.importBusy {
		return
	}
	url := strings.TrimSpace(s.importURL)
	if url == "" {
		s.importState = stateError
		s.importErr = "请输入歌单分享链接"
		s.refresh()
		return
	}
	if !strings.Contains(url, "https://") {
		s.importState = stateError
		s.importErr = "歌单分享链接需以 https:// 开头"
		s.refresh()
		return
	}
	if s.deps.ImportPlaylist == nil {
		s.importState = stateUnavailable
		s.importErr = "未接入导入歌单服务"
		s.refresh()
		return
	}
	fetch := s.deps.ImportPlaylist
	s.importBusy = true
	s.importState = stateLoading
	s.importErr = ""
	s.importTask = nil
	s.importStatusRows = nil
	s.refresh()
	go func() {
		task, err := fetch(context.Background(), url)
		s.update(func() { s.applyImport(task, err) })
	}()
}

func (s *Shell) applyImport(task *ImportTaskRow, err error) {
	s.importBusy = false
	if err != nil {
		log.Printf("ui: 导入歌单失败: %v", err)
		s.importState = stateError
		s.importErr = "导入失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	s.importState = stateLoaded
	s.importTask = task
	s.importDialogOpen = false
	if task != nil && task.Title != "" {
		s.notice = "已创建导入任务：" + task.Title
	} else {
		s.notice = "已创建导入任务"
	}
	s.refresh()
}

// importTaskCard 显示导入任务摘要与「刷新状态」。
func (s *Shell) importTaskCard(c *ui.Context, t *ui.Theme) {
	task := s.importTask
	ui.Column(c).FillWidth().Gap(6).Padding(10, 12).Background(t.Surface).
		Radius(CardRadius).Children(func() {
		title := task.Title
		if title == "" {
			title = "导入任务"
		}
		ui.Text(c, title).FontSize(BodySize).Bold()
		ui.Text(c, importTaskSummary(task)).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		if task.Message != "" {
			ui.Text(c, task.Message).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if len(s.importStatusRows) > 0 {
			ui.Divider(c)
			for _, row := range s.importStatusRows {
				ui.Text(c, importTaskSummary(&row)).TextColor(t.Text).FontSize(CaptionSize).Wrap()
			}
		}
		if s.importStatusErr != "" {
			ui.Text(c, "状态查询失败："+s.importStatusErr).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if task.TaskID != 0 && s.deps.ImportPlaylistStatus != nil {
			if pillButton(c, nil, "刷新状态", t.SurfaceHover, t.Text).Clicked() {
				s.loadImportStatus(task.TaskID)
			}
		}
	})
}

func (s *Shell) loadImportStatus(taskID uint64) {
	if s.deps.ImportPlaylistStatus == nil || taskID == 0 {
		return
	}
	s.importStatusErr = ""
	fetch := s.deps.ImportPlaylistStatus
	go func() {
		rows, err := fetch(context.Background(), []uint64{taskID})
		s.update(func() { s.applyImportStatus(rows, err) })
	}()
}

func (s *Shell) applyImportStatus(rows []ImportTaskRow, err error) {
	if err != nil {
		log.Printf("ui: 导入状态查询失败: %v", err)
		s.importStatusErr = s.briefReason(err)
		s.refresh()
		return
	}
	s.importStatusRows = rows
	s.importStatusErr = ""
	s.refresh()
}

// importTaskSummary 把导入任务的数字拼成一行可读文本，缺省字段不显示。
func importTaskSummary(task *ImportTaskRow) string {
	parts := []string{}
	if task.Status != nil {
		parts = append(parts, fmt.Sprintf("状态 %d", *task.Status))
	}
	if task.Total != nil {
		parts = append(parts, fmt.Sprintf("共 %d 首", *task.Total))
	}
	if task.Matched != nil {
		parts = append(parts, fmt.Sprintf("匹配 %d", *task.Matched))
	}
	if task.Imported != nil {
		parts = append(parts, fmt.Sprintf("已导入 %d", *task.Imported))
	}
	if task.Missed != nil {
		parts = append(parts, fmt.Sprintf("缺失 %d", *task.Missed))
	}
	if len(parts) == 0 {
		return "（服务端尚未返回进度）"
	}
	return strings.Join(parts, " · ")
}

// ---------------- 歌单库排序（playlist_sort）----------------

// toggleLibrarySort 打开/关闭歌单库排序模式。
func (s *Shell) toggleLibrarySort() {
	if s.deps.SortLibrary == nil {
		s.notice = "未接入歌单排序服务"
		s.refresh()
		return
	}
	s.librarySortMode = !s.librarySortMode
	s.refresh()
}

// moveLibrary 在自建歌单组内上移(delta=-1)/下移(delta=+1)一格，然后提交整个自建组顺序。
// 只允许自建歌单之间移动；收藏歌单只读，不参与库排序（服务端强校验组合唯一）。
func (s *Shell) moveLibrary(idx, delta int) {
	if s.librarySortBusy || s.deps.SortLibrary == nil {
		return
	}
	j := idx + delta
	if idx < 0 || j < 0 || idx >= len(s.playlists) || j >= len(s.playlists) {
		return
	}
	if s.playlists[idx].Collected() || s.playlists[j].Collected() {
		return
	}
	rows := s.playlists
	rows[idx], rows[j] = rows[j], rows[idx]
	targets := make([]LibrarySortOrder, 0, len(rows))
	position := uint32(0)
	for _, row := range rows {
		if row.Collected() {
			continue
		}
		targets = append(targets, LibrarySortOrder{CloudListID: row.CloudListID, Kind: "owned", Position: position})
		position++
	}
	s.submitLibrarySort(targets)
}

func (s *Shell) submitLibrarySort(targets []LibrarySortOrder) {
	if s.deps.SortLibrary == nil {
		s.notice = "未接入歌单排序服务"
		s.refresh()
		return
	}
	sort := s.deps.SortLibrary
	s.librarySortBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := sort(context.Background(), targets)
		s.update(func() { s.applyLibrarySort(err) })
	}()
}

func (s *Shell) applyLibrarySort(err error) {
	s.librarySortBusy = false
	if err != nil {
		log.Printf("ui: 歌单排序失败: %v", err)
		s.notice = "歌单排序失败：" + s.briefReason(err)
		// 失败时重读，回滚到服务端顺序（本地顺序已改）。
		s.loadLibrary()
		s.refresh()
		return
	}
	s.notice = "已调整歌单顺序"
	s.loadLibrary()
	s.refresh()
}
