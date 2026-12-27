//go:build unix

package plugin

import (
	"os/exec"
	"syscall"
)

// configureCommand 让超时能强杀整个进程组：插件脚本常会 fork 子进程（sh→sleep），
// 只 kill 直接进程会留下孤儿并让 Wait 卡在子进程持有的管道上。
func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		// 负 pid 表示向整个进程组发信号。
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
