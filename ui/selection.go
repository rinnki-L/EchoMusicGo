package ui

// 歌曲列表多选与批量操作：歌单详情 / 专辑详情 / 搜索结果三处共用一套状态机。
//
// 对照 Cloudy 1.4.2 的列表多选交互（源码只读参考 viking://resources/nya-owo/cloudy）：
// 进入多选后点行切换选中、全选/取消全选、底部/顶部操作条显示已选数量；
// 批量动作只做现有后端能力（收藏/取消收藏、加入歌单、自建歌单移出、加入队列）。
// 会改账号数据的动作必须二次确认；失败保留选择态并给可读提示（不静默清空）。
//
// 选择按「当前列表下标」记录：列表重载、换页、换歌单时统一清空，避免把旧
// 下标映射到新曲目。所有网络写操作都在 goroutine 里跑，结果经 s.update 回主线程。

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// selectionScope 标识多选模式属于哪个歌曲列表。
type selectionScope int

const (
	selectionScopeNone selectionScope = iota
	selectionScopePlaylist
	selectionScopeAlbum
	selectionScopeSearch
	selectionScopeTracks
	selectionScopeDaily
	selectionScopeRecent
	selectionScopeArtistSongs
	selectionScopeFavorites
	selectionScopePurchased
)

// selectionDialog 是需要二次确认的批量动作（账号写操作）。
type selectionDialog int

const (
	selectionDialogNone selectionDialog = iota
	selectionDialogFavorite
	selectionDialogUnfavorite
	selectionDialogAddToPlaylist
	selectionDialogRemove
)

// selectionPage 返回该多选范围对应的页面。
func selectionPage(scope selectionScope) page {
	switch scope {
	case selectionScopePlaylist:
		return pagePlaylist
	case selectionScopeAlbum:
		return pageAlbum
	case selectionScopeSearch:
		return pageSearch
	case selectionScopeTracks:
		return pageTracks
	case selectionScopeDaily:
		return pageDaily
	case selectionScopeRecent:
		return pageRecent
	case selectionScopeArtistSongs:
		return pageArtist
	case selectionScopeFavorites:
		return pageFavorites
	case selectionScopePurchased:
		return pagePurchased
	default:
		return -1
	}
}

// syncSelectionScope 在每帧开头调用：离开所属页面就退出多选，防止旧选择
// 被带到另一个列表上。页面切换由 navigate/switchPage 完成，这里兜底。
func (s *Shell) syncSelectionScope() {
	if !s.sel.active {
		return
	}
	if selectionPage(s.sel.scope) != s.page {
		s.sel = shellSelection{}
	}
}

// selectionActiveFor 报告某个列表当前是否处于多选模式。
func (s *Shell) selectionActiveFor(scope selectionScope) bool {
	return s.sel.active && s.sel.scope == scope && selectionPage(scope) == s.page
}

// selectionRows 返回该范围当前的行（用于求已选歌曲/数量）。
func (s *Shell) selectionRows(scope selectionScope) []SearchRow {
	switch scope {
	case selectionScopePlaylist:
		return s.detailTracks
	case selectionScopeAlbum:
		return s.albumSongs.rows
	case selectionScopeSearch:
		return s.results
	case selectionScopeTracks:
		return s.tracksRows
	case selectionScopeDaily:
		return s.daily
	case selectionScopeRecent:
		return s.recentSelectionRows()
	case selectionScopeArtistSongs:
		return s.artistSongs.rows
	case selectionScopeFavorites:
		return s.favTracks
	case selectionScopePurchased:
		return s.purchased.purSongRows
	default:
		return nil
	}
}

// recentSelectionRows 返回「最近播放」当前页签的行：本机历史与云端历史共用
// 一个多选范围，切页签时由 recentPage 清空选择，避免下标落到另一份列表上。
// 映射与页面渲染同源，保证批量操作的歌曲集合与用户看到的一致。
func (s *Shell) recentSelectionRows() []SearchRow {
	now := time.Now()
	if s.recentTab == 1 {
		rows := make([]SearchRow, len(s.cloudHistoryRows))
		for i, item := range s.cloudHistoryRows {
			rows[i] = cloudHistoryRow(item, now)
		}
		return rows
	}
	rows := make([]SearchRow, len(s.recentRows))
	for i, rp := range s.recentRows {
		rows[i] = recentSearchRow(rp, now)
	}
	return rows
}

