package ui

// 歌词来源弹层「选择歌词」：对齐上游 LyricSourceDialog 的交互——列出 search_lyric
// 的全部候选（标题/歌手/来源/逐字·纯文本标签/时长差），点选即时预览，应用后
// 覆盖当前歌词并记住这首歌的选择；「重新匹配」重拉候选，「恢复智能推荐」清掉
// 记忆的选择。弹层底部还带「歌词偏移」微调（±0.5s / 重置），落盘到 SQLite。
//
// 依赖全部经 ShellDeps 注入：LyricCandidates / FetchLyricCandidate /
// SaveLyricChoice / ClearLyricChoice / SaveLyricOffset。缺任一即显示未接入。

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// 歌词偏移 ±1 小时（与 store 层一致，ui 不 import store 故本地再声明一次）。
const (
	lyricOffsetMinMS int64 = -60 * 60 * 1000
	lyricOffsetMaxMS int64 = 60 * 60 * 1000
)

func clampLyricOffsetMS(ms int64) int64 {
	if ms < lyricOffsetMinMS {
		return lyricOffsetMinMS
	}
	if ms > lyricOffsetMaxMS {
		return lyricOffsetMaxMS
	}
	return ms
}

// openLyricSource 打开「选择歌词」弹层；没在播放时只提示下一步。
func (s *Shell) openLyricSource() {
	if !s.hasPlaying || s.nowPlaying.ID == "" {
		s.notice = "先播放一首歌，再选择歌词来源"
		return
	}
	s.lyricSourceOpen = true
	s.loadLyricCandidates()
	s.refresh()
}

// closeLyricSource 关闭弹层。
func (s *Shell) closeLyricSource() {
	if s.lyricSourceOpen {
		s.lyricSourceOpen = false
		s.refresh()
	}
}

// loadLyricCandidates 拉当前曲目的全部候选（每次打开/重新匹配都重新请求）。
func (s *Shell) loadLyricCandidates() {
	fetch := s.deps.LyricCandidates
	song := s.nowPlaying
	s.lyricCandGen++
	gen := s.lyricCandGen
	s.lyricCands = nil
	s.lyricSel = -1
	s.lyricPreview = nil
	s.lyricPreviewState = stateIdle
	s.lyricPreviewErr = ""
	if fetch == nil {
		s.lyricCandState = stateUnavailable
		s.lyricCandErr = "未接入歌词候选服务"
		return
	}
	s.lyricCandState = stateLoading
	s.lyricCandErr = ""
	s.refresh()
	go func() {
		cands, err := fetch(context.Background(), song)
		s.update(func() { s.applyLyricCandidates(gen, song, cands, err) })
	}()
}

func (s *Shell) applyLyricCandidates(gen uint64, song domain.SearchSong, cands []LyricCandidate, err error) {
	if gen != s.lyricCandGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌词候选加载失败: %v", err)
		s.lyricCandState = stateError
		s.lyricCandErr = "歌词候选加载失败：" + briefReason(err)
		return
	}
	s.lyricCands = cands
	if len(cands) == 0 {
		s.lyricCandState = stateEmpty
		return
	}
	s.lyricCandState = stateLoaded
	pick := s.preferredCandidate(song.ID, cands)
	s.lyricSel = pick
	s.loadLyricPreview(pick)
}

// preferredCandidate 返回记住的候选下标；没有或不匹配时退回 0。
func (s *Shell) preferredCandidate(songID string, cands []LyricCandidate) int {
	if s.deps.LoadLyricChoice == nil {
		return 0
	}
	sid, ak, ok, err := s.deps.LoadLyricChoice(songID)
	if err != nil || !ok {
		return 0
	}
	for i, c := range cands {
		if c.SourceID == sid && (ak == "" || c.AccessKey == ak) {
			return i
		}
	}
	return 0
}

// selectLyricIndex 选中某条候选并加载预览。
func (s *Shell) selectLyricIndex(i int) {
	if i < 0 || i >= len(s.lyricCands) {
		return
	}
	s.lyricSel = i
	s.loadLyricPreview(i)
	s.refresh()
}

