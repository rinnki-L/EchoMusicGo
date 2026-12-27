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
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// LyricLine 是一行带起始时间的歌词。
type LyricLine struct {
	At   time.Duration
	Text string
	// Translation 是该行译文；当前酷狗歌词服务未提供，保留给接入后的桌面
	// 歌词「有翻译时也显示下一行」规则。
	Translation string
	// Romanization 是该行音译（TTML/带音译格式才有），同样供显示与复制。
	Romanization string
	// Words 是行内逐字片段（KRC 的 <off,dur,flag>词），At 与 LyricLine.At
	// 同一时间轴。纯 LRC/纯文本没有逐字数据，为 nil。
	Words []LyricWord
}

// LyricWord 是行内一个逐字片段；与 services.LyricWord 同形，接线层直接映射。
type LyricWord struct {
	At       time.Duration
	Duration time.Duration
	Text     string
}

// LyricCandidate 是「选择歌词」弹层里的一条候选（services.search_lyric.Candidate
// 的界面 view model，避免 ui import services）。字段与上游 LyricSourceDialog 展示
// 的一致：来源 ID/AccessKey、标题、歌手、昵称、时长、来源标签、语言、逐字/可滚动。
type LyricCandidate struct {
	SourceID    string
	AccessKey   string
	Title       string
	Artist      string
	Nickname    string
	SourceLabel string
	Language    string
	DurationMS  uint64
	HasDuration bool
	WordTimed   bool
	Scrollable  bool
	Score       uint32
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
	s.lyricDocRaw = nil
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
		s.lyricDocRaw = nil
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
		s.lyricsErr = "歌词加载失败：" + s.briefReason(err)
		return
	}
	if doc == nil || len(doc.Lines) == 0 {
		s.lyricsState = stateEmpty
		s.lyricsErr = fmt.Sprintf("《%s》没有可用歌词：可换一首歌，或稍后再试。", songTitle(song))
		return
	}
	s.setRawLyrics(song.ID, doc)
	s.lyricsState = stateLoaded
	// 新歌从顶部开始，并交回自动跟随。
	s.npLyricScroll.Y = 0
	s.npLyricSeen = 0
	s.npLyricHold = time.Time{}
	s.npLyricAt = -999
}

// setRawLyrics 保存未叠加偏移的原始文档，读取该曲的偏移并重建显示用的 lyricDoc。
func (s *Shell) setRawLyrics(songID string, doc *LyricDoc) {
	s.lyricDocRaw = doc
	s.lyricOffset = s.loadLyricOffset(songID)
	s.rebuildLyricDoc()
}

// rebuildLyricDoc 按当前 offset 从原始文档重建显示文档，并按当前简繁档位转换
// 每行正文/译文/音译（原始文档保持未转换，切换档位时无需重新下载）。
func (s *Shell) rebuildLyricDoc() {
	shifted := shiftLyricDoc(s.lyricDocRaw, time.Duration(s.lyricOffset)*time.Millisecond)
	s.lyricDoc = s.applyLyricConvert(shifted)
}

// applyLyricConvert 按 s.lyricConvert 转换整份歌词；档位为关、文档为空或未注入
// 转换函数时原样返回（不复制）。原始文档不被修改。
func (s *Shell) applyLyricConvert(doc *LyricDoc) *LyricDoc {
	if doc == nil || s.lyricConvert == "" || s.deps.ConvertLyricText == nil {
		return doc
	}
	conv := s.deps.ConvertLyricText
	out := &LyricDoc{Lines: make([]LyricLine, len(doc.Lines))}
	for i, line := range doc.Lines {
		cl := line
		cl.Text = conv(line.Text, s.lyricConvert)
		if line.Translation != "" {
			cl.Translation = conv(line.Translation, s.lyricConvert)
		}
		if line.Romanization != "" {
			cl.Romanization = conv(line.Romanization, s.lyricConvert)
		}
		if len(line.Words) > 0 {
			words := make([]LyricWord, len(line.Words))
			copy(words, line.Words)
			for j := range words {
				words[j].Text = conv(words[j].Text, s.lyricConvert)
			}
			cl.Words = words
		}
		out.Lines[i] = cl
	}
	return out
}

