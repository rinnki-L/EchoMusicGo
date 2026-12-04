package ui

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ---------------- 歌单详情 ----------------

// beginPlaylist 切到详情页并进入加载态，返回请求代号；测试直接调用它。
func (s *Shell) beginPlaylist(row PlaylistRow) uint64 {
	s.detailRow = row
	s.detailTracks = nil
	s.detailFiles = nil
	s.detailRevision = 0
	s.detailState = stateLoading
	s.detailErr = ""
	s.detailList = ui.ListState{}
	s.detailBusy = false
	s.detailRenaming = false
	s.detailRenameInput = ""
	s.detailDeleteConfirm = false
	s.sel = shellSelection{}
	s.detailGen++
	s.page = pagePlaylist
	return s.detailGen
}

func (s *Shell) openPlaylist(row PlaylistRow) {
	s.pushBack()
	gen := s.beginPlaylist(row)
	s.loadPlaylistTracks(gen, row)
}

// loadPlaylistTracks 选一条读取路径：自建歌单且有带 file_id 的读取依赖时走
// PlaylistTracksDetailed（写操作需要 file_id/revision），否则退回只读的
// PlaylistTracks（收藏歌单不提供写操作，详情页照旧只读展示）。
func (s *Shell) loadPlaylistTracks(gen uint64, row PlaylistRow) {
	if !row.Collected() && s.deps.PlaylistTracksDetailed != nil {
		load := s.deps.PlaylistTracksDetailed
		go func() {
			rows, rev, err := load(context.Background(), row.CloudListID)
			s.update(func() { s.applyPlaylistDetailed(gen, rows, rev, err) })
		}()
		return
	}
	if s.deps.PlaylistTracks == nil {
		s.applyPlaylist(gen, nil, fmt.Errorf("未接入歌单曲目服务"))
		return
	}
	tracks := s.deps.PlaylistTracks
	go func() {
		songs, err := tracks(context.Background(), row.CloudListID)
		s.update(func() { s.applyPlaylist(gen, songs, err) })
	}()
}

func (s *Shell) applyPlaylist(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.detailGen {
		return
	}
	s.detailFiles = nil
	if err != nil {
		log.Printf("ui: 歌单曲目加载失败: %v", err)
		s.detailState = stateError
		s.detailErr = briefReason(err)
		return
	}
	if len(songs) == 0 {
		s.detailState = stateEmpty
		s.detailErr = ""
		return
	}
	s.detailTracks = mapRows(songs)
	s.detailState = stateLoaded
	s.detailList = ui.ListState{}
}

// applyPlaylistDetailed 接收带 file_id/revision 的曲目读取结果。
func (s *Shell) applyPlaylistDetailed(gen uint64, rows []PlaylistTrackRow, revision uint64, err error) {
	if gen != s.detailGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌单曲目加载失败: %v", err)
		s.detailState = stateError
		s.detailErr = briefReason(err)
		return
	}
	s.detailRevision = revision
	if len(rows) == 0 {
		s.detailState = stateEmpty
		s.detailErr = ""
		s.detailTracks = nil
		s.detailFiles = nil
		return
	}
	tracks := make([]SearchRow, len(rows))
	files := make([]uint64, len(rows))
	for i, r := range rows {
		tracks[i] = r.Row
		files[i] = r.FileID
	}
	s.detailTracks = tracks
	s.detailFiles = files
	s.detailState = stateLoaded
	s.detailList = ui.ListState{}
}

// reloadPlaylistTracks 写操作成功后重新读取当前歌单曲目（新 revision / file_id，
// 排序或移出后的顺序与数量以服务端为准）。
func (s *Shell) reloadPlaylistTracks() {
	if s.page != pagePlaylist {
		return
	}
	s.detailGen++
	gen := s.detailGen
	s.detailState = stateLoading
	s.detailErr = ""
	s.detailTracks = nil
	s.detailFiles = nil
	s.detailList = ui.ListState{}
	s.sel = shellSelection{}
	s.loadPlaylistTracks(gen, s.detailRow)
}