// loadLyricPreview 下载并解码选中候选，用于即时预览。
func (s *Shell) loadLyricPreview(i int) {
	fetch := s.deps.FetchLyricCandidate
	song := s.nowPlaying
	s.lyricPreviewGen++
	gen := s.lyricPreviewGen
	s.lyricPreview = nil
	s.lyricPreviewErr = ""
	if i < 0 || i >= len(s.lyricCands) {
		s.lyricPreviewState = stateIdle
		return
	}
	if fetch == nil {
		s.lyricPreviewState = stateUnavailable
		s.lyricPreviewErr = "未接入歌词候选下载"
		return
	}
	cand := s.lyricCands[i]
	s.lyricPreviewState = stateLoading
	s.refresh()
	go func() {
		doc, err := fetch(context.Background(), song, cand)
		s.update(func() { s.applyLyricPreview(gen, doc, err) })
	}()
}

func (s *Shell) applyLyricPreview(gen uint64, doc *LyricDoc, err error) {
	if gen != s.lyricPreviewGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌词预览失败: %v", err)
		s.lyricPreviewState = stateError
		s.lyricPreviewErr = briefReason(err)
		return
	}
	if doc == nil || len(doc.Lines) == 0 {
		s.lyricPreviewState = stateEmpty
		return
	}
	s.lyricPreview = doc
	s.lyricPreviewState = stateLoaded
}

// applySelectedLyric 应用当前预览的候选：覆盖 lyricDoc、记住选择、关闭弹层。
func (s *Shell) applySelectedLyric() {
	if s.lyricSel < 0 || s.lyricSel >= len(s.lyricCands) {
		return
	}
	if s.lyricPreviewState != stateLoaded || s.lyricPreview == nil {
		return
	}
	cand := s.lyricCands[s.lyricSel]
	doc := s.lyricPreview
	s.lyricSourceBusy = true
	s.setRawLyrics(s.nowPlaying.ID, doc)
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.lyricSourceOpen = false
	s.lyricSourceBusy = false
	if save := s.deps.SaveLyricChoice; save != nil {
		if err := save(s.nowPlaying.ID, cand.SourceID, cand.AccessKey); err != nil {
			log.Printf("ui: 保存歌词选择失败: %v", err)
		}
	}
	s.notice = "已应用歌词来源：" + candidateLabel(cand)
	s.refresh()
}

// restoreAutoLyric 清除记忆的选择（恢复智能推荐）并重新按默认候选加载。
func (s *Shell) restoreAutoLyric() {
	if s.deps.ClearLyricChoice != nil {
		if err := s.deps.ClearLyricChoice(s.nowPlaying.ID); err != nil {
			log.Printf("ui: 清除歌词选择失败: %v", err)
		}
	}
	// 按默认路径重新加载（deps.Lyrics 会读不到记忆的选择，退回第一条）。
	s.lyricsSongID = "" // 允许 ensureLyrics 重新加载
	s.loadLyrics(s.nowPlaying)
	s.notice = "已恢复智能推荐"
	s.refresh()
}

// adjustLyricOffset 调整当前曲目的歌词偏移（毫秒）并落盘；同时重建显示文档。
func (s *Shell) adjustLyricOffset(deltaMS int64) {
	if !s.hasPlaying || s.nowPlaying.ID == "" {
		return
	}
	s.lyricOffset = clampLyricOffsetMS(s.lyricOffset + deltaMS)
	if save := s.deps.SaveLyricOffset; save != nil {
		if err := save(s.nowPlaying.ID, s.lyricOffset); err != nil {
			log.Printf("ui: 保存歌词偏移失败: %v", err)
			s.notice = "保存歌词偏移失败：" + briefReason(err)
		}
	}
	s.rebuildLyricDoc()
	s.refresh()
}

// resetLyricOffset 清除当前曲目的歌词偏移。
func (s *Shell) resetLyricOffset() {
	if !s.hasPlaying || s.nowPlaying.ID == "" {
		return
	}
	s.lyricOffset = 0
	if clear := s.deps.ClearLyricOffset; clear != nil {
		if err := clear(s.nowPlaying.ID); err != nil {
			log.Printf("ui: 清除歌词偏移失败: %v", err)
		}
	}
	s.rebuildLyricDoc()
	s.refresh()
}

