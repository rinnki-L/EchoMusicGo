package main

import (
	"log"
	"sync/atomic"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"probe/apiutil"
	"probe/player"
	"probe/services"
	appui "probe/ui"
)

// win 用 atomic.Pointer 发布/读取：WhenReady 内 Store，后台回调的 updater 里 Load。
// 普通指针在"后台 goroutine 读 + WhenReady 写"之间是无保护的数据竞争（审查 H1）。
var win atomic.Pointer[mygo.Window]

func main() {
	client, err := apiutil.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	id := services.AnonymousIdentity()

	p := player.New()
	app := appui.New(
		services.SearchFunc(client, id),
		services.ResolveFunc(client, id),
		p,
		// 后台回调改 UI 必须走 win.Update。窗口未就绪（含 Tester 无窗口）时
		// 直接执行 fn——此时调用方即 UI 线程，无并发问题。
		func(fn func()) {
			if w := win.Load(); w != nil {
				w.Update(fn)
				return
			}
			fn()
		},
	)

	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "echo-music-go",
			Width:     960,
			Height:    640,
			MinWidth:  640,
			MinHeight: 480,
			StateKey:  "main",
			Content:   mygoui.View(appui.AppView(app)),
		})
		win.Store(w)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