func (s *Shell) playlistPage(c *ui.Context) {
	t := c.Theme()
	row := s.detailRow
	kind := "自建歌单"
	if row.Collected() {
		kind = "收藏歌单"
	}
	count := row.SongCount
	if s.detailState == stateLoaded {
		count = len(s.detailTracks)
	}

	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			if iconButton(c, iconBack, s.backLabel(), "返回上一页").Clicked() {
				s.goBack()
			}
		})
		title := row.Title
		if title == "" {
			title = "歌单"
		}
		meta := fmt.Sprintf("%d 首歌曲", count)
		if s.canManagePlaylist() && s.canEditTracks() && s.deps.SortPlaylistTracks != nil {
			meta += " · 按住曲目行可拖动排序"
		}
		s.detailPageHeader(c, t, row.CoverURL, kind, title, meta, func() {
			if s.detailState == stateLoaded && len(s.detailTracks) > 0 {
				if pillButton(c, iconPlay, "播放全部", t.Accent, t.AccentText).Clicked() {
					s.playRows(s.detailTracks, 0)
				}
				if pillButton(c, iconModeShuffle, "随机播放", t.SurfaceHover, t.Text).Clicked() {
					s.playRows(shuffleRows(s.detailTracks), 0)
				}
			}
			if s.detailState == stateLoaded && len(s.detailTracks) > 0 &&
				!s.detailBusy && !s.selectionActiveFor(selectionScopePlaylist) {
				if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
					s.beginSelection(selectionScopePlaylist)
				}
			}
			if s.canManagePlaylist() && !s.detailBusy {
				if s.deps.RenamePlaylist != nil {
					if iconButton(c, iconPencil, "重命名", "重命名歌单").Clicked() {
						s.beginRename()
					}
				}
				if s.deps.UploadPlaylistCover != nil && s.deps.PickImageFile != nil {
					if pillButton(c, nil, "更换封面", t.SurfaceHover, t.Text).Clicked() {
						s.beginUploadCover()
					}
				}
				if s.deps.DeletePlaylist != nil {
					if iconButton(c, iconTrash, "删除歌单", "删除歌单").Clicked() {
						s.requestDeletePlaylist()
					}
				}
			}
		})

		if s.detailState == stateLoading {
			s.selectionToolbar(c, t, selectionScopePlaylist, len(s.detailTracks),
				s.canManagePlaylist() && s.canEditTracks())
			cloudySkeletonRows(c, pageShimmer(c), 8)
			return
		}
		s.selectionToolbar(c, t, selectionScopePlaylist, len(s.detailTracks),
			s.canManagePlaylist() && s.canEditTracks())
		if s.detailState == stateLoaded {
			s.detailListTools(c, t, s.detailTracks)
		}

		empty := "这个歌单没有曲目：可以返回换一个歌单。"
		if row.Collected() {
			empty = "收藏歌单没有返回曲目：服务端对该类歌单只返回 0 首（已知行为）。请换一个自建歌单。"
		}
		if stateView(c, s.detailState, s.detailErr, empty, stateViewText{
			loading:     "曲目加载中…",
			errorMsg:    "曲目加载失败：" + s.detailErr + "。可返回后重进，或检查网络",
			unavailable: "未接入歌单曲目服务",
		}) {
			return
		}
		if s.canEditTracks() {
			s.editableTrackRows(c, t, &s.detailList, s.detailTracks, s.detailFiles)
			return
		}
		s.detailPlaylistTrackRows(c, t, &s.detailList, s.detailTracks)
	})
}

// canManagePlaylist 报告当前详情页是否可做歌单级写操作（改名/删除）：
// 只看是否收藏歌单，与曲目是否加载成功无关（空歌单也应能改名/删除）。
func (s *Shell) canManagePlaylist() bool {
	return !s.detailRow.Collected()
}

// canEditTracks 报告曲目行是否可做行级写操作（移出/上移下移）：
// 需要 file_id 与曲目数量对齐，且至少接入一个行级写依赖。
func (s *Shell) canEditTracks() bool {
	if !s.canManagePlaylist() {
		return false
	}
	if len(s.detailFiles) != len(s.detailTracks) || len(s.detailTracks) == 0 {
		return false
	}
	return s.deps.RemovePlaylistTracks != nil || s.deps.SortPlaylistTracks != nil
}

