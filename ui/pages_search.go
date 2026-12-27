package ui

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ---------------- 搜索 ----------------

// searchPageSize 是搜索结果每页条数（对齐上游默认分页；与服务层 SearchFunc 一致）。
const searchPageSize = 30

func (s *Shell) doSearch() {
	// 侧栏输入框的 Enter 由 shell_view 直接调到这里，没有机会像搜索页那样
	// 先 chooseHighlighted；统一在入口处读同一份键盘高亮。
	if !s.searchCommitted && s.suggestNav && s.chooseHighlighted() {
		return
	}
	keyword := strings.TrimSpace(s.query)
	if keyword == "" {
		s.searchGen++ // 作废在途搜索
		s.searchState = stateIdle
		s.searchStatus = "请输入歌名再搜索"
		s.results = nil
		s.searchCommitted = false
		s.searchHasMore = false
		return
	}
	gen := s.beginSearch(keyword)
	// 优先走分页搜索；旧的单页 Search 仅作回退（测试与未接线时）。
	if s.deps.SearchPage != nil {
		fetch := s.deps.SearchPage
		go func() {
			songs, hasMore, err := fetch(context.Background(), keyword, 1, searchPageSize)
			s.update(func() { s.applySearchPage(gen, songs, hasMore, err) })
		}()
		return
	}
	if s.deps.Search == nil {
		s.applySearch(gen, nil, fmt.Errorf("未接入搜索服务"))
		return
	}
	search := s.deps.Search
	go func() {
		songs, err := search(context.Background(), keyword)
		s.update(func() { s.applySearch(gen, songs, err) })
	}()
}

// beginSearch 立即进入加载态并返回请求代号；测试直接调用它。
func (s *Shell) beginSearch(keyword string) uint64 {
	s.searchGen++
	s.sel = shellSelection{}
	s.searchKeyword = keyword
	s.searchState = stateLoading
	s.searchStatus = "搜索中…"
	s.results = nil
	s.searchList = ui.ListState{}
	// 新搜索：清空分页，作废在途「加载更多」响应。
	s.searchPageNum = 0
	s.searchHasMore = false
	s.searchLoadingMore = false
	s.searchMoreGen++
	// 新搜索：作废并清空所有非歌曲页签，它们会按新关键词懒加载。
	s.resetSearchTabs()
	// 提交后收起联想区；同时作废在途联想，迟到的联想词不再显示。
	// suggestInput 一并对齐，避免下一帧把「刚提交的关键词」当成新输入重新防抖。
	s.searchCommitted = true
	s.suggestInput = keyword
	s.suggestGen++
	s.suggestPending = ""
	s.suggestWords = nil
	s.suggestState = stateIdle
	s.suggestClosed = false
	s.resetSuggestNav(true)
	return s.searchGen
}

func (s *Shell) applySearch(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.searchGen {
		return
	}
	if err != nil {
		log.Printf("ui: 搜索失败: %v", err)
		s.searchState = stateError
		s.searchStatus = "搜索失败：" + s.briefReason(err) + "。请检查网络后重试"
		return
	}
	// 搜索成功即写历史（空结果也算成功）：去重、最新在前、上限由 store 统一。
	s.recordSearch(s.searchKeyword)
	if len(songs) == 0 {
		s.searchState = stateEmpty
		s.searchStatus = fmt.Sprintf("没找到《%s》：换个关键词，或检查网络后重试", s.searchKeyword)
		return
	}
	s.results = mapRows(songs)
	s.searchPageNum = 1
	s.searchState = stateLoaded
	s.searchStatus = ""
}

// applySearchPage 处理分页搜索的首屏结果（page 1）。
func (s *Shell) applySearchPage(gen uint64, songs []domain.SearchSong, hasMore bool, err error) {
	if gen != s.searchGen {
		return
	}
	if err != nil {
		log.Printf("ui: 搜索失败: %v", err)
		s.searchState = stateError
		s.searchStatus = "搜索失败：" + s.briefReason(err) + "。请检查网络后重试"
		return
	}
	s.recordSearch(s.searchKeyword)
	if len(songs) == 0 {
		s.searchState = stateEmpty
		s.searchStatus = fmt.Sprintf("没找到《%s》：换个关键词，或检查网络后重试", s.searchKeyword)
		s.searchHasMore = false
		return
	}
	s.results = mapRows(songs)
	s.searchPageNum = 1
	s.searchHasMore = hasMore
	s.searchState = stateLoaded
	s.searchStatus = ""
}

