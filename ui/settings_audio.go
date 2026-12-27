package ui

// 音频输出设备选择：诚实标注后端不支持。
//
// 经查 MyGo v0.11.1 的 audio 输出（audio/output.go + output_{linux,darwin,
// windows}.go）：openDevice 只按平台打开「系统默认」输出——
//   - Linux：先 PulseAudio pa_simple_new(NULL,…) 用默认设备，失败退回 ALSA
//     "default" PCM；
//   - Windows：WASAPI 默认渲染端点；
//   - macOS：默认 AudioQueue 设备。
// 没有任何导出 API 能枚举设备或按名字切换（无 Device 列表、无 SetDevice）。
// 因此应用内无法提供「选择输出设备」，也不能伪造一个假下拉。这里只放一段
// 只读说明，指向系统声音设置去切换默认输出设备。若未来 MyGo 暴露设备枚举，
// 再在此接入真实选择。

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// audioOutputSection 是「音频输出」只读说明卡片（追加在设置页末尾）。
func (s *Shell) audioOutputSection(c *ui.Context, k *settingsKit) {
	k.group(c, "音频输出", func() {
		k.stateRow(c, "输出设备", "跟随系统默认")
		var hint string
		switch runtime.GOOS {
		case "linux":
			hint = "MyGo 音频后端只打开系统默认输出（PulseAudio 默认设备 / 否则 ALSA default），未暴露设备枚举与切换。请在系统声音设置里切换默认输出设备。"
		case "windows":
			hint = "MyGo 音频后端只打开系统默认输出（WASAPI 默认渲染端点），未暴露设备枚举与切换。请在系统声音设置里切换默认设备。"
		case "darwin":
			hint = "MyGo 音频后端只打开系统默认输出（AudioQueue 默认设备），未暴露设备枚举与切换。请在系统「声音」设置里切换输出设备。"
		default:
			hint = "MyGo 音频后端未暴露设备枚举与切换，只能使用系统默认输出；请在系统声音设置里切换默认设备。"
		}
		ui.Text(c, hint).FontSize(CaptionSize).TextColor(c.Theme().TextMuted).Wrap()
	})
}
