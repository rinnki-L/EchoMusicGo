package ui

// 三态视图的公共渲染：加载中 / 错误 / 空 / 未接线 / 未开始。
//
// 改造前这些文案散落在 16 处手写 switch 与 7 处 stateMessage + 内联 ui.Text
// 里。这里收敛为一个组件：默认文案由 stateMessage 给出（保持原有措辞），
// 个别区块可传 stateViewText 覆盖，避免为了统一而改动帧测试断言的文本子串。
//
// 所有状态文字都通过 ui.Text 发出——MyGo 会把它登记为无障碍 label，
// Tester.HasText/Find 依赖这一点；状态视图不带 Tooltip（改造前也没有）。

import (
	"github.com/egoist/mygo/ui"
)

// stateViewText 是可选文案覆盖。零值字段表示沿用 stateMessage 的默认文案；
// errorMsg / unavailable 由调用方拼好完整文本，不再二次包装。
type stateViewText struct {
	loading     string
	errorMsg    string
	unavailable string
	idle        string
}

// stateView 画三态视图，返回 true 表示它已接管渲染，调用方应直接 return。
//
//	st        : 页面/区块状态（searchState）
//	errText   : 简要错误原因（不写 URL / token / 签名，与 apierr 纪律一致）
//	emptyText : 空态文案
//	custom    : 可选文案覆盖，保留各区块原有措辞
func stateView(c *ui.Context, st searchState, errText, emptyText string, custom ...stateViewText) bool {
	msg, show := stateMessage(st, errText, emptyText)
	if !show {
		return false
	}
	var x stateViewText
	if len(custom) > 0 {
		x = custom[0]
	}
	switch st {
	case stateLoading:
		if x.loading != "" {
			msg = x.loading
		}
	case stateError:
		if x.errorMsg != "" {
			msg = x.errorMsg
		}
	case stateUnavailable:
		if x.unavailable != "" {
			msg = x.unavailable
		}
	case stateIdle:
		if x.idle != "" {
			msg = x.idle
		}
	}
	ui.Text(c, msg).TextColor(c.Theme().TextMuted).FontSize(CaptionSize).Wrap()
	return true
}
