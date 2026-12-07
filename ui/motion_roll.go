package ui

// 计数数字滚动（Cloudy ui_comments.go:147-180 的移植）：评论数 / 收藏数 /
// 待播数变化时，每一位数字像里程表一样滚到新值。MyGo v0.11.1 的
// ContentTransition{Numeric:true} 正好做这件事：只把变化的字符裁在行内
// 竖向滚动，没变的字符留在原位。这里统一成 Cloudy 的 420ms / bounce 0.15。
//
// 与 Cloudy 的差异：Cloudy 给每位字符再加 30ms 递增延迟，MyGo 的
// ContentTransition 只有一个整行弹簧，v0.11.1 没暴露逐字符延迟；这里保留
// 统一的弹簧与裁剪，不为此自绘一套会破坏文本/无障碍语义的假数字。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// rollAnimation 是计数滚动的弹簧：420ms、回弹 0.15。
var rollAnimation = ui.Animation{Spring: ui.SpringOptions{
	Duration: 420 * time.Millisecond, Bounce: 0.15,
}}

// rollCount 画一个会滚动的计数文本。label 由调用方格式化（可以是
// "1.2万"、"3" 这类混合文本，非数字字符原样显示）。动效关闭时是普通文本。
func (s *Shell) rollCount(c *ui.Context, label string, size float32, weight int, color ui.Color) ui.Element {
	t := ui.Text(c, label).FontSize(size).FontWeight(weight).TextColor(color)
	if !motionEnabled {
		return t
	}
	return t.ContentTransition(ui.ContentTransition{Numeric: true, Animation: &rollAnimation})
}
