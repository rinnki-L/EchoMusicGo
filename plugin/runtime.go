package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultTimeout / DefaultMaxOutput 是子进程运行的兜底限制。
const (
	DefaultTimeout   = 5 * time.Second
	DefaultMaxOutput = 64 * 1024
)

// Result 是一次子进程运行的脱敏结果：只保留退出码与截断后的输出，绝不含环境
// 变量、路径签名等凭证类信息。
type Result struct {
	ExitCode int
	Stdout   string
	Stderr   string
	TimedOut bool
}

// Runner 以子进程方式运行插件自带的可执行文件。这是本仓库对「携带代码的插件」
// 的唯一受控通道：进程边界隔离内存、不经 shell（无注入）、限定工作目录、超时强杀、
// 输出截断、环境变量白名单。它不能也不应被当作与声明式插件同级的常用路径。
type Runner struct {
	Timeout   time.Duration
	MaxOutput int
}

// run 在 workDir 下运行 spec 描述的命令。
func (r Runner) run(ctx context.Context, workDir string, spec CommandSpec) (Result, error) {
	return r.runWithEnv(ctx, workDir, spec, nil)
}

// runWithEnv 在 run 基础上附加受控环境变量（如 ECHO_PLUGIN_DATA）。
func (r Runner) runWithEnv(ctx context.Context, workDir string, spec CommandSpec, extraEnv map[string]string) (Result, error) {
	rel := filepath.FromSlash(strings.TrimSpace(spec.Path))
	if rel == "" {
		return Result{}, errors.New("plugin: 命令路径为空")
	}
	exe := filepath.Join(workDir, rel)
	if !isSubdir(workDir, exe) {
		return Result{}, errors.New("plugin: 命令路径越界")
	}

	timeout := time.Duration(spec.TimeoutMSOrDefault()) * time.Millisecond
	if r.Timeout > 0 && r.Timeout < timeout {
		timeout = r.Timeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(cctx, exe, spec.Args...)
	cmd.Dir = workDir
	cmd.Env = pluginEnv(extraEnv)
	// 超时后强制结束整个进程组，并给残留 I/O 一点收尾时间。
	configureCommand(cmd)
	cmd.WaitDelay = 500 * time.Millisecond

	maxOut := r.MaxOutput
	if maxOut <= 0 {
		maxOut = DefaultMaxOutput
	}
	stdout := &cappedBuffer{limit: maxOut}
	stderr := &cappedBuffer{limit: maxOut}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()
	res := Result{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}
	if err != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			res.TimedOut = true
			return res, nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// 非零退出属于正常结果，由调用方据 ExitCode 判定。
			return res, nil
		}
		return res, fmt.Errorf("plugin: 运行命令失败: %w", err)
	}
	return res, nil
}

// pluginEnv 构造子进程环境变量白名单：不透传宿主的全部环境，避免泄漏凭证。
func pluginEnv(extra map[string]string) []string {
	allow := []string{"PATH", "HOME", "LANG", "LC_ALL", "TMPDIR", "XDG_RUNTIME_DIR", "DISPLAY", "WAYLAND_DISPLAY"}
	env := []string{"ECHO_PLUGIN=1"}
	for _, k := range allow {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	keys := make([]string, 0, len(extra))
	for key := range extra {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		env = append(env, key+"="+extra[key])
	}
	return env
}

// cappedBuffer 是带上限的字节缓冲：超过上限后丢弃后续内容（不向进程报错）。
type cappedBuffer struct {
	buf   []byte
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	room := b.limit - len(b.buf)
	if room > 0 {
		if len(p) <= room {
			b.buf = append(b.buf, p...)
		} else {
			b.buf = append(b.buf, p[:room]...)
		}
	}
	// 始终返回 len(p)：向上游报告「已消费」，避免进程因写失败提前退出。
	return len(p), nil
}

func (b *cappedBuffer) String() string { return string(b.buf) }

// RunAction 运行某插件的一个 command 动作。要求插件处于活动态，且动作是
// command 类、已授予 process.execute 权限。builtin 动作不在此处理（由 UI 解释）。
func (m *Manager) RunAction(ctx context.Context, pluginID, actionID string) (Result, error) {
	e, ok := m.Get(pluginID)
	if !ok {
		return Result{}, ErrNotFound
	}
	if !e.Active() {
		return Result{}, fmt.Errorf("plugin: 插件未启用或权限未授权")
	}
	var action Action
	found := false
	for _, a := range e.Manifest.Actions {
		if a.ID == actionID {
			action = a
			found = true
			break
		}
	}
	if !found {
		return Result{}, fmt.Errorf("plugin: 未找到动作 %q", actionID)
	}
	if action.Kind != ActionCommand || action.Command == nil {
		return Result{}, fmt.Errorf("plugin: 动作 %q 不是可运行的命令", actionID)
	}
	if !e.HasPermission(string(PermProcess)) {
		return Result{}, fmt.Errorf("plugin: 未授予 %s 权限", PermProcess)
	}
	var extraEnv map[string]string
	if e.HasPermission(string(PermStorage)) {
		dir := filepath.Join(m.root, dataDirName, pluginID)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return Result{}, fmt.Errorf("plugin: 创建插件数据目录失败: %w", err)
		}
		extraEnv = map[string]string{"ECHO_PLUGIN_DATA": dir}
	}
	return (Runner{}).runWithEnv(ctx, e.Dir, *action.Command, extraEnv)
}
