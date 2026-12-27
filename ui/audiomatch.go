package ui

// 听歌识曲页（P3，端点 audio_match）。三态 + 采集能力提示：
//   - idle：说明能力与限制，给「开始识别」「选择音频文件识别」入口；
//   - loading：正在录制/识别（骨架）；
//   - empty：识别成功但没有匹配到歌曲；
//   - error：识别失败（简要原因）；
//   - unavailable：服务未接线（deps 为 nil）。
//
// 采集能力的硬限制在页面顶部如实说明：MyGo v0.11.1 无录音/回环 API，系统采集
// 由接线层用系统录音工具兜底；不可用时退化为「选音频文件识别」，不伪造能力。

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// AudioMatchMatch 是一条识别候选（services.AudioMatchMatch 的适配目标）。
type AudioMatchMatch struct {
	Song       domain.SearchSong
	Distance   *float64
	Confidence *float64
	TimeOffset *int64
}

// AudioMatchResult 是一次识别的结果集。
type AudioMatchResult struct {
	Matches []AudioMatchMatch
}

// shellAudioMatch 收纳听歌识曲页的状态（匿名嵌入 Shell，s.amXxx 访问）。
type shellAudioMatch struct {
	amState   searchState
	amErr     string
	amGen     uint64
	amMatches []AudioMatchMatch
	amList    ui.ListState
}

// ensureAudioMatch 在进入页面时按需初始化：服务未接线时直接标记 unavailable。
func (s *Shell) ensureAudioMatch() {
	if s.amState != stateIdle && s.amState != stateUnavailable {
		return
	}
	if s.deps.AudioMatchListen == nil && s.deps.AudioMatchRecognizeFile == nil {
		s.amState = stateUnavailable
		s.amErr = "未接入听歌识曲服务"
	}
}

// startAudioMatchListen 录制一段系统音频并识别（后台执行，结论回帧线程落地）。
func (s *Shell) startAudioMatchListen() {
	listen := s.deps.AudioMatchListen
	if listen == nil {
		s.amState = stateUnavailable
		s.amErr = "未接入听歌识曲服务"
		return
	}
	s.beginAudioMatchLoad()
	gen := s.amGen
	go func() {
		res, err := listen(context.Background())
		s.update(func() { s.applyAudioMatch(gen, res, err) })
	}()
}

// pickAndRecognizeAudio 打开文件选择框挑一个音频文件再识别。选文件的对话框
// 需在后台 goroutine 调用（MyGo Dialog.Open 内部 postMain），选中后在帧线程推进。
func (s *Shell) pickAndRecognizeAudio() {
	pick, recognize := s.deps.PickAudioFile, s.deps.AudioMatchRecognizeFile
	if pick == nil || recognize == nil {
		s.amState = stateUnavailable
		s.amErr = "未接入音频文件识别"
		return
	}
	go func() {
		path, err := pick()
		if err != nil {
			s.update(func() {
				s.amGen++
				s.applyAudioMatch(s.amGen, nil, err)
			})
			return
		}
		if strings.TrimSpace(path) == "" {
			return // 用户取消
		}
		s.update(func() { s.runAudioMatchFile(recognize, path) })
	}()
}

// runAudioMatchFile 在帧线程内启动文件识别（后台解码+匹配，结论回填）。
func (s *Shell) runAudioMatchFile(recognize func(context.Context, string) (*AudioMatchResult, error), path string) {
	s.beginAudioMatchLoad()
	gen := s.amGen
	go func() {
		res, err := recognize(context.Background(), path)
		s.update(func() { s.applyAudioMatch(gen, res, err) })
	}()
}

func (s *Shell) beginAudioMatchLoad() {
	s.amGen++
	s.amState = stateLoading
	s.amErr = ""
	s.amMatches = nil
	s.amList = ui.ListState{}
}

func (s *Shell) applyAudioMatch(gen uint64, res *AudioMatchResult, err error) {
	if gen != s.amGen {
		return
	}
	if err != nil {
		log.Printf("ui: 听歌识曲失败: %v", err)
		s.amMatches = nil
		s.amState = stateError
		s.amErr = s.briefReason(err)
		return
	}
	if res == nil || len(res.Matches) == 0 {
		s.amMatches = nil
		s.amState = stateEmpty
		return
	}
	s.amMatches = res.Matches
	s.amList = ui.ListState{}
	s.amState = stateLoaded
}

func (s *Shell) audioMatchPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "听歌识曲", "录入一段声音，识别正在播放的歌曲")

		capture := s.deps.AudioMatchCaptureAvailable != nil && s.deps.AudioMatchCaptureAvailable()
		listenOK := s.deps.AudioMatchListen != nil
		fileOK := s.deps.AudioMatchRecognizeFile != nil && s.deps.PickAudioFile != nil
		busy := s.amState == stateLoading

		// 能力与限制说明（不伪造：明确 MyGo 无采集 API 时改走文件输入）。
		if capture && listenOK {
			ui.Text(c, "「开始识别」会录制约 8 秒系统输入音频并上传识别。默认输入为麦克风；"+
				"若想把系统正在播放的声音作为输入，请在系统设置里把默认输入指向对应的 monitor 源。").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		} else {
			ui.Text(c, "当前环境不支持系统音频采集：MyGo v0.11.1 的 audio 只有播放能力，无录音/回环采集 API，"+
				"也无 plugins/audiocapture 插件。可改用一个音频文件进行识别。").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if capture && listenOK {
				if busy {
					ui.Text(c, "正在录制并识别…").TextColor(t.TextMuted).FontSize(CaptionSize)
				} else if primaryButton(c, "开始识别（录 8 秒）").Clicked() {
					s.startAudioMatchListen()
				}
			}
			if fileOK && !busy {
				if pillButton(c, iconImport, "选择音频文件识别", t.SurfaceHover, t.Text).Clicked() {
					s.pickAndRecognizeAudio()
				}
			}
		})

		if busy {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 5, "正在识别…")
			return
		}
		if stateView(c, s.amState, s.amErr,
			"没有识别到歌曲：可换一段更清晰的声音，或换一个音频文件重试", stateViewText{
				loading:     "正在识别…",
				errorMsg:    "识别失败：" + s.amErr + "。可再试一次或换一个音频文件",
				unavailable: s.amErr,
				idle:        "点上方「开始识别」或「选择音频文件识别」开始",
			}) {
			return
		}

		rows := make([]SearchRow, len(s.amMatches))
		for i, match := range s.amMatches {
			row := mapRows([]domain.SearchSong{match.Song})[0]
			if match.Confidence != nil {
				row.Trailing = fmt.Sprintf("置信度 %d%%", int(math.Round(*match.Confidence*100)))
			} else {
				row.Trailing = "匹配候选"
			}
			rows[i] = row
		}
		s.trackRows(c, t, &s.amList, rows, true, selectionScopeRecent)
	})
}
