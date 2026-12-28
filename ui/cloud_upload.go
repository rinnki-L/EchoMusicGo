package ui

// 云盘上传 UI（W5）：云盘页标题栏「上传」入口 + 上传对话框。
//
// 真实流程由 services.CloudUploadService 完成（上传前哈希匹配 + 五阶段 BSS 直传 + mcloud add）；
// UI 只负责选文件、展示阶段/进度、取消与结果。文件对话框必须在后台 goroutine
// 打开（MyGo Dialog.Open 内部 postMain），上传同样在后台执行，结论经 s.update
// 回帧线程落地。

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

// CloudUploadFileInfo 是上传前从文件名推导的补充信息（界面不解析音频标签，
// 不伪造歌手/时长；只把「歌手 - 歌名」文件名里的歌手原样交给云端匹配）。
type CloudUploadFileInfo struct {
	Artist string
}

// CloudUploadProgress 是云盘上传阶段进度（services.CloudUploadProgress 的界面副本）。
type CloudUploadProgress struct {
	Stage   string
	Part    uint32
	Parts   uint32
	Sent    uint64
	Total   uint64
	Instant bool
}

// CloudUploadOutcome 是一次上传的结果。
type CloudUploadOutcome struct {
	Instant bool
}

// shellCloudUpload 收纳云盘上传对话框状态。
type shellCloudUpload struct {
	open     bool
	busy     bool
	finished bool
	gen      uint64

	paths   []string
	index   int
	name    string
	stage   string
	part    uint32
	parts   uint32
	sent    uint64
	total   uint64
	success int
	failed  int
	instant int
	// instantCurrent 表示当前文件是秒传（服务端已有同 hash），只影响本文件
	// 进度条；批次累计用 instant，避免历史文件把当前普通文件显示成 100%。
	instantCurrent bool
	errText        string

	cancel context.CancelFunc
}

// cloudUploadAvailable 报告当前是否具备云盘上传能力（服务已接线）。
func (s *Shell) cloudUploadAvailable() bool {
	return s.deps.CloudUploadSupported != nil && s.deps.CloudUploadSupported() &&
		s.deps.CloudUpload != nil && s.deps.PickCloudUploadFiles != nil
}

// cloudUploadAction 画云盘页的「上传」按钮并处理点击。
func (s *Shell) cloudUploadAction(c *ui.Context) {
	if s.deps.CloudUploadSupported == nil {
		return
	}
	if !iconButton(c, iconPlus, "上传到云盘", "上传到音乐云盘").Clicked() {
		return
	}
	if !s.cloudUploadAvailable() {
		s.notice = "云盘上传当前不可用：未接入上传服务"
		s.refresh()
		return
	}
	s.openCloudUpload()
}

func (s *Shell) openCloudUpload() {
	s.cloudUpload = shellCloudUpload{open: true}
	s.refresh()
}

// closeCloudUpload 关闭对话框；上传中不允许直接关闭（先取消）。
func (s *Shell) closeCloudUpload() {
	if s.cloudUpload.busy {
		return
	}
	if s.cloudUpload.cancel != nil {
		s.cloudUpload.cancel()
	}
	s.cloudUpload = shellCloudUpload{}
	s.refresh()
}

// pickCloudUploadFiles 打开系统文件选择框（后台 goroutine），选中后开始上传。
func (s *Shell) pickCloudUploadFiles() {
	if s.cloudUpload.busy || s.deps.PickCloudUploadFiles == nil {
		return
	}
	pick := s.deps.PickCloudUploadFiles
	go func() {
		paths, err := pick()
		s.update(func() {
			if err != nil {
				s.cloudUpload.errText = "打开文件选择框失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			if len(paths) == 0 {
				return // 用户取消
			}
			s.beginCloudUpload(paths)
		})
	}()
}

