package ui

// 音频输出设备选择（Linux）：MyGo v0.11.1 的 audio 输出只打开系统默认
// 设备（PulseAudio pa_simple_new(NULL,…) → ALSA default），没有导出设备
// 枚举/切换 API。本页通过 services 注入的 audiooutput 包（pactl / wpctl）
// 枚举设备并切换默认 sink；没有 PulseAudio/PipeWire 时回退系统默认并显示
// 诚实说明，不伪造设备列表。

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
)

// AudioOutputDevice 是设置页可见的输出设备。
type AudioOutputDevice struct {
	ID      string
	Name    string
	Default bool
}

// AudioOutputState 是一次设备枚举结果。Available=false 时 Devices 为空，
// Message 说明回退原因（无 PulseAudio/PipeWire / 非 Linux）。
type AudioOutputState struct {
	Backend   string
	Available bool
	Devices   []AudioOutputDevice
	Selected  string
	Message   string
}

// ensureAudioOutput 首次进入设置页时异步枚举设备（外部命令可能阻塞）。
func (s *Shell) ensureAudioOutput() {
	if s.audioOutputLoaded || s.audioOutputLoading || s.deps.AudioOutputDevices == nil {
		return
	}
	s.audioOutputLoading = true
	load := s.deps.AudioOutputDevices
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		state, err := load(ctx)
		s.update(func() {
			s.audioOutputLoading = false
			s.audioOutputLoaded = true
			if err != nil {
				s.audioOutputErr = s.briefReason(err)
				s.audioOutputAvailable = false
				return
			}
			s.audioOutputErr = ""
			s.audioOutputBackend = state.Backend
			s.audioOutputAvailable = state.Available
			s.audioOutputDevices = state.Devices
			s.audioOutputSelected = state.Selected
			s.audioOutputMessage = state.Message
		})
	}()
}

// reloadAudioOutput 强制重新枚举（切换后或设备插拔时）。
func (s *Shell) reloadAudioOutput() {
	s.audioOutputLoaded = false
	s.audioOutputErr = ""
	s.ensureAudioOutput()
}

// switchAudioOutput 切换默认输出设备并持久化；失败保持原选择并提示原因。
func (s *Shell) switchAudioOutput(id string) {
	if s.audioOutputBusy || s.deps.AudioOutputSwitch == nil {
		return
	}
	s.audioOutputBusy = true
	s.notice = ""
	switchFn := s.deps.AudioOutputSwitch
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err := switchFn(ctx, id)
		s.update(func() {
			s.audioOutputBusy = false
			if err != nil {
				s.notice = "切换输出设备失败：" + s.briefReason(err)
			} else {
				s.audioOutputSelected = id
				for i := range s.audioOutputDevices {
					s.audioOutputDevices[i].Default = s.audioOutputDevices[i].ID == id
				}
				s.notice = "已切换输出设备"
			}
			s.refresh()
		})
	}()
}

// selectedAudioOutputLabel 返回当前选中设备的展示名；设备已断开时如实提示。
func (s *Shell) selectedAudioOutputLabel() string {
	for _, d := range s.audioOutputDevices {
		if d.ID == s.audioOutputSelected {
			return d.Name
		}
	}
	if s.audioOutputSelected != "" {
		return "上次设备不可用，跟随系统默认"
	}
	return "跟随系统默认"
}

// audioOutputSection 是「音频输出」设置卡片。
func (s *Shell) audioOutputSection(c *ui.Context, k *settingsKit) {
	if s.deps.AudioOutputDevices == nil {
		return
	}
	s.ensureAudioOutput()
	k.group(c, "音频输出", func() {
		if s.audioOutputLoading && !s.audioOutputLoaded {
			k.stateRow(c, "输出设备", "检测中…")
			return
		}
		if s.audioOutputErr != "" {
			k.stateRow(c, "输出设备", "检测失败")
			ui.Text(c, "无法读取输出设备："+s.audioOutputErr+"。当前跟随系统默认输出。").
				FontSize(CaptionSize).TextColor(c.Theme().TextMuted).Wrap()
			return
		}
		if !s.audioOutputAvailable {
			k.stateRow(c, "输出设备", "跟随系统默认")
			ui.Text(c, "当前无法在应用内切换输出设备："+s.audioOutputMessage+"。").
				FontSize(CaptionSize).TextColor(c.Theme().TextMuted).Wrap()
			return
		}
		k.row(c, "输出设备", "PulseAudio/PipeWire 输出；切换后会迁移本应用的播放串流", func() {
			var btn ui.Element
			btn = settingChoose(c, s.selectedAudioOutputLabel(), func() {
				bd := btn.Bounds()
				s.openAudioOutputMenu(bd.X, bd.Y+bd.H+4)
			})
		})
		if s.audioOutputSelected != "" && !audioOutputDeviceExists(s.audioOutputDevices, s.audioOutputSelected) {
			ui.Text(c, "上次选择的设备已断开，当前跟随系统默认输出。").
				FontSize(CaptionSize).TextColor(c.Theme().TextMuted).Wrap()
		}
		if s.audioOutputMessage != "" {
			ui.Text(c, s.audioOutputMessage).FontSize(CaptionSize).TextColor(c.Theme().TextMuted).Wrap()
		}
	})
}

func audioOutputDeviceExists(devices []AudioOutputDevice, id string) bool {
	for _, d := range devices {
		if d.ID == id {
			return true
		}
	}
	return false
}

// openAudioOutputMenu 打开设备下拉菜单。
func (s *Shell) openAudioOutputMenu(x, y float32) {
	if len(s.audioOutputDevices) == 0 {
		s.notice = "没有可切换的输出设备"
		return
	}
	items := make([]cloudyMenuItem, 0, len(s.audioOutputDevices))
	for i := range s.audioOutputDevices {
		d := s.audioOutputDevices[i]
		label := d.Name
		if d.ID == s.audioOutputSelected || (s.audioOutputSelected == "" && d.Default) {
			label = "✓ " + label
		}
		id := d.ID
		items = append(items, cloudyMenuItem{Label: label, Do: func() { s.switchAudioOutput(id) }})
	}
	s.openCloudyMenu(x, y, items)
}