// editableTrackRows 渲染可写歌单的曲目行：非多选时整行点击播放、右侧
// 「上移/下移/移出」，并支持按住行拖动排序（松手后提交整份顺序）；多选时
// 行首显示勾选框，点行切换选中，行级按钮让位给批量操作条。
// 与 trackRows 共用播放路径（s.playRows）；写操作期间禁用按钮并显示「处理中…」。
func (s *Shell) editableTrackRows(c *ui.Context, t *ui.Theme, list *ui.ListState, rows []SearchRow, files []uint64) {
	playingID := s.currentSongID()
	selecting := s.selectionActiveFor(selectionScopePlaylist)
	if !selecting {
		s.prepareDetailReorder(list, files)
	} else {
		list.Reorder = nil
		list.Key = nil
	}
	wide := s.homeContentWidth(c) > 820
	ui.List(c, list, len(rows), func(i int) {
		row := rows[i]
		idx := i
		selected := selecting && s.isSelected(idx)
		s.detailTrackRow(c, t, row, idx, detailRowOpts{
			playing:   row.Song.ID == playingID,
			selecting: selecting,
			selected:  selected,
			onToggle:  func() { s.toggleSelection(idx, len(rows)) },
			onPlay:    func() { s.playRows(rows, idx) },
			album:     wide,
			actions: func(c *ui.Context) {
				if s.detailBusy {
					ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
					return
				}
				ui.Box(c).Width(110).Children(func() {
					if s.deps.SortPlaylistTracks != nil {
						if i > 0 {
							if iconButton(c, iconArrowUp, "上移", "上移一首").Clicked() {
								s.moveTrack(idx, -1)
							}
						}
						if i < len(rows)-1 {
							if iconButton(c, iconArrowDown, "下移", "下移一首").Clicked() {
								s.moveTrack(idx, 1)
							}
						}
					}
					if s.deps.RemovePlaylistTracks != nil && files[idx] != 0 {
						if iconButton(c, iconMinus, "移出", "从歌单移出").Clicked() {
							s.removeTrack(idx)
						}
					}
				})
			},
		})
	}).Grow(1)
}

// detailPlaylistTrackRows 是歌单详情/收藏歌单的只读曲目列表：与可写列表
// 共用 Cloudy 行，多选时行首换成勾选框、点行切换选中而不是播放。
func (s *Shell) detailPlaylistTrackRows(c *ui.Context, t *ui.Theme, list *ui.ListState, rows []SearchRow) {
	playingID := s.currentSongID()
	selecting := s.selectionActiveFor(selectionScopePlaylist)
	wide := s.homeContentWidth(c) > 820
	ui.List(c, list, len(rows), func(i int) {
		row := rows[i]
		idx := i
		s.detailTrackRow(c, t, row, idx, detailRowOpts{
			playing:   row.Song.ID == playingID,
			selecting: selecting,
			selected:  selecting && s.isSelected(idx),
			onToggle:  func() { s.toggleSelection(idx, len(rows)) },
			onPlay:    func() { s.playRows(rows, idx) },
			album:     wide,
		})
	}).Grow(1)
}

// prepareDetailReorder 给自建歌单列表挂上 ListState.Reorder：MyGo 在滚动
// 列表内部处理按住行拖动、边缘滚动与插入位置，松手时回调一次。多选/写操作
// 进行中不挂，避免拖拽与选择冲突。
func (s *Shell) prepareDetailReorder(list *ui.ListState, files []uint64) {
	list.Reorder = nil
	if len(files) == 0 {
		list.Key = nil
		return
	}
	snapshot := append([]uint64(nil), files...)
	list.Key = func(i int) any {
		if i >= 0 && i < len(snapshot) {
			return snapshot[i]
		}
		return i
	}
	if s.deps.SortPlaylistTracks == nil || s.detailBusy {
		return
	}
	list.Reorder = func(rows []int, to int) {
		s.reorderDetailTracks(rows, to)
	}
}

// reorderDetailTracks 把拖动的行移到 to 之前，按新顺序提交一次 SortPlaylistTracks。
func (s *Shell) reorderDetailTracks(rows []int, to int) {
	if s.detailBusy || !s.canEditTracks() || s.sel.active {
		return
	}
	next := reorderTrackFiles(s.detailFiles, rows, to)
	if sameUint64s(next, s.detailFiles) {
		return // 落回原位，不提交无意义的写请求
	}
	s.sortTracks(next)
}

// reorderTrackFiles 返回把 rows 移到 to 之前后的 file_id 顺序；行下标非法
// 或重复时忽略对应项。to 是「插到第 to 行之前」，等于列表长度表示末尾。
func reorderTrackFiles(files []uint64, rows []int, to int) []uint64 {
	if len(files) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(rows))
	moving := make([]int, 0, len(rows))
	for _, r := range rows {
		if r < 0 || r >= len(files) {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		moving = append(moving, r)
	}
	if len(moving) == 0 {
		return append([]uint64(nil), files...)
	}
	for i := 1; i < len(moving); i++ {
		for j := i; j > 0 && moving[j] < moving[j-1]; j-- {
			moving[j], moving[j-1] = moving[j-1], moving[j]
		}
	}
	if to < 0 {
		to = 0
	}
	if to > len(files) {
		to = len(files)
	}
	insert := to
	for _, r := range moving {
		if r < to {
			insert--
		}
	}
	rest := make([]uint64, 0, len(files)-len(moving))
	for i, f := range files {
		if _, ok := seen[i]; ok {
			continue
		}
		rest = append(rest, f)
	}
	if insert < 0 {
		insert = 0
	}
	if insert > len(rest) {
		insert = len(rest)
	}
	out := make([]uint64, 0, len(files))
	out = append(out, rest[:insert]...)
	for _, r := range moving {
		out = append(out, files[r])
	}
	out = append(out, rest[insert:]...)
	return out
}

