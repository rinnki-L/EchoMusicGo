//go:build e2e

package main

// 仅 e2e 构建引入 MyGo 的 automation 插件：它在进程内监听
// MYGO_AUTOMATION 指定的 Unix socket，让 mygo-automation 读取元素树并注入
// 指针/键盘/文本，用于 Wayland 下没有 ydotool/wtype 时的真窗验收。
//
// 默认构建（go build / go test / go tool mygo dev）不含本文件，插件不会
// 进入二进制，零影响。用法见 tools/e2e/README.md。
import _ "github.com/egoist/mygo/plugins/automation"