// loadLyricOffset 读取某曲记住的歌词偏移（毫秒）；未接线/无记录/读取失败均按 0。
func (s *Shell) loadLyricOffset(songID string) int64 {
	if s.deps.LoadLyricOffset == nil {
		return 0
	}
	ms, ok, err := s.deps.LoadLyricOffset(songID)
	if err != nil || !ok {
		return 0
	}
	return ms
}

// shiftLyricDoc 把整份歌词的行起始与逐字起始都平移 offset；offset 为 0 时
// 原样返回（不复制）。用于手动校正歌词整体快慢。
func shiftLyricDoc(raw *LyricDoc, offset time.Duration) *LyricDoc {
	if raw == nil {
		return nil
	}
	if offset == 0 {
		return raw
	}
	out := &LyricDoc{Lines: make([]LyricLine, len(raw.Lines))}
	for i, line := range raw.Lines {
		shifted := line
		shifted.At += offset
		if len(line.Words) > 0 {
			words := make([]LyricWord, len(line.Words))
			copy(words, line.Words)
			for j := range words {
				words[j].At += offset
			}
			shifted.Words = words
		}
		out.Lines[i] = shifted
	}
	return out
}

// lyricIndexAt 返回 position 处应高亮的行下标；空文档返回 -1。
// 第一行开始前停在第 0 行（与播放器「未开始也算第一行」的语义一致）。
func (s *Shell) lyricIndexAt(position time.Duration) int {
	if s.lyricDoc == nil {
		return -1
	}
	return lyricLineIndexAt(s.lyricDoc.Lines, position)
}

// lyricLineIndexAt 是选行的纯函数：position 落在哪一行；空文档返回 -1。
func lyricLineIndexAt(lines []LyricLine, position time.Duration) int {
	if len(lines) == 0 {
		return -1
	}
	idx := sort.Search(len(lines), func(i int) bool {
		return lines[i].At > position
	}) - 1
	if idx < 0 {
		idx = 0
	}
	return idx
}

