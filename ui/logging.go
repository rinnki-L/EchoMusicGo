package ui

// 把标准库 log 的输出接进结构化日志器：既有 ui/services/player/main 的
// log.Printf 无需逐处改写，就获得非阻塞落盘、级别/时间戳/组件字段与脱敏。
// 原始行仍镜像到 stderr（脱敏后），保留开发期的控制台可见性。
//
// 这里只在 ui 包 init 里接管一次；不 import ui 的 CLI 工具不受影响。
import (
	"log"

	"probe/internal/diag"
)

func init() {
	log.SetOutput(diag.StdLogWriter())
}
