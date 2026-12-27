//go:build unix

package diag

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestFatalSignalName(t *testing.T) {
	cases := map[syscall.Signal]string{
		syscall.SIGSEGV: "SIGSEGV",
		syscall.SIGABRT: "SIGABRT",
		syscall.SIGFPE:  "SIGFPE",
		syscall.SIGILL:  "SIGILL",
		syscall.SIGBUS:  "SIGBUS",
		syscall.SIGTRAP: "SIGTRAP",
	}
	for sig, want := range cases {
		if got := fatalSignalName(sig); got != want {
			t.Errorf("fatalSignalName(%v)=%q，期望 %q", sig, got, want)
		}
	}
}

func TestRecordSignalCrash(t *testing.T) {
	withTempBase(t)
	rec, err := recordSignalCrash(syscall.SIGSEGV)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Kind != "signal" || rec.HasDump {
		t.Fatalf("记录不符: %+v", rec)
	}
	if rec.KindText() != "致命信号" {
		t.Errorf("KindText=%q", rec.KindText())
	}
	if rec.Stack == "" {
		t.Error("应包含 goroutine 摘要")
	}
	list, err := ListCrashes()
	if err != nil || len(list) != 1 || list[0].Kind != "signal" {
		t.Fatalf("ListCrashes=%+v err=%v", list, err)
	}
}

func TestInstallFatalSignalHandlerStop(t *testing.T) {
	stop := InstallFatalSignalHandler()
	stop()
	// 重复调用应幂等（sync.Once）。
	stop()
}

// 子进程真实投递 SIGABRT：应写出一条 signal 记录并以信号终止。
func TestFatalSignalHandlerSubprocess(t *testing.T) {
	if os.Getenv("DIAG_SIGNAL_CHILD") == "1" {
		baseDirOverride = os.Getenv("DIAG_SIGNAL_DIR")
		InstallFatalSignalHandler()
		_ = syscall.Kill(os.Getpid(), syscall.SIGABRT)
		// 若信号被吞/未处理，兜底退出，避免子进程继续跑测试套件。
		time.Sleep(3 * time.Second)
		os.Exit(3)
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestFatalSignalHandlerSubprocess$")
	cmd.Env = append(os.Environ(),
		"DIAG_SIGNAL_CHILD=1",
		"DIAG_SIGNAL_DIR="+dir,
	)
	err := cmd.Run()
	if err == nil {
		t.Fatal("子进程应因致命信号非零退出")
	}
	old := baseDirOverride
	baseDirOverride = dir
	defer func() { baseDirOverride = old }()
	list, lerr := ListCrashes()
	if lerr != nil {
		t.Fatal(lerr)
	}
	if len(list) != 1 || list[0].Kind != "signal" {
		t.Fatalf("子进程崩溃记录缺失或类型不对: %+v", list)
	}
}
