//go:build !unix

package diag

// 非 unix 平台不安装 POSIX 致命信号捕获（Windows 的异常路径不同，纯 Go 侧只用
// Go panic + main 的 RecoverFrame 记录）。返回空操作以保持调用方跨平台一致。
func InstallFatalSignalHandler() func() { return func() {} }