// loadMoreSearch 追加下一页搜索结果（仅 SearchPage 接入时可用）。
func (s *Shell) loadMoreSearch() {
	if s.deps.SearchPage == nil || !s.searchHasMore || s.searchLoadingMore {
		return
	}
	s.searchLoadingMore = true
	s.searchMoreGen++
	gen := s.searchMoreGen
	keyword := s.searchKeyword
	nextPage := s.searchPageNum + 1
	fetch := s.deps.SearchPage
	go func() {
		songs, hasMore, err := fetch(context.Background(), keyword, nextPage, searchPageSize)
		s.update(func() { s.applyMoreSearch(gen, nextPage, songs, hasMore, err) })
	}()
}

// applyMoreSearch 把下一页结果追加到现有列表；过期响应（用户已改搜索）丢弃。
func (s *Shell) applyMoreSearch(gen uint64, page uint32, songs []domain.SearchSong, hasMore bool, err error) {
	if gen != s.searchMoreGen {
		return
	}
	s.searchLoadingMore = false
	if err != nil {
		log.Printf("ui: 加载更多搜索结果失败: %v", err)
		// 保留已加载结果，只在状态行给一句原因，不冲掉整页。
		s.searchStatus = "加载更多失败：" + s.briefReason(err) + "。可重试或换个关键词"
		return
	}
	s.results = append(s.results, mapRows(songs)...)
	s.searchPageNum = page
	s.searchHasMore = hasMore
	s.searchStatus = ""
}

func (s *Shell) searchPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		// 页标题只是页面身份（搜索）；结果数量只在下面的列表工具条出现一次，
		// 不再重复「搜索 · 找到 N 首」的大标题，也不把关键词做成引号大标题。
		cloudyHeadingActions(c, "搜索", "搜索歌曲、歌手与专辑")
		// 输入区按主界面规范重排：搜索字段（内嵌清除）+ 主胶囊执行搜索，
		// 不再把「搜索歌曲」和独立「×」排成一串。
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			placeholder := "输入歌名"
			// 服务端默认词兼作占位提示（搜什么会被推荐）；没有就退回通用文案。
			if strings.TrimSpace(s.searchDefaultMain) != "" {
				placeholder = s.searchDefaultMain
			}
			field, input := searchInputField(c, &s.query, placeholder, "搜索关键词", s.clearSearchQuery)
			field.Width(360)
			if input.Submitted() {
				if !s.chooseHighlighted() {
					s.doSearch()
				}
			}
			if primaryButton(c, "搜索歌曲").Clicked() {
				s.doSearch()
			}
			// 输入框已在上面写回 s.query：这里比对才能看到本帧的最新值。
			s.syncSuggestions(c)
			s.bindSearchKeyboard(input)
		})
		if s.searchStatus != "" {
			ui.Text(c, s.searchStatus).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		// 热搜 / 历史 / 联想三选一；三者都不碰曲目列表。
		s.searchTopBlocks(c, t)
		// item8：有声书搜索结果（独立于歌曲结果）。
		s.ensureAudiobookSearch()
		s.audiobookSearchSection(c, t)
		// 有搜索上下文（提交过，或已有加载/结果/空/错态）才显示结果区；
		// 纯 idle + 未提交时只留热搜/历史/联想。
		if !s.searchResultsActive() {
			return
		}
		// 结果页签只在真正提交过搜索后出现；未提交但已有结果（测试/历史回填）
		// 按歌曲列表渲染，保持既有布局。
		if !s.searchCommitted {
			s.searchSongsBody(c, t)
			return
		}
		s.searchTabsBar(c, t)
		if s.searchTab == searchTabSongs {
			s.searchSongsBody(c, t)
			return
		}
		s.ensureSearchTabLoaded()
		s.searchTabBody(c, t)
	})
}