// lyricWordProgress 返回 position 时该行已唱到第几个逐字片段（0..len(Words)）：
// 0 表示还没开始唱，len(Words) 表示整行唱完。片段按 At 升序（解析层保证）。
// 没有逐字数据时恒为 0，调用方据此退回整行显示。
func lyricWordProgress(line LyricLine, position time.Duration) int {
	progress := 0
	for _, word := range line.Words {
		if word.At > position {
			break
		}
		progress++
	}
	return progress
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

// lyricLineSpans 把一行拆成「已唱 / 未唱」两段，供歌词面板按逐字进度着色。
// 没有逐字数据时整行算作「已唱」，调用方按行高亮处理（与旧行为一致）。
func lyricLineSpans(line LyricLine, position time.Duration) (sung, unsung string) {
	if len(line.Words) == 0 {
		return line.Text, ""
	}
	progress := lyricWordProgress(line, position)
	var a, b strings.Builder
	for i, word := range line.Words {
		if i < progress {
			a.WriteString(word.Text)
		} else {
			b.WriteString(word.Text)
		}
	}
	return a.String(), b.String()
}

// CurrentLyricHighlight 返回 position 处当前行的「已唱 / 未唱」两段文本，
// 以及该行是否带逐字片段；没有歌词/未加载时 ok=false。纯 LRC 没有逐字
// 片段（hasWords=false），两个歌词视图据此决定是否只做整行高亮。
// CurrentLyricTranslation 返回 position 处当前行的译文；没有译文为空串。
func (s *Shell) CurrentLyricTranslation(position time.Duration) string {
	idx := s.lyricIndexAt(position)
	if idx < 0 {
		return ""
	}
	return s.lyricDoc.Lines[idx].Translation
}

// CurrentLyricRomanization 返回 position 处当前行的音译；没有音译为空串。
func (s *Shell) CurrentLyricRomanization(position time.Duration) string {
	idx := s.lyricIndexAt(position)
	if idx < 0 {
		return ""
	}
	return s.lyricDoc.Lines[idx].Romanization
}

func (s *Shell) CurrentLyricHighlight(position time.Duration) (sung, unsung string, hasWords, ok bool) {
	idx := s.lyricIndexAt(position)
	if idx < 0 {
		return "", "", false, false
	}
	line := s.lyricDoc.Lines[idx]
	sung, unsung = lyricLineSpans(line, position)
	return sung, unsung, len(line.Words) > 0, true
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

		drawer := ui.Column(c).Absolute().Right(0).Top(0).Width(380).Height(h).
			Padding(14).Gap(8)
		s.pane(drawer, PaneRadius, false).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, title).FontSize(SectionSize).Bold().MaxLines(1).Grow(1)
				if s.deps.LyricCandidates != nil {
					if pillButton(c, nil, "选择歌词", t.SurfaceHover, t.Text).Clicked() {
						s.openLyricSource()
					}
				}
				if s.lyricsState == stateLoaded && s.deps.CopyText != nil {
					copyBtn := pillButton(c, nil, "复制", t.SurfaceHover, t.Text)
					if copyBtn.Clicked() {
						bd := copyBtn.Bounds()
						s.openLyricCopyMenu(bd.X, bd.Y+bd.H+4)
					}
				}
				if iconButton(c, iconClose, "关闭", "关闭歌词").Clicked() {
					s.lyricsOpen = false
				}
			})
			ui.Divider(c)
			if stateView(c, s.lyricsState, s.lyricsErr, s.lyricsErr, stateViewText{
				loading:     "歌词加载中…",
				errorMsg:    s.lyricsErr,
				unavailable: "未接入歌词服务：接线后这里会随播放进度高亮当前行。",
			}) {
				return
			}
			if s.lyricsState != stateLoaded || s.lyricDoc == nil {
				ui.Text(c, "还没有歌词：先播放一首歌。").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			}
			pos := time.Duration(0)
			if s.player != nil {
				pos = s.player.Position()
			}
			current := s.lyricIndexAt(pos)
			// 当前行用与桌面歌词/测试共用的高亮查询：有逐字片段只高亮
			// 已唱的字，纯 LRC 没有片段则整行高亮（与旧行为一致）。
			curSung, curUnsung, curHasWords, _ := s.CurrentLyricHighlight(pos)
			ui.Scroll(c).Fill().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					lo, hi, selOK := s.lyricSelection()
					for i, ln := range s.lyricDoc.Lines {
						i := i
						ln := ln
						selected := selOK && i >= lo && i <= hi
						b := ui.ButtonBase(c).Key("lyric-panel-line-"+strconv.Itoa(i)).
							FillWidth().Padding(2, 4).Radius(RadiusSmall).
							AlignItems(ui.Start).Label(ln.Text)
						if selected {
							b = b.Background(t.Accent.Alpha(0.14))
						}
						b.Children(func() {
							switch {
							case i == current && curHasWords:
								ui.RichText(c,
									ui.Span{Text: curSung, Weight: 700, Color: t.Text},
									ui.Span{Text: curUnsung, Color: t.TextMuted},
								).FontSize(BodySize).Wrap().LineHeight(1.6)
							case i == current:
								ui.Text(c, ln.Text).FontSize(BodySize).Wrap().
									LineHeight(1.6).Bold().TextColor(t.Text)
							default:
								ui.Text(c, ln.Text).FontSize(BodySize).Wrap().
									LineHeight(1.6).TextColor(t.TextMuted)
							}
							if ln.Translation != "" {
								ui.Text(c, ln.Translation).FontSize(CaptionSize).Wrap().
									LineHeight(1.4).TextColor(t.TextMuted)
							}
							if ln.Romanization != "" {
								ui.Text(c, ln.Romanization).FontSize(CaptionSize).Wrap().
									LineHeight(1.4).TextColor(t.TextMuted)
							}
						})
						if b.Clicked() {
							s.selectLyricRow(i, b.ClickModifiers())
						}
					}
					ui.Text(c, "当前行随播放进度高亮").
						TextColor(t.TextMuted).FontSize(CaptionSize)
					ui.Text(c, "按住 Shift 点选可连选复制").
						TextColor(t.TextMuted).FontSize(CaptionSize)
				})
			})
		})
	})
}