// sameUint64s 报告两个 file_id 序列是否完全相同。
func sameUint64s(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---------------- 歌单写操作（改名 / 删除 / 移出 / 排序）----------------

// beginRename 打开重命名输入，预填当前标题。
func (s *Shell) beginRename() {
	if !s.canManagePlaylist() || s.deps.RenamePlaylist == nil || s.detailBusy {
		return
	}
	s.detailRenaming = true
	s.detailRenameInput = s.detailRow.Title
	s.detailDeleteConfirm = false
	s.refresh()
}

// cancelRename 取消重命名。
func (s *Shell) cancelRename() {
	s.detailRenaming = false
	s.refresh()
}

// requestDeletePlaylist 进入删除二次确认（不直接删除）。
func (s *Shell) requestDeletePlaylist() {
	if !s.canManagePlaylist() || s.deps.DeletePlaylist == nil || s.detailBusy {
		return
	}
	s.detailDeleteConfirm = true
	s.detailRenaming = false
	s.refresh()
}

// cancelDeletePlaylist 取消删除。
func (s *Shell) cancelDeletePlaylist() {
	s.detailDeleteConfirm = false
	s.refresh()
}

// submitRename 校验标题并异步提交改名。成功后更新标题并刷新歌单列表。
func (s *Shell) submitRename() {
	if s.detailBusy {
		return
	}
	title := strings.TrimSpace(s.detailRenameInput)
	if title == "" {
		s.notice = "歌单标题不能为空"
		s.refresh()
		return
	}
	if s.deps.RenamePlaylist == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	cloudListID := s.detailRow.CloudListID
	revision := s.detailRevision
	if revision == 0 {
		revision = s.detailRow.Revision
	}
	sortIndex := s.detailRow.SortIndex
	rename := s.deps.RenamePlaylist
	s.detailRenaming = false
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := rename(context.Background(), cloudListID, title, revision, sortIndex)
		s.update(func() { s.applyRename(cloudListID, title, err) })
	}()
}

func (s *Shell) applyRename(cloudListID uint64, title string, err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: 重命名歌单失败: %v", err)
		s.notice = "重命名失败：" + briefReason(err)
		s.refresh()
		return
	}
	if s.detailRow.CloudListID == cloudListID {
		s.detailRow.Title = title
	}
	s.notice = "已重命名为「" + title + "」"
	s.loadLibrary()
	s.refresh()
}

// beginUploadCover 选文件→上传→更新封面一步走完。文件选择走系统对话框，
// 必须在后台 goroutine 里调用（Dialog.Open 会 postMain 再回传结果），避免阻塞 UI 主线程。
func (s *Shell) beginUploadCover() {
	if !s.canManagePlaylist() || s.detailBusy ||
		s.deps.UploadPlaylistCover == nil || s.deps.PickImageFile == nil {
		return
	}
	cloudListID := s.detailRow.CloudListID
	revision := s.detailRevision
	if revision == 0 {
		revision = s.detailRow.Revision
	}
	sortIndex := s.detailRow.SortIndex
	pick := s.deps.PickImageFile
	upload := s.deps.UploadPlaylistCover
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		path, err := pick()
		if err != nil {
			s.update(func() { s.applyUploadCover("", false, err) })
			return
		}
		if strings.TrimSpace(path) == "" {
			s.update(func() { s.applyUploadCover("", true, nil) }) // 用户取消
			return
		}
		url, err := upload(context.Background(), cloudListID, revision, sortIndex, path)
		s.update(func() { s.applyUploadCover(url, false, err) })
	}()
}

func (s *Shell) applyUploadCover(newURL string, canceled bool, err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: 上传歌单封面失败: %v", err)
		s.notice = "上传封面失败：" + briefReason(err)
		s.refresh()
		return
	}
	if canceled {
		s.refresh()
		return
	}
	if newURL != "" {
		s.detailRow.CoverURL = newURL
	}
	s.notice = "封面已更新"
	s.loadLibrary()
	s.refresh()
}