// beginSelection 进入多选模式；列表为空时不进入（返回 false）。
func (s *Shell) beginSelection(scope selectionScope) bool {
	if len(s.selectionRows(scope)) == 0 {
		s.notice = "当前列表没有歌曲，无法多选"
		s.refresh()
		return false
	}
	s.sel = shellSelection{active: true, scope: scope, chosen: make(map[int]struct{})}
	s.refresh()
	return true
}

// exitSelection 退出多选并清空选择态/对话框。
func (s *Shell) exitSelection() {
	s.sel = shellSelection{}
	s.refresh()
}

// toggleSelection 切换单行选中态；越界下标忽略。
func (s *Shell) toggleSelection(idx, total int) {
	if !s.sel.active || idx < 0 || idx >= total {
		return
	}
	if s.sel.chosen == nil {
		s.sel.chosen = make(map[int]struct{})
	}
	if _, ok := s.sel.chosen[idx]; ok {
		delete(s.sel.chosen, idx)
	} else {
		s.sel.chosen[idx] = struct{}{}
	}
	s.sel.err = ""
	s.refresh()
}

// isSelected 报告第 idx 行是否被选中。
func (s *Shell) isSelected(idx int) bool {
	if s.sel.chosen == nil {
		return false
	}
	_, ok := s.sel.chosen[idx]
	return ok
}

// selectionCount 统计仍然有效的已选行数（总数按当前列表）。
func (s *Shell) selectionCount() int {
	total := len(s.selectionRows(s.sel.scope))
	n := 0
	for idx := range s.sel.chosen {
		if idx >= 0 && idx < total {
			n++
		}
	}
	return n
}

// selectedAll 报告是否已全选。
func (s *Shell) selectedAll(total int) bool {
	return total > 0 && s.selectionCount() == total
}

// selectAllRows 全选当前列表。
func (s *Shell) selectAllRows(total int) {
	s.sel.chosen = make(map[int]struct{}, total)
	for i := 0; i < total; i++ {
		s.sel.chosen[i] = struct{}{}
	}
	s.sel.err = ""
	s.refresh()
}

// clearSelectedRows 取消全选（保持多选模式）。
func (s *Shell) clearSelectedRows() {
	s.sel.chosen = nil
	s.sel.err = ""
	s.refresh()
}

