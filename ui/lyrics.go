package ui

// 定时歌词：界面自己定义 LyricDoc，避免 import services；接线层把
// services.LyricsService.Fetch 的 *services.Lyrics 映射过来即可。
//
// 与其它数据区块一样，歌词加载带 generation：快速切歌时迟到的旧文档
// 直接丢弃，不会覆盖当前曲目的歌词。

import (
	"context"
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// LyricLine 是一行带起始时间的歌词。
type LyricLine struct {
	At   time.Duration
	Text string
}

// LyricDoc 是解码后的歌词文档。Lines 为空表示没有可用歌词。
type LyricDoc struct {
	Lines []LyricLine
}

// toggleLyrics 打开/关闭歌词面板；打开时确保当前曲目的歌词已加载。
func (s *Shell) toggleLyrics() {
	s.lyricsOpen = !s.lyricsOpen
	if s.lyricsOpen {
		s.ensureLyrics()
	}
}

// ensureLyrics 在播放、打开歌词面板、桌面歌词视图需要时异步加载当前曲目
// 的歌词。同一曲目只尝试一次：已加载/加载中/失败过都不再重复打网络。
func (s *Shell) ensureLyrics() {
	if !s.hasPlaying || s.nowPlaying.ID == "" {
		if s.lyricsState == stateIdle {
			s.lyricsState = stateEmpty
			s.lyricsErr = "先播放一首歌，再打开歌词。"
		}
		return
	}
	if s.lyricsSongID == s.nowPlaying.ID {
		return
	}
	s.loadLyrics(s.nowPlaying)
}

// beginLyrics 进入加载态并返回请求代号；测试直接调用它，不起 goroutine。
func (s *Shell) beginLyrics(song domain.SearchSong) uint64 {
	s.lyricsGen++
	gen := s.lyricsGen
	s.lyricsSongID = song.ID
	s.lyricDoc = nil
	s.lyricsErr = ""
	s.lyricsState = stateLoading
	return gen
}

func (s *Shell) loadLyrics(song domain.SearchSong) {
	lyrics := s.deps.Lyrics
	if lyrics == nil {
		s.lyricsGen++
		s.lyricsSongID = song.ID
		s.lyricDoc = nil
		s.lyricsErr = "未接入歌词服务"
		s.lyricsState = stateUnavailable
		return
	}
	gen := s.beginLyrics(song)
	s.refresh()
	go func() {
		doc, err := lyrics(context.Background(), song)
		s.update(func() { s.applyLyrics(gen, song, doc, err) })
	}()
}

func (s *Shell) applyLyrics(gen uint64, song domain.SearchSong, doc *LyricDoc, err error) {
	if gen != s.lyricsGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌词加载失败: %v", err)
		s.lyricsState = stateError
		s.lyricsErr = "歌词加载失败：" + briefReason(err)
		return
	}
	if doc == nil || len(doc.Lines) == 0 {
		s.lyricsState = stateEmpty
		s.lyricsErr = fmt.Sprintf("《%s》没有可用歌词：可换一首歌，或稍后再试。", songTitle(song))
		return
	}
	s.lyricDoc = doc
	s.lyricsState = stateLoaded
}

// lyricIndexAt 返回 position 处应高亮的行下标；空文档返回 -1。
// 第一行开始前停在第 0 行（与播放器「未开始也算第一行」的语义一致）。
func (s *Shell) lyricIndexAt(position time.Duration) int {
	doc := s.lyricDoc
	if doc == nil || len(doc.Lines) == 0 {
		return -1
	}
	idx := sort.Search(len(doc.Lines), func(i int) bool {
		return doc.Lines[i].At > position
	}) - 1
	if idx < 0 {
		idx = 0
	}
	return idx
}

// CurrentLyricLine 返回 position 处的当前行与下一行；没有歌词/未加载时
// ok=false。桌面歌词视图与测试共用这一处选行逻辑。
func (s *Shell) CurrentLyricLine(position time.Duration) (line string, next string, ok bool) {
	idx := s.lyricIndexAt(position)
	if idx < 0 {
		return "", "", false
	}
	lines := s.lyricDoc.Lines
	line = lines[idx].Text
	if idx+1 < len(lines) {
		next = lines[idx+1].Text
	}
	return line, next, true
}

// lyricsPanel 画歌词抽屉。错误/空态文案沿用 S3 的写法；有定时文档时
// 当前行加粗高亮，其余行暗色。
func (s *Shell) lyricsPanel(c *ui.Context) {
	t := c.Theme()
	w, h := c.Size()
	title := "歌词"
	if s.hasPlaying {
		title = "歌词 · " + songTitle(s.nowPlaying)
	}

	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.2)).
			OnClick(func() { s.lyricsOpen = false })

		ui.Column(c).Absolute().Right(0).Top(0).Width(380).Height(h).
			Padding(14).Gap(8).Background(t.Background).
			Shadow(-6, 0, 20, 0, ui.RGBA(0, 0, 0, 0.35)).
			Children(func() {
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, title).FontSize(16).Bold().MaxLines(1).Grow(1)
					if ui.Button(c, "关闭").Clicked() {
						s.lyricsOpen = false
					}
				})
				ui.Divider(c)
				switch s.lyricsState {
				case stateLoading:
					ui.Text(c, "歌词加载中…").TextColor(t.TextMuted).FontSize(12)
					return
				case stateError, stateEmpty, stateUnavailable:
					msg := s.lyricsErr
					if s.lyricsState == stateUnavailable {
						msg = "未接入歌词服务：接线后这里会随播放进度高亮当前行。"
					}
					ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12).Wrap()
					return
				}
				if s.lyricsState != stateLoaded || s.lyricDoc == nil {
					ui.Text(c, "还没有歌词：先播放一首歌。").TextColor(t.TextMuted).FontSize(12)
					return
				}
				pos := time.Duration(0)
				if s.player != nil {
					pos = s.player.Position()
				}
				current := s.lyricIndexAt(pos)
				ui.Scroll(c).Fill().Grow(1).Children(func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						for i, ln := range s.lyricDoc.Lines {
							el := ui.Text(c, ln.Text).FontSize(13).Wrap().LineHeight(1.6)
							if i == current {
								el.Bold().TextColor(t.Text)
							} else {
								el.TextColor(t.TextMuted)
							}
						}
						ui.Text(c, "当前行随播放进度高亮").
							TextColor(t.TextMuted).FontSize(10)
					})
				})
			})
	})
}
