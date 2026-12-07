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
		s.searchStatus = "搜索失败：" + briefReason(err) + "。请检查网络后重试"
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
	s.searchStatus = fmt.Sprintf("找到 %d 首，点一行播放", len(s.results))
}

// applySearchPage 处理分页搜索的首屏结果（page 1）。
func (s *Shell) applySearchPage(gen uint64, songs []domain.SearchSong, hasMore bool, err error) {
	if gen != s.searchGen {
		return
	}
	if err != nil {
		log.Printf("ui: 搜索失败: %v", err)
		s.searchState = stateError
		s.searchStatus = "搜索失败：" + briefReason(err) + "。请检查网络后重试"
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
	s.searchStatus = fmt.Sprintf("找到 %d 首，点一行播放", len(s.results))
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
		s.searchStatus = "加载更多失败：" + briefReason(err) + "。可重试或换个关键词"
		return
	}
	s.results = append(s.results, mapRows(songs)...)
	s.searchPageNum = page
	s.searchHasMore = hasMore
	s.searchStatus = fmt.Sprintf("找到 %d 首，点一行播放", len(s.results))
}

func (s *Shell) searchPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		cloudyHeadingActions(c, "搜索", "搜索歌曲、歌手与专辑")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			placeholder := "输入歌名"
			// 服务端默认词兼作占位提示（搜什么会被推荐）；没有就退回通用文案。
			if strings.TrimSpace(s.searchDefaultMain) != "" {
				placeholder = s.searchDefaultMain
			}
			// Cloudy 的搜索框：圆角搜索字段 + 清除按钮，右侧胶囊执行搜索。
			field, input := searchInputField(c, &s.query, placeholder, "搜索关键词")
			field.Width(360)
			if input.Submitted() {
				if !s.chooseHighlighted() {
					s.doSearch()
				}
			}
			if primaryButton(c, "搜索歌曲").Clicked() {
				s.doSearch()
			}
			// 清除按钮：仅有输入时出现（对齐上游 SearchBox.qml 的「清除搜索」）。
			if strings.TrimSpace(s.query) != "" {
				if iconButton(c, iconClose, "清除", "清除搜索框").Clicked() {
					s.clearSearchQuery()
				}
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
		if s.searchState == stateLoaded && strings.TrimSpace(s.searchKeyword) != "" {
			// Cloudy 搜索结果头："关键词" 30/700 + 命中数（searchHeader）。
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Children(func() {
					cloudyHeading(c, "“"+s.searchKeyword+"”",
						fmt.Sprintf("搜索 · 找到 %d 首歌曲", len(s.results)))
				})
				if len(s.results) > 0 && !s.selectionActiveFor(selectionScopeSearch) {
					if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
						s.beginSelection(selectionScopeSearch)
					}
				}
			})
		}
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
		s.selectionToolbar(c, t, selectionScopeSearch, len(s.results), false)
		s.searchRows(c, t)
	})
}

// searchRows 渲染搜索结果：整行点击播放，行内的歌手名/专辑名单独可点，
// 分别进入歌手详情与专辑详情。其余曲目列表仍走 trackRows（整行一个标签）。
//
// 点击归属依赖 MyGo 的命中链（LESSON.md §五）：行容器只挂 RowClicked，
// 可点的名字用独立 Text + Clicked；点击可点名字时容器不再收到行点击，
// 所以「点名字进详情、点别处播放」不会同时触发。
func (s *Shell) searchRows(c *ui.Context, t *ui.Theme) {
	playingID := s.currentSongID()
	selecting := s.selectionActiveFor(selectionScopeSearch)
	s.entryList(c, &s.searchList, len(s.results), func(i int) {
		row := s.results[i]
		idx := i
		playing := row.Song.ID == playingID
		selected := selecting && s.isSelected(idx)
		body := ui.Row(c).FillWidth().Gap(2).Padding(6, 8).Radius(ControlRadius)
		bg := rowHoverBackground(t, playing && !selecting, body.Hovered())
		if selected {
			bg = selectedTone(t.Accent)
		}
		body = body.Background(body.AnimateColor("bg", bg, motionAnim(motionHover)))
		body.Children(func() {
			if selecting {
				selectionCheck(c, t, selected)
			}
			ui.Text(c, row.Title).MaxLines(1)
			ui.Text(c, "  ·  ").TextColor(t.TextMuted)
			s.searchArtistLinks(c, t, row)
			if row.Album != "" {
				ui.Text(c, "  ·  ").TextColor(t.TextMuted)
				s.searchAlbumLink(c, t, row)
			}
			if row.Duration != "" {
				ui.Text(c, "  ·  "+row.Duration).TextColor(t.TextMuted)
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
	// 分页：还有下一页时给 Cloudy 胶囊「加载更多」。
	if s.searchHasMore {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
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
	s.searchState = stateIdle
	s.searchStatus = "输入歌名，回车或点「搜索歌曲」开始"
	s.results = nil
	s.searchCommitted = false
	s.searchHasMore = false
	s.searchLoadingMore = false
}

// searchArtistLinks 渲染行内歌手名；有 ID 的可点，没有的保持纯文本。
func (s *Shell) searchArtistLinks(c *ui.Context, t *ui.Theme, row SearchRow) {
	artists := row.Song.Artists
	if len(artists) == 0 {
		ui.Text(c, "未知歌手").TextColor(t.TextMuted)
		return
	}
	for i, a := range artists {
		if i > 0 {
			ui.Text(c, "、").TextColor(t.TextMuted)
		}
		name := a.Name
		if name == "" {
			name = "未知歌手"
		}
		el := ui.Text(c, name)
		if a.ID != nil && *a.ID != 0 {
			el.TextColor(t.Accent)
			id := *a.ID
			if el.Clicked() {
				s.openArtist(id, name)
			}
		} else {
			el.TextColor(t.TextMuted)
		}
	}
}

// searchAlbumLink 渲染行内专辑名；AlbumID 可解析且非 0 时可点。
func (s *Shell) searchAlbumLink(c *ui.Context, t *ui.Theme, row SearchRow) {
	albumID, ok := parseAlbumID(row.Song.AlbumID)
	el := ui.Text(c, row.Album)
	if !ok {
		el.TextColor(t.TextMuted)
		return
	}
	el.TextColor(t.Accent)
	if el.Clicked() {
		s.openAlbum(albumID, row.Album)
	}
}
