//go:build windows

package apiutil

import "syscall"

// connRefusedErrno 返回本平台表示「连接被拒」的 errno 值。
// Windows 的 syscall.ECONNREFUSED 是 Go 包装常量（536870934），
// 而 connectex 实际返回 Winsock WSAECONNREFUSED=10061，两者不相等。
func connRefusedErrno() []syscall.Errno {
	return []syscall.Errno{syscall.ECONNREFUSED, 10061}
}