// beginCloudUpload 在帧线程启动一批文件的上传（逐个串行）。
func (s *Shell) beginCloudUpload(paths []string) {
	if s.cloudUpload.busy || len(paths) == 0 || s.deps.CloudUpload == nil {
		return
	}
	s.cloudUpload.gen++
	s.cloudUpload.busy = true
	s.cloudUpload.finished = false
	s.cloudUpload.paths = paths
	s.cloudUpload.index = 0
	s.cloudUpload.success, s.cloudUpload.failed, s.cloudUpload.instant = 0, 0, 0
	s.cloudUpload.errText = ""
	s.cloudUpload.stage = ""
	s.cloudUpload.part, s.cloudUpload.parts = 0, 0
	s.cloudUpload.sent, s.cloudUpload.total = 0, 0
	ctx, cancel := context.WithCancel(context.Background())
	s.cloudUpload.cancel = cancel
	gen := s.cloudUpload.gen
	upload := s.deps.CloudUpload
	s.refresh()
	go func() {
		for i, path := range paths {
			if ctx.Err() != nil {
				break
			}
			name := filepath.Base(path)
			artist := cloudUploadArtistFromName(name)
			s.update(func() {
				if gen != s.cloudUpload.gen {
					return
				}
				s.cloudUpload.index = i
				s.cloudUpload.name = name
				s.cloudUpload.stage = ""
				s.cloudUpload.part, s.cloudUpload.parts = 0, 0
				s.cloudUpload.sent, s.cloudUpload.total = 0, 0
				s.cloudUpload.instantCurrent = false
				s.refresh()
			})
			res, err := upload(ctx, path, CloudUploadFileInfo{Artist: artist}, func(p CloudUploadProgress) {
				s.update(func() {
					if gen != s.cloudUpload.gen {
						return
					}
					s.cloudUpload.stage = p.Stage
					s.cloudUpload.part, s.cloudUpload.parts = p.Part, p.Parts
					s.cloudUpload.sent, s.cloudUpload.total = p.Sent, p.Total
					s.cloudUpload.instantCurrent = p.Instant
					s.refresh()
				})
			})
			s.update(func() {
				if gen != s.cloudUpload.gen {
					return
				}
				if err != nil {
					s.cloudUpload.failed++
					s.cloudUpload.errText = s.briefReason(err)
				} else {
					s.cloudUpload.success++
					if res != nil && res.Instant {
						s.cloudUpload.instant++
						s.cloudUpload.instantCurrent = true
					}
				}
				s.refresh()
			})
		}
		s.update(func() {
			if gen != s.cloudUpload.gen {
				return
			}
			s.cloudUpload.busy = false
			s.cloudUpload.finished = true
			s.cloudUpload.cancel = nil
			if s.cloudUpload.success > 0 {
				s.reloadCloud()
			}
			if s.cloudUpload.failed > 0 {
				s.notice = fmt.Sprintf("云盘上传完成：成功 %d，失败 %d", s.cloudUpload.success, s.cloudUpload.failed)
			} else if s.cloudUpload.success > 0 {
				s.notice = fmt.Sprintf("云盘上传完成：成功 %d", s.cloudUpload.success)
			}
			s.refresh()
		})
	}()
}

// cancelCloudUpload 取消当前批次；已完成的分片不会续传，当前文件计入失败。
func (s *Shell) cancelCloudUpload() {
	if !s.cloudUpload.busy {
		return
	}
	if s.cloudUpload.cancel != nil {
		s.cloudUpload.cancel()
	}
}

// cloudUploadArtistFromName 从「歌手 - 歌名」文件名提取歌手；不解析音频标签。
func cloudUploadArtistFromName(name string) string {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if index := strings.Index(stem, " - "); index > 0 && index < len(stem)-3 {
		return strings.TrimSpace(stem[:index])
	}
	return ""
}

func cloudUploadStageLabel(stage string) string {
	switch stage {
	case "match":
		return "匹配云盘已有歌曲…"
	case "auth":
		return "申请上传授权…"
	case "initiate":
		return "初始化分片上传…"
	case "part":
		return "上传分片…"
	case "complete":
		return "合并分片…"
	case "add":
		return "登记到云盘…"
	default:
		return "准备上传…"
	}
}