// selectedRowIndices 按列表顺序返回有效下标。
func (s *Shell) selectedRowIndices(total int) []int {
	out := make([]int, 0, len(s.sel.chosen))
	for idx := range s.sel.chosen {
		if idx >= 0 && idx < total {
			out = append(out, idx)
		}
	}
	// 地图迭代无序；批量调用必须按用户看到的行序提交。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// selectedSongs 按行序返回已选歌曲。
func (s *Shell) selectedSongs() []domain.SearchSong {
	rows := s.selectionRows(s.sel.scope)
	idx := s.selectedRowIndices(len(rows))
	out := make([]domain.SearchSong, 0, len(idx))
	for _, i := range idx {
		out = append(out, rows[i].Song)
	}
	return out
}

// selectedTrackFiles 按行序返回自建歌单已选曲目的 file_id；跳过 0。
func (s *Shell) selectedTrackFiles() []uint64 {
	idx := s.selectedRowIndices(len(s.detailTracks))
	out := make([]uint64, 0, len(idx))
	for _, i := range idx {
		if i < len(s.detailFiles) && s.detailFiles[i] != 0 {
			out = append(out, s.detailFiles[i])
		}
	}
	return out
}

// ---------------- 操作条 ----------------

// selectionToolbar 在多选模式下渲染批量操作条；不在多选或不在本页时不渲染。
// canRemove 只对自建歌单详情为 true（收藏歌单只读）。
func (s *Shell) selectionToolbar(c *ui.Context, t *ui.Theme, scope selectionScope, total int, canRemove bool) {
	if !s.selectionActiveFor(scope) {
		return
	}
	n := s.selectionCount()

	ui.Column(c).FillWidth().Gap(6).Children(func() {
		// 第一行：已选计数 + 全选/取消全选 + 退出；第二行动作按需换行，
		// 窄窗口下不会把整条操作条挤出版心。
		head := ui.Row(c).FillWidth().Gap(8).Padding(8, 10).Radius(ControlRadius).
			Background(t.Surface)
		head.Children(func() {
			ui.Text(c, fmt.Sprintf("已选 %d 首", n)).FontSize(BodySize).FontWeight(600)
			if s.selectedAll(total) {
				if pillButton(c, nil, "取消全选", t.SurfaceHover, t.Text).Clicked() {
					s.clearSelectedRows()
				}
			} else {
				if pillButton(c, nil, "全选", t.SurfaceHover, t.Text).Clicked() {
					s.selectAllRows(total)
				}
			}
			if s.sel.busy {
				ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			}
			ui.Box(c).Grow(1)
			if pillButton(c, nil, "退出多选", t.Accent, t.AccentText).Clicked() {
				s.exitSelection()
			}
		})
		if !s.sel.busy && n > 0 {
			ui.Row(c).FillWidth().Wrap().Gap(8).Padding(0, 10).Children(func() {
				if s.deps.SetFavoriteBatch != nil {
					if pillButton(c, nil, "收藏所选", t.SurfaceHover, t.Text).Clicked() {
						s.requestSelectionDialog(selectionDialogFavorite)
					}
					if pillButton(c, nil, "取消收藏", t.SurfaceHover, t.Text).Clicked() {
						s.requestSelectionDialog(selectionDialogUnfavorite)
					}
				}
				if s.deps.AddPlaylistTracks != nil {
					if pillButton(c, nil, "加入歌单", t.SurfaceHover, t.Text).Clicked() {
						s.requestSelectionDialog(selectionDialogAddToPlaylist)
					}
				}
				if canRemove && s.deps.RemovePlaylistTracks != nil {
					if pillButton(c, nil, "移出所选", t.Danger.Alpha(0.14), t.Danger).Clicked() {
						s.requestSelectionDialog(selectionDialogRemove)
					}
				}
				if pillButton(c, nil, "加入队列", t.SurfaceHover, t.Text).Clicked() {
					s.queueSelected()
				}
			})
		}
		if s.sel.err != "" {
			ui.Text(c, s.sel.err).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
		}
	})
}

// ---------------- 二次确认 / 歌单选择对话框 ----------------

func (s *Shell) requestSelectionDialog(d selectionDialog) {
	if !s.sel.active || s.sel.busy || s.selectionCount() == 0 {
		return
	}
	if s.loginOpen || s.libraryCreating || s.detailRenaming ||
		s.detailDeleteConfirm || s.importDialogOpen || s.librarySortMode {
		return
	}
	s.sel.dialog = d
	s.sel.err = ""
	if d == selectionDialogAddToPlaylist && s.deps.MyPlaylists != nil && len(s.playlists) == 0 {
		s.loadLibrary()
	}
	s.refresh()
}

func (s *Shell) cancelSelectionDialog() {
	s.sel.dialog = selectionDialogNone
	s.sel.targetPlaylist = 0
	s.refresh()
}

// selectionDialogs 渲染批量动作的二次确认/歌单选择弹窗（无激活时为空操作）。
func (s *Shell) selectionDialogs(c *ui.Context) {
	t := c.Theme()
	switch s.sel.dialog {
	case selectionDialogFavorite:
		s.playlistDialog(c, t, "收藏所选", func() { s.favoriteDialogBody(c, t, true) })
	case selectionDialogUnfavorite:
		s.playlistDialog(c, t, "取消收藏", func() { s.favoriteDialogBody(c, t, false) })
	case selectionDialogAddToPlaylist:
		s.playlistDialog(c, t, "加入歌单", func() { s.addToPlaylistDialogBody(c, t) })
	case selectionDialogRemove:
		s.playlistDialog(c, t, "移出所选", func() { s.removeDialogBody(c, t) })
	}
}

func (s *Shell) favoriteDialogBody(c *ui.Context, t *ui.Theme, liked bool) {
	action := "加入默认收藏歌单"
	if !liked {
		action = "从默认收藏歌单移出"
	}
	ui.Text(c, fmt.Sprintf("将把已选 %d 首%s。这会修改账号数据。", s.selectionCount(), action)).
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if s.sel.busy {
			ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		label := "确认收藏"
		if !liked {
			label = "确认取消收藏"
		}
		if primaryButton(c, label).Clicked() {
			s.confirmFavoriteBatch(liked)
		}
		if ui.Button(c, "取消").Clicked() {
			s.cancelSelectionDialog()
		}
	})
}