// candidateLabel 是候选的一行短标签：「标题 - 歌手」。
func candidateLabel(c LyricCandidate) string {
	title := c.Title
	if title == "" {
		title = "未知标题"
	}
	if c.Artist != "" {
		return title + " - " + c.Artist
	}
	return title
}

// candidateSourceText 是候选来源说明：优先来源标签，其次昵称。
func candidateSourceText(c LyricCandidate) string {
	if c.SourceLabel != "" {
		return c.SourceLabel
	}
	return c.Nickname
}

// lyricOffsetText 把毫秒偏移显示成「+0.5s / -0.3s / 0」。
func lyricOffsetText(ms int64) string {
	if ms == 0 {
		return "0s"
	}
	sign := ""
	if ms > 0 {
		sign = "+"
	}
	return fmt.Sprintf("%s%.1fs", sign, float64(ms)/1000)
}

// lyricSourceDialog 画「选择歌词」弹层。
func (s *Shell) lyricSourceDialog(c *ui.Context) {
	if !s.lyricSourceOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.42)).
			OnClick(func() { s.closeLyricSource() })

		pw := min(float32(760), w-32)
		ph := min(float32(560), h-48)
		x := (w - pw) / 2
		y := (h - ph) / 2
		if x < 8 {
			x = 8
		}
		if y < 8 {
			y = 8
		}
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(pw).Height(ph).
			Padding(18).Gap(12)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "选择歌词").FontSize(SectionSize).Bold().Grow(1)
				ui.Text(c, "· "+songTitle(s.nowPlaying)).FontSize(CaptionSize).
					TextColor(t.TextMuted).SingleLine()
				if iconButton(c, iconClose, "关闭选择歌词", "关闭").Clicked() {
					s.closeLyricSource()
				}
			})
			ui.Divider(c)

			// 候选状态提示。
			switch s.lyricCandState {
			case stateLoading:
				ui.Text(c, "正在搜索歌词候选…").TextColor(t.TextMuted).FontSize(CaptionSize)
			case stateUnavailable:
				ui.Text(c, "未接入歌词候选服务").TextColor(t.TextMuted).FontSize(CaptionSize)
			case stateError:
				ui.Text(c, "歌词候选加载失败："+s.lyricCandErr).TextColor(t.TextMuted).FontSize(CaptionSize)
			case stateEmpty:
				ui.Text(c, "没有找到匹配的歌词").TextColor(t.TextMuted).FontSize(CaptionSize)
			}

			if s.lyricCandState == stateLoaded && len(s.lyricCands) > 0 {
				ui.Row(c).FillWidth().Grow(1).Gap(14).Children(func() {
					// 左：候选列表。
					ui.Column(c).Width(min(float32(320), pw*0.44)).FillHeight().Children(func() {
						ui.Text(c, fmt.Sprintf("歌词版本 · %d 个", len(s.lyricCands))).
							FontSize(CaptionSize).TextColor(t.TextMuted)
						ui.Scroll(c).Grow(1).Children(func() {
							ui.Column(c).FillWidth().Gap(6).Children(func() {
								for i := range s.lyricCands {
									i := i
									s.lyricCandidateRow(c, i)
								}
							})
						})
					})
					ui.Box(c).Width(1).FillHeight().Background(t.Border.Alpha(0.6))
					// 右：预览。
					ui.Column(c).Grow(1).Basis(0).FillHeight().Children(func() {
						s.lyricPreviewPane(c)
					})
				})
			}

			ui.Divider(c)
			// 底部：偏移微调 + 重新匹配 + 恢复智能推荐 + 应用。
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "偏移").FontSize(CaptionSize).TextColor(t.TextMuted)
				ui.Text(c, lyricOffsetText(s.lyricOffset)).FontSize(CaptionSize).
					TextColor(t.TextMuted).Width(48)
				if pillButton(c, nil, "−0.5s", t.SurfaceHover, t.Text).Clicked() {
					s.adjustLyricOffset(-500)
				}
				if pillButton(c, nil, "+0.5s", t.SurfaceHover, t.Text).Clicked() {
					s.adjustLyricOffset(500)
				}
				if pillButton(c, nil, "重置偏移", t.SurfaceHover, t.Text).Clicked() {
					s.resetLyricOffset()
				}
				ui.Box(c).Grow(1)
				if pillButton(c, nil, "重新匹配", t.SurfaceHover, t.Text).Clicked() {
					s.loadLyricCandidates()
				}
				if pillButton(c, nil, "恢复智能推荐", t.SurfaceHover, t.Text).Clicked() {
					s.restoreAutoLyric()
					s.closeLyricSource()
				}
				apply := primaryButton(c, "应用")
				if s.lyricSel < 0 || s.lyricPreviewState != stateLoaded {
					// 预览未就绪时禁用（不画处理，让用户看到但点了无效）。
				}
				if apply.Clicked() && s.lyricPreviewState == stateLoaded {
					s.applySelectedLyric()
				}
			})
		})
	})
}

