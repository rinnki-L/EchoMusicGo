//go:build !windows

package apiutil

import "syscall"

func connRefusedErrno() []syscall.Errno {
	return []syscall.Errno{syscall.ECONNREFUSED}
}
