//go:build !unix

package plugin

import "os/exec"

// configureCommand 在非 Unix 平台上不做进程组处理；使用 exec 默认的
// CommandContext 取消逻辑（Kill 直接进程）。
func configureCommand(cmd *exec.Cmd) {}
