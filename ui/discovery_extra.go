package ui

// 发现页补充区块：「为你推荐」（home_discover）、「风格推荐」
// （everyday_style_recommend）、「编辑精选」（top_ip）。
//
// 三个区块都是纯展示 + 点行播放 / 点卡进歌单详情，各自带请求代号与三态；
// 任一失败只影响自己，不影响其它区块（与 pages.go 的既有区块同一纪律）。
// 依赖方向不变：ui 只 import api/domain，不 import services。

import (
	"context"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/domain"
)

// homeRecommendPageSize 是一批「为你推荐」的条数。
// 对齐上游 DiscoveryService.cpp:406 的 discoverRecommendations(4)。
const homeRecommendPageSize uint32 = 4

// StyleTagGroupRow 是一个风格标签分组（服务端 tag_info 的一项）。
// 与 services.StyleGroup 同构，接线层负责映射。
type StyleTagGroupRow struct {
	Name string
	Tags []StyleTagRow
}

// StyleTagRow 是一个可选风格标签。Selected 是界面唯一的选择态真源：
// 服务端 default=1 只在首次加载时写入，之后保留用户自己的选择
// （上游 DiscoveryService.cpp:517-523 同一口径）。
type StyleTagRow struct {
	ID       string
	Name     string
	Selected bool
}

// StylePage 是一次风格推荐的结果：歌曲 + 可选标签分组。
type StylePage struct {
	Songs  []domain.SearchSong
	Groups []StyleTagGroupRow
}

// ---------------- 为你推荐（home_discover） ----------------

func (s *Shell) loadHomeRecommendations() {
	s.homeGen++
	gen := s.homeGen
	// 作废在途的「换一批」：整批刷新后旧批次的追加结果不应再拼进来。
	s.homeMoreGen++
	s.homeAppending = false
	s.homeNote = ""
	s.homeSeen = nil
	s.homeErr = ""
	if s.deps.HomeRecommendations == nil {
		s.homeState = stateUnavailable
		s.homeErr = "未接入为你推荐服务"
		return
	}
	s.homeState = stateLoading
	fetch := s.deps.HomeRecommendations
	go func() {
		songs, err := fetch(context.Background(), homeRecommendPageSize)
		s.update(func() { s.applyHomeRecommendations(gen, songs, err) })
	}()
}

func (s *Shell) applyHomeRecommendations(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.homeGen {
		return
	}
	if err != nil {
		log.Printf("ui: 为你推荐加载失败: %v", err)
		s.homeState = stateError
		s.homeErr = briefReason(err)
		return
	}
	seen := make(map[string]struct{}, len(songs))
	rows := uniqueSongRows(songs, seen)
	if len(rows) == 0 {
		// 上游把「成功但无行」当需要提示的空结果（DiscoveryService.cpp:565-570），
		// 这里按本页纪律用空态，文案由区块给出原因与下一步。
		s.homeState = stateEmpty
		s.homeRows = nil
		s.homeSeen = nil
		return
	}
	s.homeRows = rows
	s.homeSeen = seen
	s.homeState = stateLoaded
}

// appendHomeRecommendations 拉下一批并追加；按 Song ID 去重（与上游
// m_discoverKeys 一致：replace 清空、append 累积）。
func (s *Shell) appendHomeRecommendations() {
	if s.deps.HomeRecommendations == nil || s.homeState != stateLoaded || s.homeAppending {
		return
	}
	s.homeMoreGen++
	gen := s.homeMoreGen
	s.homeAppending = true
	s.homeNote = ""
	fetch := s.deps.HomeRecommendations
	go func() {
		songs, err := fetch(context.Background(), homeRecommendPageSize)
		s.update(func() { s.applyMoreHomeRecommendations(gen, songs, err) })
	}()
}

func (s *Shell) applyMoreHomeRecommendations(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.homeMoreGen {
		return
	}
	s.homeAppending = false
	if err != nil {
		log.Printf("ui: 为你推荐加载失败: %v", err)
		// 追加失败保留已有行，只给一行提示（与上游 append 失败清 loadingMore 一致）。
		s.homeNote = "换一批失败：" + briefReason(err) + "。稍后再试"
		return
	}
	if s.homeSeen == nil {
		s.homeSeen = make(map[string]struct{}, len(songs))
	}
	rows := uniqueSongRows(songs, s.homeSeen)
	if len(rows) == 0 {
		s.homeNote = "暂时没有新的推荐：稍后再换一批"
		return
	}
	s.homeRows = append(s.homeRows, rows...)
}

