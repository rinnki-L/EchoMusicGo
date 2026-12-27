package plugin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// writeScript 在 dir 下写一个可执行的 /bin/sh 脚本，供 runner 测试使用。
func writeScript(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatalf("写脚本失败: %v", err)
	}
}

func requireUnix(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("子进程脚本测试仅限 Unix")
	}
}

func TestRunnerSuccess(t *testing.T) {
	requireUnix(t)
	dir := t.TempDir()
	writeScript(t, dir, "ok.sh", `printf 'hello-out'; printf 'hello-err' >&2; exit 0`)
	res, err := (Runner{}).run(context.Background(), dir, CommandSpec{Path: "ok.sh"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.ExitCode != 0 || res.Stdout != "hello-out" || res.Stderr != "hello-err" {
		t.Fatalf("结果不符: %+v", res)
	}
	if res.TimedOut {
		t.Fatal("不应超时")
	}
}

func TestRunnerNonZeroExit(t *testing.T) {
	requireUnix(t)
	dir := t.TempDir()
	writeScript(t, dir, "exit.sh", `printf 'bye'; exit 3`)
	res, err := (Runner{}).run(context.Background(), dir, CommandSpec{Path: "exit.sh"})
	if err != nil {
		t.Fatalf("非零退出不应返回 error: %v", err)
	}
	if res.ExitCode != 3 {
		t.Fatalf("退出码应为 3，实际 %d", res.ExitCode)
	}
}

func TestRunnerTimeout(t *testing.T) {
	requireUnix(t)
	dir := t.TempDir()
	writeScript(t, dir, "slow.sh", `/bin/sleep 5`)
	start := time.Now()
	res, err := (Runner{Timeout: 200 * time.Millisecond}).run(context.Background(), dir, CommandSpec{Path: "slow.sh"})
	if err != nil {
		t.Fatalf("超时不应返回 error: %v", err)
	}
	if !res.TimedOut {
		t.Fatal("应标记超时")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("超时未被及时强杀，耗时 %v", elapsed)
	}
}

func TestRunnerOutputCap(t *testing.T) {
	requireUnix(t)
	dir := t.TempDir()
	writeScript(t, dir, "flood.sh", `i=0; while [ $i -lt 2000 ]; do printf '0123456789'; i=$((i+1)); done`)
	res, err := (Runner{MaxOutput: 1024}).run(context.Background(), dir, CommandSpec{Path: "flood.sh"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(res.Stdout) > 1024 {
		t.Fatalf("输出应被截断到 1024，实际 %d", len(res.Stdout))
	}
}

func TestRunnerEnvAllowlist(t *testing.T) {
	requireUnix(t)
	t.Setenv("SECRET_TOKEN", "leak-me")
	dir := t.TempDir()
	// 打印两段：非白名单变量应为空，PATH 应存在。
	writeScript(t, dir, "env.sh", `printf '%s|%s' "$SECRET_TOKEN" "$PATH"`)
	res, err := (Runner{}).run(context.Background(), dir, CommandSpec{Path: "env.sh"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	parts := strings.SplitN(res.Stdout, "|", 2)
	if len(parts) != 2 {
		t.Fatalf("输出格式异常: %q", res.Stdout)
	}
	if parts[0] != "" {
		t.Fatalf("非白名单环境变量泄漏: %q", parts[0])
	}
	if parts[1] == "" {
		t.Fatal("PATH 应在白名单内")
	}
}

func TestRunActionPermissionGate(t *testing.T) {
	requireUnix(t)
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := Manifest{
		Schema:      SchemaVersion,
		ID:          "com.example.cmd",
		Name:        "命令插件",
		Version:     "1.0.0",
		Permissions: []string{string(PermProcess)},
		Actions: []Action{{
			ID: "run", Label: "运行", Kind: ActionCommand,
			Command: &CommandSpec{Path: "run.sh", TimeoutMS: 2000},
		}},
	}
	writePlugin(t, src, m)
	writeScript(t, src, "run.sh", `printf 'ran'`)

	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	// 未授权 → 拒绝运行。
	if _, err := mgr.RunAction(context.Background(), m.ID, "run"); err == nil {
		t.Fatal("未授权时 RunAction 应失败")
	}
	// 授权并启用后可运行。
	if err := mgr.SetPermissions(m.ID, []string{string(PermProcess)}); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(m.ID, true); err != nil {
		t.Fatalf("启用: %v", err)
	}
	res, err := mgr.RunAction(context.Background(), m.ID, "run")
	if err != nil {
		t.Fatalf("RunAction: %v", err)
	}
	if res.Stdout != "ran" {
		t.Fatalf("输出不符: %+v", res)
	}
}

func TestRunActionRejectsBuiltin(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(t.TempDir(), "src")
	m := validManifest()
	writePlugin(t, src, m)
	mgr, _ := OpenManager(root)
	if _, err := mgr.InstallDir(src); err != nil {
		t.Fatalf("安装: %v", err)
	}
	if err := mgr.SetPermissions(m.ID, m.Permissions); err != nil {
		t.Fatalf("授权: %v", err)
	}
	if err := mgr.SetEnabled(m.ID, true); err != nil {
		t.Fatalf("启用: %v", err)
	}
	if _, err := mgr.RunAction(context.Background(), m.ID, "open_plugins"); err == nil {
		t.Fatal("builtin 动作不应经 RunAction 运行")
	}
}