func (s *Shell) addToPlaylistDialogBody(c *ui.Context, t *ui.Theme) {
	ui.Text(c, fmt.Sprintf("把已选 %d 首加入一个自建歌单。这会修改账号数据。", s.selectionCount())).
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()

	var own []PlaylistRow
	for _, p := range s.playlists {
		if !p.Collected() && p.CloudListID != 0 {
			own = append(own, p)
		}
	}
	if s.deps.MyPlaylists == nil {
		ui.Text(c, "未接入歌单列表服务，暂时无法选择目标歌单。").TextColor(t.TextMuted).FontSize(CaptionSize)
	} else if len(own) == 0 && s.libraryState == stateLoading {
		ui.Text(c, "自建歌单加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
	} else if len(own) == 0 && s.libraryState == stateError {
		ui.Text(c, "歌单列表加载失败："+s.libraryErr+"。可稍后重试。").
			TextColor(t.Danger).FontSize(CaptionSize).Wrap()
	} else if len(own) == 0 {
		ui.Text(c, "还没有可加入的自建歌单：可以先去「我的歌单」新建一个。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	} else {
		ui.Scroll(c).FillWidth().Height(220).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for i := range own {
					p := own[i]
					selected := p.CloudListID == s.sel.targetPlaylist
					bg := ui.Transparent
					if selected {
						bg = selectedTone(t.Accent)
					}
					row := ui.Row(c).FillWidth().Gap(8).Padding(6, 8).
						Radius(ControlRadius).Background(bg).OnClick(func() {
						s.sel.targetPlaylist = p.CloudListID
						s.refresh()
					})
					row.Children(func() {
						if selected {
							ui.Icon(c, iconCheck).Size(14, 14).TextColor(t.Accent)
						}
						title := p.Title
						if title == "" {
							title = "未命名歌单"
						}
						ui.Text(c, title).Grow(1).MaxLines(1)
						ui.Text(c, fmt.Sprintf("%d 首", p.SongCount)).TextColor(t.TextMuted).FontSize(CaptionSize)
					})
				}
			})
		})
	}

	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if s.sel.busy {
			ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		title := s.playlistTitle(s.sel.targetPlaylist)
		label := "确认加入"
		if title != "" {
			label = "加入「" + shortLabel(title, 10) + "」"
		}
		if s.sel.targetPlaylist == 0 {
			ui.Text(c, "先选择一个目标歌单").TextColor(t.TextMuted).FontSize(CaptionSize)
		} else if primaryButton(c, label).Clicked() {
			s.confirmAddToPlaylistBatch()
		}
		if ui.Button(c, "取消").Clicked() {
			s.cancelSelectionDialog()
		}
	})
}

func (s *Shell) removeDialogBody(c *ui.Context, t *ui.Theme) {
	files := s.selectedTrackFiles()
	n := len(files)
	ui.Text(c, fmt.Sprintf("将把已选 %d 首从「%s」移出。这会修改账号数据。",
		n, s.detailRow.Title)).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	if n != s.selectionCount() {
		ui.Text(c, "其中部分曲目缺少 file_id，无法移出；本次只提交有 file_id 的曲目。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if s.sel.busy {
			ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if n == 0 {
			ui.Text(c, "所选曲目都缺少 file_id，无法移出。").
				TextColor(t.Danger).FontSize(CaptionSize)
		} else if primaryButton(c, "确认移出").Clicked() {
			s.confirmRemoveBatch()
		}
		if ui.Button(c, "取消").Clicked() {
			s.cancelSelectionDialog()
		}
	})
}

// playlistTitle 在已加载的歌单列表里按 cloud_list_id 找标题。
func (s *Shell) playlistTitle(cloudListID uint64) string {
	for _, p := range s.playlists {
		if p.CloudListID == cloudListID {
			return p.Title
		}
	}
	return ""
}

// ---------------- 批量执行 ----------------

// confirmFavoriteBatch 提交批量收藏/取消收藏。
func (s *Shell) confirmFavoriteBatch(liked bool) {
	if s.sel.busy || s.deps.SetFavoriteBatch == nil {
		return
	}
	songs := s.selectedSongs()
	if len(songs) == 0 {
		s.sel.dialog = selectionDialogNone
		s.sel.err = "没有已选歌曲"
		s.refresh()
		return
	}
	set := s.deps.SetFavoriteBatch
	action := "收藏"
	if !liked {
		action = "取消收藏"
	}
	s.sel.dialog = selectionDialogNone
	s.sel.busy = true
	s.sel.err = ""
	s.refresh()
	go func() {
		changed, err := set(context.Background(), songs, liked)
		s.update(func() { s.applySelectionWrite(action, len(songs), changed, err) })
	}()
}