// uniqueSongRows 把一批歌曲映射成行，丢弃空 ID 与 seen 里已有的 ID，
// 并把新出现的 ID 写回 seen（调用方据此跨批次去重）。
func uniqueSongRows(songs []domain.SearchSong, seen map[string]struct{}) []SearchRow {
	kept := make([]domain.SearchSong, 0, len(songs))
	for _, song := range songs {
		id := strings.TrimSpace(song.ID)
		if id == "" {
			continue
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		kept = append(kept, song)
	}
	return mapRows(kept)
}

func (s *Shell) homeSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, "为你推荐").FontSize(SectionSize).Bold()
			ui.Spacer(c).Grow(1)
			// 换一批 = 追加一批（page_size=4），不是整批替换；加载中禁用防连点。
			label := "换一批"
			if s.homeAppending {
				label = "换一批中…"
			}
			batch := ui.Button(c, label)
			batch.Disabled(s.homeAppending || s.homeState != stateLoaded)
			if batch.Clicked() {
				s.appendHomeRecommendations()
			}
		})
		if msg, show := stateMessage(s.homeState, s.homeErr,
			"暂时没有推荐歌曲：可点「刷新」重试，或稍后再看"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		// 区块不在 ui.List 里：RowClicked 永不触发，整行用 OnClick（LESSON §五）。
		playingID := s.currentSongID()
		for i, row := range s.homeRows {
			idx := i
			ui.Row(c).FillWidth().Background(rowBackground(t, row.Song.ID == playingID)).
				Radius(ControlRadius).OnClick(func() {
				s.playRows(s.homeRows, idx)
			}).Children(func() {
				line := row.Title + "  ·  " + row.Artists
				if row.Duration != "" {
					line += "  ·  " + row.Duration
				}
				ui.Text(c, line).FillWidth().Padding(6, 8)
			})
		}
		if s.homeNote != "" {
			ui.Text(c, s.homeNote).TextColor(t.TextMuted).FontSize(CaptionSize)
		}
	})
}

// ---------------- 风格推荐（everyday_style_recommend） ----------------

func (s *Shell) loadStyleRecommendations(tagIDs []string) {
	s.styleGen++
	gen := s.styleGen
	s.styleErr = ""
	if s.deps.StyleRecommendations == nil {
		s.styleState = stateUnavailable
		s.styleErr = "未接入风格推荐服务"
		return
	}
	s.styleState = stateLoading
	fetch := s.deps.StyleRecommendations
	// 复制一份再进 goroutine：调用方（界面事件）之后可能继续改写切片。
	ids := append([]string(nil), tagIDs...)
	go func() {
		page, err := fetch(context.Background(), ids)
		s.update(func() { s.applyStyleRecommendations(gen, page, err) })
	}()
}

func (s *Shell) applyStyleRecommendations(gen uint64, page *StylePage, err error) {
	if gen != s.styleGen {
		return
	}
	if err != nil {
		log.Printf("ui: 风格推荐加载失败: %v", err)
		s.styleState = stateError
		s.styleErr = briefReason(err)
		return
	}
	if page != nil {
		s.mergeStyleTags(page.Groups)
	}
	if page == nil || len(page.Songs) == 0 {
		s.styleState = stateEmpty
		s.styleRows = nil
		return
	}
	s.styleRows = mapRows(page.Songs)
	s.styleState = stateLoaded
}

// mergeStyleTags 用服务端分组重建标签行。
//
// 首次加载用服务端的 default 标记建立选择（上游 DiscoveryService.cpp:517-523）；
// 之后保留用户自己的选择。服务端分组为空时保留旧分组（上游 `if (!groups.isEmpty())`
// 同一口径），避免一次空响应把筛选入口抹掉。
func (s *Shell) mergeStyleTags(groups []StyleTagGroupRow) {
	flat := 0
	for _, group := range groups {
		flat += len(group.Tags)
	}
	if flat == 0 {
		return
	}
	initial := len(s.styleGroups) == 0
	selected := make(map[string]struct{}, flat)
	for _, group := range s.styleGroups {
		for _, tag := range group.Tags {
			if tag.Selected {
				selected[tag.ID] = struct{}{}
			}
		}
	}
	out := make([]StyleTagGroupRow, 0, len(groups))
	for _, group := range groups {
		tags := make([]StyleTagRow, 0, len(group.Tags))
		for _, tag := range group.Tags {
			row := StyleTagRow{ID: tag.ID, Name: tag.Name}
			if initial {
				row.Selected = tag.Selected // 服务端 default 标记
			} else {
				_, row.Selected = selected[tag.ID]
			}
			tags = append(tags, row)
		}
		out = append(out, StyleTagGroupRow{Name: group.Name, Tags: tags})
	}
	s.styleGroups = out
}

