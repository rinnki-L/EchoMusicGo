//go:build unix

package diag

// 致命信号捕获：把 SIGSEGV/SIGABRT/SIGFPE/SIGILL/SIGBUS/SIGTRAP 落一条最小
// crash 记录（时间 + 信号名 + All-goroutine 摘要，均脱敏），随后恢复默认处理并
// 重新投递信号，让进程按原样终止（不假装恢复、不吞崩溃）。
//
// 明确边界：本仓库是纯 Go（无 cgo）。真实内存故障（如空指针）会先被 Go runtime
// 转成 panic，走 main 的 RecoverFrame/defer 记录，而不是落到这里的 signal.Notify；
// 这里覆盖「外部投递的致命信号」。不引入原生 minidump（那需要 cgo/Crashpad）。
//
// 对照上游 b46fd2f services/logging/CrashDiagnostics（recordFatal/信号路径），
// 但不复刻 Qt/Crashpad 的原生转储，只保留最小可读摘要。

import (
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
)

// fatalSignals 是需要捕获的致命信号集合（unix）。
var fatalSignals = []os.Signal{
	syscall.SIGSEGV, syscall.SIGABRT, syscall.SIGFPE,
	syscall.SIGILL, syscall.SIGBUS, syscall.SIGTRAP,
}

// fatalSignalName 返回信号的稳定规范名（不依赖平台英文描述）。
func fatalSignalName(sig os.Signal) string {
	switch sig {
	case syscall.SIGSEGV:
		return "SIGSEGV"
	case syscall.SIGABRT:
		return "SIGABRT"
	case syscall.SIGFPE:
		return "SIGFPE"
	case syscall.SIGILL:
		return "SIGILL"
	case syscall.SIGBUS:
		return "SIGBUS"
	case syscall.SIGTRAP:
		return "SIGTRAP"
	}
	return sig.String()
}

// recordSignalCrash 抓取所有 goroutine 摘要并写一条 kind=signal 的崩溃记录。
// 凭据/路径脱敏由 RecordCrash 统一负责。
func recordSignalCrash(sig os.Signal) (CrashRecord, error) {
	buf := make([]byte, 128*1024)
	n := runtime.Stack(buf, true)
	return RecordCrash("signal", "致命信号: "+fatalSignalName(sig), string(buf[:n]))
}

// InstallFatalSignalHandler 安装致命信号捕获，返回注销函数。生产在 main 入口
// 调用一次；测试可用返回的 stop 注销。
func InstallFatalSignalHandler() func() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, fatalSignals...)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-ch:
			_, _ = recordSignalCrash(sig)
			// 恢复默认处理并重新投递，保留「以信号终止 / core dump」语义。
			signal.Reset(sig)
			if s, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(os.Getpid(), s)
			}
			// 兜底：重投未致死的平台直接退出，避免带病继续跑。
			os.Exit(2)
		case <-done:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			signal.Stop(ch)
			close(done)
		})
	}
}