// lyricCandidateRow 画一条候选。
func (s *Shell) lyricCandidateRow(c *ui.Context, i int) {
	t := c.Theme()
	cand := s.lyricCands[i]
	selected := i == s.lyricSel
	b := ui.ButtonBase(c).Key("lyric-cand-"+strconv.Itoa(i)).FillWidth().Padding(8, 10).
		Radius(RadiusSmall).AlignItems(ui.Start).Label(candidateLabel(cand))
	if selected {
		b = b.Background(t.Accent.Alpha(0.16)).Border(1, t.Accent.Alpha(0.5))
	} else if b.Hovered() {
		b = b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			ui.Text(c, candidateLabel(cand)).FontSize(13).FontWeight(600).
				SingleLine().Wrap()
			ui.Row(c).Gap(6).Children(func() {
				if src := candidateSourceText(cand); src != "" {
					ui.Text(c, src).FontSize(CaptionSize).TextColor(t.TextMuted).SingleLine()
				}
				if cand.WordTimed {
					ui.Text(c, "逐字").FontSize(CaptionSize).TextColor(t.Accent)
				} else if cand.Scrollable {
					ui.Text(c, "带时间轴").FontSize(CaptionSize).TextColor(t.TextMuted)
				} else {
					ui.Text(c, "纯文本").FontSize(CaptionSize).TextColor(t.TextMuted)
				}
				if cand.Language != "" {
					ui.Text(c, cand.Language).FontSize(CaptionSize).TextColor(t.TextMuted)
				}
			})
		})
	})
	if b.Clicked() {
		s.selectLyricIndex(i)
	}
}

// lyricPreviewPane 画选中候选的预览（当前行高亮）。
func (s *Shell) lyricPreviewPane(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "歌词预览").FontSize(CaptionSize).TextColor(t.TextMuted)
	switch s.lyricPreviewState {
	case stateLoading:
		ui.Text(c, "正在加载预览…").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	case stateIdle:
		ui.Text(c, "选择一个歌词版本查看预览").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	case stateUnavailable:
		ui.Text(c, "未接入歌词候选下载").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	case stateError:
		ui.Text(c, "预览加载失败："+s.lyricPreviewErr).TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	case stateEmpty:
		ui.Text(c, "这份歌词没有内容").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	preview := shiftLyricDoc(s.lyricPreview, time.Duration(s.lyricOffset)*time.Millisecond)
	if preview == nil || len(preview.Lines) == 0 {
		ui.Text(c, "暂无歌词预览").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	pos := time.Duration(0)
	if s.player != nil {
		pos = s.player.Position()
	}
	cur := lyricLineIndexAt(preview.Lines, pos)
	ui.Text(c, fmt.Sprintf("%d 行", len(preview.Lines))).FontSize(CaptionSize).TextColor(t.TextMuted)
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for i, ln := range preview.Lines {
				col := t.TextMuted
				weight := 400
				if i == cur {
					col = t.Text
					weight = 700
				}
				ui.Text(c, ln.Text).FontSize(14).FontWeight(weight).Wrap().
					LineHeight(1.5).TextColor(col)
			}
		})
	})
}

// itoa removed: use strconv.Itoa.