// searchResultsActive 报告是否应显示结果页签与结果区：提交过搜索，或当前已有
// 加载/结果/空/错态（含测试直接塞入的 results）。纯 idle + 未提交时为 false。
func (s *Shell) searchResultsActive() bool {
	if s.searchCommitted {
		return true
	}
	switch s.searchState {
	case stateLoading, stateLoaded, stateEmpty, stateError:
		return true
	}
	return false
}

// searchSongsBody 渲染「歌曲」页签：加载骨架 / 空态 / 列表工具行 / 曲目行。
// 与其它页签独立：它只读 searchState/results，不碰各 kind 页签的状态。
func (s *Shell) searchSongsBody(c *ui.Context, t *ui.Theme) {
	if s.searchState == stateLoading {
		// 加载中给 Cloudy 扫光骨架占位，避免结果区一片空白。
		cloudySkeletonRows(c, pageShimmer(c), 6)
		return
	}
	if s.searchState != stateLoaded {
		return
	}
	if len(s.results) == 0 {
		cloudyEmpty(c, "没有找到相关结果")
		return
	}
	// 列表工具区：唯一一处「找到 N 首 · 关键词」，多选按钮也归到这里，
	// 不再悬在标题右上角。多选进行中由批量操作条接管这一行。
	if s.selectionActiveFor(selectionScopeSearch) {
		s.selectionToolbar(c, t, selectionScopeSearch, len(s.results), false)
	} else {
		s.searchListHeader(c, t)
	}
	s.searchRows(c, t)
}

// searchListHeader 是搜索结果列表上方的工具行：左侧命中数与关键词，
// 右侧「多选」入口，和专辑/歌单页的列表工具行同一套排版。
func (s *Shell) searchListHeader(c *ui.Context, t *ui.Theme) {
	line := fmt.Sprintf("找到 %d 首", len(s.results))
	if kw := strings.TrimSpace(s.searchKeyword); kw != "" {
		line += " · “" + kw + "”"
	}
	ui.Row(c).FillWidth().MinHeight(28).Margin(0, 12, 6, 12).Gap(12).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, line).FontSize(12.5).TextColor(t.TextMuted).SingleLine()
		if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
			s.beginSelection(selectionScopeSearch)
		}
	})
}

// searchRows 渲染搜索结果，行样式与专辑/歌单/最近播放共用同一套 Cloudy 曲目行
// （54 高、38 封面、标题 600、余下次要色、hover/选中/多选勾选）。与旧搜索页不同
// 的地方只有两处，均为搜索特有：标题里只把命中子串染强调色；歌手/专辑名仍可点
// （次要色），分别进歌手/专辑详情。
//
// 点击归属依赖 MyGo 的命中链（LESSON.md §五）：行容器只挂 RowClicked，
// 可点的名字用独立 Text + Clicked；点击可点名字时容器不再收到行点击，
// 所以「点名字进详情、点别处播放」不会同时触发。
func (s *Shell) searchRows(c *ui.Context, t *ui.Theme) {
	playingID := s.currentSongID()
	selecting := s.selectionActiveFor(selectionScopeSearch)
	keyword := strings.TrimSpace(s.searchKeyword)
	s.entryList(c, &s.searchList, len(s.results), func(i int) {
		row := s.results[i]
		idx := i
		playing := row.Song.ID == playingID
		selected := selecting && s.isSelected(idx)
		body := ui.Row(c).FillWidth().Height(54).Gap(12).Padding(0, 12).
			Radius(CardRadius).AlignItems(ui.Center)
		bg := rowHoverBackground(t, playing && !selecting, body.Hovered())
		if selected {
			bg = selectedTone(t.Accent)
		}
		body = body.Background(body.AnimateColor("bg", bg, motionAnim(motionHover)))
		body.Children(func() {
			if selecting {
				selectionCheck(c, t, selected)
			}
			s.coverElem(c, row.Song.CoverURL, 38, 38, CoverMedia)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				titleColor := t.Text
				if playing {
					titleColor = t.Accent
				}
				// 高亮只作用于标题里的命中子串；无关键词或无命中时整段正文色。
				ui.RichText(c, highlightSpans(row.Title, keyword, titleColor, t.Accent)...).
					FontSize(BodySize).MaxLines(1).MinWidth(0)
				s.searchMetaLine(c, t, row)
			})
			if row.Duration != "" {
				ui.Text(c, row.Duration).FontSize(12.5).FontFeatures("tnum").
					TextColor(t.TextMuted).Width(44).TextAlign(ui.End)
			}
		})
		if body.RowClicked() {
			if selecting {
				s.toggleSelection(idx, len(s.results))
			} else {
				s.playRows(s.results, idx)
			}
		}
	}).Grow(1)
	// 分页：还有下一页时给 Cloudy 胶囊「加载更多」，与列表左缘对齐，不再孤立漂浮。
	if s.searchHasMore {
		ui.Row(c).FillWidth().Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			label := "加载更多"
			if s.searchLoadingMore {
				label = "加载中…"
			}
			if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
				s.loadMoreSearch()
			}
		})
	}
}

