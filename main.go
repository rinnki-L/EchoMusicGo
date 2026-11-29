package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// app 是窗口显示的状态。M0 阶段只放占位字段；M5 线会重写 view 与状态，
// 这里只保证 window/生命周期骨架正确。
type app struct {
	title string
}

func (a *app) view(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Center().Gap(8).Padding(24).Children(func() {
		ui.Text(c, a.title).FontSize(26).Bold()
		ui.Text(c, "基础层占位界面（M0）— 正式界面由 M5 实现").TextColor(t.TextMuted)
	})
}

func main() {
	a := &app{title: "echo-music-go"}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "echo-music-go",
			Width:     480,
			Height:    360,
			MinWidth:  320,
			MinHeight: 280,
			// Opens where the user left it last time.
			StateKey: "main",
			// The window shows the interface MyGo draws, not a web page.
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
