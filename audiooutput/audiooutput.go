// Package audiooutput 在 Linux 上枚举与切换系统音频输出设备。
//
// MyGo v0.11.1 的 audio 输出只打开系统默认设备（Linux 先 PulseAudio
// pa_simple_new(NULL,…)，失败退回 ALSA "default" PCM），没有导出设备枚举/
// 切换 API。本包用命令行工具补齐这一能力（纯 Go、无 cgo）：
//
//   - PulseAudio / PipeWire 的 pulse 兼容层：pactl list short sinks 枚举，
//     pactl set-default-sink 切换，并把本进程的 sink-input 迁到新设备；
//   - 只有 PipeWire 工具时：wpctl status 枚举、wpctl set-default 切换；
//   - 都没有（例如纯 ALSA）：可用性=false，调用方显示「跟随系统默认」并
//     诚实说明无法在运行时切换，不伪造设备列表。
//
// 所有外部命令都通过 Runner 注入，测试用假实现，不碰真实声卡。
package audiooutput

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	errDeviceRequired = errors.New("audiooutput: 需要输出设备")
	errNoBackend      = errors.New("audiooutput: 未检测到可切换的 PulseAudio/PipeWire")
	errUnknownDevice  = errors.New("audiooutput: 输出设备不存在或已断开")
)

// Device 是一个可切换的输出设备。ID 是后端原生标识（pactl sink name /
// wpctl node id），Name 是展示名。
type Device struct {
	ID      string
	Name    string
	Default bool
}

// State 是一次设备枚举快照。Available=false 时 Devices 应为空，Message
// 给出可读原因（例如未检测到 PulseAudio/PipeWire）。
type State struct {
	Backend   string // pulse | pipewire | none
	Available bool
	Devices   []Device
	Message   string
}

// Runner 执行一个外部命令并返回 stdout。测试注入假实现。
type Runner interface {
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

func (execRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	return commandOutput(ctx, name, args...)
}

// Manager 是音频输出设备管理器。appName 用于识别本进程的 pulse sink-input。
type Manager struct {
	runner  Runner
	appName string
}

// New 返回使用真实命令的管理器；appName 取当前可执行文件名，与 MyGo
// pa_simple_new 的 application.name 一致。
func New() *Manager {
	name := "echomusic"
	if exe, err := os.Executable(); err == nil {
		if base := strings.TrimSpace(filepath.Base(exe)); base != "" && base != "." {
			name = base
		}
	}
	return NewWithRunner(execRunner{}, name)
}

// NewWithRunner 返回注入命令执行器的管理器，供测试/嵌入使用。
func NewWithRunner(r Runner, appName string) *Manager {
	return &Manager{runner: r, appName: strings.TrimSpace(appName)}
}

// Snapshot 枚举当前可切换设备。非 Linux 或没有 pulse/pipewire 时返回
// Available=false（不是错误）：调用方应回退到系统默认输出并诚实提示。
func (m *Manager) Snapshot(ctx context.Context) (State, error) {
	if runtime.GOOS != "linux" {
		return State{Backend: "none", Message: "当前平台仅支持系统默认输出"}, nil
	}
	if m == nil || m.runner == nil {
		return State{Backend: "none", Message: "未接入音频设备查询"}, nil
	}
	// pactl 同时覆盖 PulseAudio 与 PipeWire 的 pulse 兼容层。
	if _, err := m.runner.Output(ctx, "pactl", "info"); err == nil {
		return m.snapshotPactl(ctx)
	}
	if out, err := m.runner.Output(ctx, "wpctl", "status"); err == nil {
		devices := parseWpctlSinks(out)
		return State{
			Backend:   "pipewire",
			Available: true,
			Devices:   devices,
			Message:   wpctlMessage(devices),
		}, nil
	}
	return State{
		Backend: "none",
		Message: "未检测到 PulseAudio/PipeWire，跟随系统默认输出（ALSA default）",
	}, nil
}

// Switch 把默认输出切到 id，并尽力把本进程已存在的 pulse 串流迁过去。
// 设备必须出现在当前快照里；未知 id 直接报错，不执行任意命令。
func (m *Manager) Switch(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errDeviceRequired
	}
	if m == nil || m.runner == nil {
		return errNoBackend
	}
	state, err := m.Snapshot(ctx)
	if err != nil {
		return err
	}
	if !state.Available {
		return errNoBackend
	}
	found := false
	for _, d := range state.Devices {
		if d.ID == id {
			found = true
			break
		}
	}
	if !found {
		return errUnknownDevice
	}
	switch state.Backend {
	case "pulse":
		return m.switchPactl(ctx, id)
	case "pipewire":
		_, err := m.runner.Output(ctx, "wpctl", "set-default", id)
		return err
	default:
		return errNoBackend
	}
}

func wpctlMessage(devices []Device) string {
	if len(devices) == 0 {
		return "PipeWire 没有可切换的输出节点，跟随系统默认输出"
	}
	return ""
}

// Ensure 在启动时恢复上次选择的设备：设备存在且当前不是默认才切换；
// 设备已断开或无后端时保持系统默认（不报错、不阻塞启动）。
func (m *Manager) Ensure(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	state, err := m.Snapshot(ctx)
	if err != nil || !state.Available {
		return err
	}
	for _, d := range state.Devices {
		if d.ID == id {
			if d.Default {
				return nil
			}
			return m.Switch(ctx, id)
		}
	}
	return nil
}

// trimCommandError 只保留简短原因，不把完整命令行/路径带进日志或 UI。
func trimCommandError(err error) string {
	if err == nil {
		return ""
	}
	text := strings.TrimSpace(err.Error())
	if len(text) > 160 {
		text = text[:160] + "…"
	}
	return text
}