// styleTagIDs 返回当前选择，按分组顺序（与上游 m_selectedTags 的实际追加顺序一致）。
func (s *Shell) styleTagIDs() []string {
	out := make([]string, 0, 4)
	for _, group := range s.styleGroups {
		for _, tag := range group.Tags {
			if tag.Selected {
				out = append(out, tag.ID)
			}
		}
	}
	return out
}

func (s *Shell) styleSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "风格推荐").FontSize(SectionSize).Bold()
		// 标签可多选：改动即按当前选择重拉（上游 toggleTag 语义）。
		// 即使歌曲区为空/出错，筛选行仍保留，便于换组合重试。
		changed := false
		for gi := range s.styleGroups {
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				if name := s.styleGroups[gi].Name; name != "" {
					ui.Text(c, name).TextColor(t.TextMuted).FontSize(CaptionSize)
				}
				for ti := range s.styleGroups[gi].Tags {
					tag := &s.styleGroups[gi].Tags[ti]
					label := tag.Name
					if label == "" {
						label = tag.ID
					}
					if ui.Toggle(c, &tag.Selected, label).Changed() {
						changed = true
					}
				}
			})
		}
		if changed {
			s.loadStyleRecommendations(s.styleTagIDs())
		}
		if msg, show := stateMessage(s.styleState, s.styleErr,
			"这个偏好组合暂时没有推荐：换个标签，或点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		playingID := s.currentSongID()
		for i, row := range s.styleRows {
			idx := i
			ui.Row(c).FillWidth().Background(rowBackground(t, row.Song.ID == playingID)).
				Radius(ControlRadius).OnClick(func() {
				s.playRows(s.styleRows, idx)
			}).Children(func() {
				line := row.Title + "  ·  " + row.Artists
				if row.Duration != "" {
					line += "  ·  " + row.Duration
				}
				ui.Text(c, line).FillWidth().Padding(6, 8)
			})
		}
	})
}

// ---------------- 编辑精选（top_ip） ----------------

func (s *Shell) loadEditorPlaylists() {
	s.editorGen++
	gen := s.editorGen
	s.editorErr = ""
	if s.deps.EditorPlaylists == nil {
		s.editorState = stateUnavailable
		s.editorErr = "未接入编辑精选服务"
		return
	}
	s.editorState = stateLoading
	fetch := s.deps.EditorPlaylists
	go func() {
		cards, err := fetch(context.Background())
		s.update(func() { s.applyEditorPlaylists(gen, cards, err) })
	}()
}

func (s *Shell) applyEditorPlaylists(gen uint64, cards []playlistcard.PlaylistCard, err error) {
	if gen != s.editorGen {
		return
	}
	if err != nil {
		log.Printf("ui: 编辑精选加载失败: %v", err)
		s.editorState = stateError
		s.editorErr = briefReason(err)
		return
	}
	if len(cards) == 0 {
		s.editorState = stateEmpty
		s.editorErr = ""
		return
	}
	s.editorCards = cards
	s.editorState = stateLoaded
	s.editorPick = -1
	s.editorGrid = ui.GridState{}
}

func (s *Shell) editorSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "编辑精选").FontSize(SectionSize).Bold()
		if msg, show := stateMessage(s.editorState, s.editorErr,
			"编辑精选为空：服务端没有返回歌单。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		s.editorGrid.Selected = &s.editorPick
		grid := ui.GridView(c, &s.editorGrid, len(s.editorCards), 150, 196, func(i int) {
			card := s.editorCards[i]
			ui.Column(c).FillWidth().Gap(4).Padding(6).Background(t.Surface).
				Radius(CardRadius).Children(func() {
				s.coverElem(c, card.CoverURL, 138, 138, MediaRadius)
				ui.Text(c, card.Title).Bold().MaxLines(1)
				meta := card.Creator
				if meta == "" {
					meta = "歌单"
				}
				ui.Text(c, meta).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
			})
		}).FillWidth().Height(420)
		// 与「推荐歌单」共用打开的路径：卡片 ID 走公开歌单两跳链。
		if grid.Changed() && s.editorPick >= 0 && s.editorPick < len(s.editorCards) {
			s.openTopPlaylist(s.editorCards[s.editorPick])
		}
	})
}