func cloudUploadPercent(p CloudUploadProgress) float32 {
	if p.Instant || p.Stage == "add" {
		return 1
	}
	if p.Total == 0 {
		return 0
	}
	value := float32(p.Sent) / float32(p.Total)
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

// cloudUploadDialog 画上传对话框（未打开时为空操作）。
func (s *Shell) cloudUploadDialog(c *ui.Context) {
	if !s.cloudUpload.open {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	const cardW float32 = 480
	x := (w - cardW) / 2
	if x < 8 {
		x = 8
	}
	y := h * 0.14
	if y < 16 {
		y = 16
	}
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.45)).
			OnClick(func() { s.closeCloudUpload() })

		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(cardW).Padding(20).Gap(12)
		s.dialogPane(panel, DialogRadius, false).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "上传到云盘").FontSize(SectionSize).Bold().Grow(1)
				if !s.cloudUpload.busy {
					if iconButton(c, iconClose, "关闭", "关闭上传对话框").Clicked() {
						s.closeCloudUpload()
					}
				}
			})
			s.cloudUploadDialogBody(c, t)
		})
	})
}

func (s *Shell) cloudUploadDialogBody(c *ui.Context, t *ui.Theme) {
	state := &s.cloudUpload
	if !state.busy && !state.finished {
		ui.Text(c, "选择音频文件上传到音乐云盘。支持 mp3 / flac / wav / m4a / aac / ogg / ape 等格式，"+
			"单文件不超过 100 MB；上传时由云端自动匹配歌曲信息。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		if state.errText != "" {
			ui.Text(c, state.errText).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
		}
		if primaryButton(c, "选择音频文件").Clicked() {
			s.pickCloudUploadFiles()
		}
		return
	}
	if state.busy {
		line := state.name
		if state.index+1 > 0 && len(state.paths) > 0 {
			line = fmt.Sprintf("%d/%d  %s", state.index+1, len(state.paths), state.name)
		}
		ui.Text(c, line).FontSize(BodySize).Bold().MaxLines(1)
		if state.stage != "" {
			label := cloudUploadStageLabel(state.stage)
			if state.stage == "part" && state.parts > 0 {
				label = fmt.Sprintf("上传分片 %d/%d…", state.part, state.parts)
			}
			ui.Text(c, label).TextColor(t.TextMuted).FontSize(CaptionSize)
		}
		bar := ui.Box(c).FillWidth().Height(6).Radius(999).Background(t.Border)
		percent := float32(0)
		if state.stage != "" {
			percent = cloudUploadPercent(CloudUploadProgress{
				Stage: state.stage, Part: state.part, Parts: state.parts,
				Sent: state.sent, Total: state.total, Instant: state.instantCurrent,
			})
		}
		bar.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * percent, H: r.H}, t.Accent, 999)
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("成功 %d · 失败 %d · 秒传 %d", state.success, state.failed, state.instant)).
				TextColor(t.TextMuted).FontSize(CaptionSize)
			ui.Spacer(c).Grow(1)
			if dangerButton(c, "取消上传").Clicked() {
				s.cancelCloudUpload()
			}
		})
		if state.errText != "" {
			ui.Text(c, state.errText).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
		}
		return
	}
	// finished
	ui.Text(c, fmt.Sprintf("上传完成：成功 %d，失败 %d，秒传 %d", state.success, state.failed, state.instant)).
		FontSize(BodySize).Bold()
	if state.errText != "" {
		ui.Text(c, state.errText).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
	}
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		if pillButton(c, nil, "再次上传", t.SurfaceHover, t.Text).Clicked() {
			state.finished = false
			state.errText = ""
			s.refresh()
		}
		if primaryButton(c, "完成").Clicked() {
			s.closeCloudUpload()
		}
	})
}