// confirmDeletePlaylist 二次确认后异步删除；成功后返回「我的歌单」并刷新。
func (s *Shell) confirmDeletePlaylist() {
	if s.detailBusy {
		return
	}
	if s.deps.DeletePlaylist == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	cloudListID := s.detailRow.CloudListID
	del := s.deps.DeletePlaylist
	s.detailDeleteConfirm = false
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := del(context.Background(), cloudListID)
		s.update(func() { s.applyDeletePlaylist(err) })
	}()
}

func (s *Shell) applyDeletePlaylist(err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: 删除歌单失败: %v", err)
		s.notice = "删除歌单失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.navigate(pageLibrary)
	s.notice = "已删除歌单"
	s.loadLibrary()
	s.refresh()
}

// removeTrack 移出第 idx 首（file_id 来自 PlaylistTracksDetailed）。
func (s *Shell) removeTrack(idx int) {
	if s.detailBusy {
		return
	}
	if idx < 0 || idx >= len(s.detailFiles) || idx >= len(s.detailTracks) {
		return
	}
	if s.deps.RemovePlaylistTracks == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	fileID := s.detailFiles[idx]
	title := s.detailTracks[idx].Title
	cloudListID := s.detailRow.CloudListID
	remove := s.deps.RemovePlaylistTracks
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := remove(context.Background(), cloudListID, []uint64{fileID})
		s.update(func() { s.applyTrackWrite(cloudListID, "移出《"+title+"》", err) })
	}()
}

// moveTrack 把第 idx 首上移(delta=-1)/下移(delta=+1)一格，然后按新顺序提交排序。
func (s *Shell) moveTrack(idx, delta int) {
	if s.detailBusy {
		return
	}
	j := idx + delta
	if idx < 0 || idx >= len(s.detailFiles) || j < 0 || j >= len(s.detailFiles) {
		return
	}
	if s.deps.SortPlaylistTracks == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	files := append([]uint64(nil), s.detailFiles...)
	files[idx], files[j] = files[j], files[idx]
	s.sortTracks(files)
}

// sortTracks 按 files 的给定顺序提交一次完整排序（position 由下标决定）。
func (s *Shell) sortTracks(files []uint64) {
	if s.deps.SortPlaylistTracks == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	cloudListID := s.detailRow.CloudListID
	revision := s.detailRevision
	if revision == 0 {
		revision = s.detailRow.Revision
	}
	sort := s.deps.SortPlaylistTracks
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := sort(context.Background(), cloudListID, revision, files)
		s.update(func() { s.applyTrackWrite(cloudListID, "调整曲序", err) })
	}()
}

// applyTrackWrite 处理行级写操作的结果：成功后重读曲目并刷新歌单列表；
// 失败给可读提示，绝不静默。detailBusy 一定复位，避免按钮永久卡死。
func (s *Shell) applyTrackWrite(cloudListID uint64, action string, err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: %s失败: %v", action, err)
		s.notice = action + "失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.notice = action + "成功"
	if s.page == pagePlaylist && s.detailRow.CloudListID == cloudListID {
		s.reloadPlaylistTracks()
	}
	s.loadLibrary()
	s.refresh()
}

// ---------------- 新建歌单 ----------------

// beginCreatePlaylist 打开「新建歌单」输入行。
func (s *Shell) beginCreatePlaylist() {
	if s.deps.CreatePlaylist == nil || s.libraryBusy {
		return
	}
	s.libraryCreating = true
	s.newPlaylistTitle = ""
	s.refresh()
}

// cancelCreatePlaylist 关闭创建输入行。
func (s *Shell) cancelCreatePlaylist() {
	s.libraryCreating = false
	s.newPlaylistTitle = ""
	s.refresh()
}

// submitCreatePlaylist 校验标题并异步创建；成功后刷新歌单列表并提示。
func (s *Shell) submitCreatePlaylist() {
	if s.libraryBusy {
		return
	}
	title := strings.TrimSpace(s.newPlaylistTitle)
	if title == "" {
		s.notice = "歌单标题不能为空"
		s.refresh()
		return
	}
	if s.deps.CreatePlaylist == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	create := s.deps.CreatePlaylist
	s.libraryBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		_, err := create(context.Background(), title, false)
		s.update(func() { s.applyCreatePlaylist(title, err) })
	}()
}

func (s *Shell) applyCreatePlaylist(title string, err error) {
	s.libraryBusy = false
	if err != nil {
		log.Printf("ui: 新建歌单失败: %v", err)
		s.notice = "新建歌单失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.libraryCreating = false
	s.newPlaylistTitle = ""
	s.notice = "已创建歌单「" + title + "」"
	s.loadLibrary()
	s.refresh()
}

// submitRename 校验标题并异步提交改名。成功后更新标题并刷新歌单列表。