// confirmAddToPlaylistBatch 提交换歌单加入。
func (s *Shell) confirmAddToPlaylistBatch() {
	if s.sel.busy || s.deps.AddPlaylistTracks == nil || s.sel.targetPlaylist == 0 {
		return
	}
	songs := s.selectedSongs()
	if len(songs) == 0 {
		s.sel.dialog = selectionDialogNone
		s.sel.err = "没有已选歌曲"
		s.refresh()
		return
	}
	id := s.sel.targetPlaylist
	title := s.playlistTitle(id)
	if title == "" {
		title = "目标歌单"
	}
	add := s.deps.AddPlaylistTracks
	s.sel.dialog = selectionDialogNone
	s.sel.busy = true
	s.sel.err = ""
	s.refresh()
	go func() {
		err := add(context.Background(), id, songs)
		s.update(func() { s.applySelectionWrite("加入「"+title+"」", len(songs), 0, err) })
	}()
}

// selectionRemoveChunk 与 playlist_tracks_del 的单次上限一致
// （api/playlist_tracks_del/op.go:69）。
const selectionRemoveChunk = 300

// confirmRemoveBatch 提交从自建歌单批量移出。
func (s *Shell) confirmRemoveBatch() {
	if s.sel.busy || s.deps.RemovePlaylistTracks == nil {
		return
	}
	files := s.selectedTrackFiles()
	if len(files) == 0 {
		s.sel.dialog = selectionDialogNone
		s.sel.err = "所选曲目缺少 file_id，无法移出"
		s.refresh()
		return
	}
	id := s.detailRow.CloudListID
	remove := s.deps.RemovePlaylistTracks
	s.sel.dialog = selectionDialogNone
	s.sel.busy = true
	s.sel.err = ""
	s.refresh()
	go func() {
		var err error
		// playlist_tracks_del 单次上限 300（api/playlist_tracks_del/op.go:69）；
		// 全选大歌单时按上限分批提交，任一失败即停并保留选择态。
		for start := 0; start < len(files); start += selectionRemoveChunk {
			end := min(start+selectionRemoveChunk, len(files))
			if err = remove(context.Background(), id, files[start:end]); err != nil {
				break
			}
		}
		s.update(func() { s.applyRemoveBatch(len(files), err) })
	}()
}

// applySelectionWrite 处理收藏/加入歌单的结果：成功给提示并退出多选；
// 失败保留选择态，操作条上显示可读原因，busy 一定复位。
func (s *Shell) applySelectionWrite(action string, count, changed int, err error) {
	s.sel.busy = false
	if err != nil {
		log.Printf("ui: %s失败: %v", action, err)
		s.sel.err = action + "失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	msg := fmt.Sprintf("已%s %d 首", action, count)
	if changed > 0 && changed != count {
		msg += fmt.Sprintf("（实际变更 %d 首）", changed)
	}
	s.notice = msg
	s.sel = shellSelection{}
	s.loadLibrary()
	// 在我喜爱的音乐页取消/加入收藏后，重新读取默认收藏歌单，保证列表同步。
	if s.page == pageFavorites {
		s.loadFavorites()
	}
	s.refresh()
}

func (s *Shell) applyRemoveBatch(count int, err error) {
	s.sel.busy = false
	if err != nil {
		log.Printf("ui: 批量移出失败: %v", err)
		s.sel.err = "移出失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	s.notice = fmt.Sprintf("已从歌单移出 %d 首", count)
	s.sel = shellSelection{}
	s.reloadPlaylistTracks()
	s.loadLibrary()
	s.refresh()
}

// queueSelected 把已选歌曲按行序追加到播放队列（本地操作，不改账号，无需确认）。
func (s *Shell) queueSelected() {
	songs := s.selectedSongs()
	if len(songs) == 0 {
		return
	}
	if s.queue != nil {
		s.queue.Append(songs...)
	}
	s.notice = fmt.Sprintf("已加入播放队列 %d 首", len(songs))
	s.sel = shellSelection{}
	s.refresh()
}