// searchMetaLine 是曲目行第二行：歌手·专辑，均为次要色；有 ID 的名字可点。
// 名字不再染强调红，强调色只留给标题里的命中片段。
func (s *Shell) searchMetaLine(c *ui.Context, t *ui.Theme, row SearchRow) {
	ui.Row(c).Gap(2).AlignItems(ui.Center).MinWidth(0).Children(func() {
		artists := row.Song.Artists
		if len(artists) == 0 {
			ui.Text(c, "未知歌手").FontSize(12.5).TextColor(t.TextMuted).SingleLine()
		} else {
			for i, a := range artists {
				if i > 0 {
					ui.Text(c, "、").FontSize(12.5).TextColor(t.TextMuted)
				}
				name := a.Name
				if name == "" {
					name = "未知歌手"
				}
				el := ui.Text(c, name).FontSize(12.5).TextColor(t.TextMuted).SingleLine()
				if a.ID != nil && *a.ID != 0 {
					id := *a.ID
					if el.Clicked() {
						s.openArtist(id, name)
					}
				}
			}
		}
		if row.Album != "" {
			ui.Text(c, "  ·  ").FontSize(12.5).TextColor(t.TextMuted)
			el := ui.Text(c, row.Album).FontSize(12.5).TextColor(t.TextMuted).SingleLine()
			if albumID, ok := parseAlbumID(row.Song.AlbumID); ok {
				if el.Clicked() {
					s.openAlbum(albumID, row.Album)
				}
			}
		}
	})
}

// highlightSpans 把 text 按 keyword（不区分大小写）切成若干 span：命中片段用
// accent 色，其余用 base 色。keyword 为空或无命中时返回整段 base，保证强调色
// 只落在真正的匹配子串上。
func highlightSpans(text, keyword string, base, accent ui.Color) []ui.Span {
	baseSpan := ui.Span{Text: text, Weight: 600, Color: base}
	if keyword == "" || text == "" {
		return []ui.Span{baseSpan}
	}
	lowText := strings.ToLower(text)
	lowKey := strings.ToLower(keyword)
	var spans []ui.Span
	start := 0
	for start < len(text) {
		idx := strings.Index(lowText[start:], lowKey)
		if idx < 0 {
			break
		}
		m := start + idx
		if m > start {
			spans = append(spans, ui.Span{Text: text[start:m], Weight: 600, Color: base})
		}
		end := m + len(keyword)
		spans = append(spans, ui.Span{Text: text[m:end], Weight: 600, Color: accent})
		start = end
	}
	if start < len(text) {
		spans = append(spans, ui.Span{Text: text[start:], Weight: 600, Color: base})
	}
	if len(spans) == 0 {
		return []ui.Span{baseSpan}
	}
	return spans
}

// clearSearchQuery 清空搜索框并复位搜索/联想状态（清除按钮）。
func (s *Shell) clearSearchQuery() {
	s.query = ""
	s.suggestInput = ""
	s.suggestPending = ""
	s.suggestGen++
	s.suggestWords = nil
	s.suggestState = stateIdle
	s.suggestErr = ""
	s.suggestClosed = false
	s.resetSuggestNav(true)
	s.searchGen++
	s.searchMoreGen++
	s.resetSearchTabs()
	s.searchTab = searchTabSongs
	s.searchState = stateIdle
	s.searchStatus = "输入歌名，回车或点「搜索歌曲」开始"
	s.results = nil
	s.searchCommitted = false
	s.searchHasMore = false
	s.searchLoadingMore = false
}
