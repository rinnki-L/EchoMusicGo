// Package version 是应用版本号的唯一 Go 侧来源。
//
// VERSION 文件与 mygo.json 的 version 字段由 scripts/ci-version.py 同步写入：
// CI 打包前先算版本、再同时落盘两处，因此安装包元数据与「关于」页显示的是
// 同一个号。这里用 go:embed 把 VERSION 编进二进制，不依赖 mygo.App——
// 后者在 go test / CLI 里可能未初始化。
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var raw string

// String 返回裸版本号（如 1.2.3、0.1.0-dev.abc1234）。
func String() string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "0.1.0"
	}
	return v
}

// Display 返回界面展示用的版本串。
func Display() string { return "echo-music-go " + String() }
