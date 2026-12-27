package audiooutput

import (
	"context"
	"fmt"
	"strings"
)

// snapshotPactl 读取 pactl 的 sink 列表。pactl 在 PipeWire 上同样可用，
// Backend 仍记为 pulse（用户可见名称是 PulseAudio/PipeWire 兼容层）。
func (m *Manager) snapshotPactl(ctx context.Context) (State, error) {
	short, err := m.runner.Output(ctx, "pactl", "list", "short", "sinks")
	if err != nil {
		return State{}, fmt.Errorf("audiooutput: 读取输出设备失败")
	}
	long, _ := m.runner.Output(ctx, "pactl", "list", "sinks")
	defaultName := ""
	if out, err := m.runner.Output(ctx, "pactl", "get-default-sink"); err == nil {
		defaultName = strings.TrimSpace(string(out))
	}
	if defaultName == "" {
		if info, err := m.runner.Output(ctx, "pactl", "info"); err == nil {
			defaultName = parsePactlDefaultSink(info)
		}
	}
	devices := parsePactlSinks(short, long, defaultName)
	return State{
		Backend:   "pulse",
		Available: true,
		Devices:   devices,
		Message:   pactlMessage(devices),
	}, nil
}

func pactlMessage(devices []Device) string {
	if len(devices) == 0 {
		return "PulseAudio/PipeWire 没有可切换的输出设备，跟随系统默认输出"
	}
	return ""
}

// switchPactl 切换默认 sink，并把本进程的 sink-input 迁到新设备。迁移是
// 尽力而为：部分 PulseAudio 版本在默认 sink 变更后不会自动迁移已存在串流。
func (m *Manager) switchPactl(ctx context.Context, id string) error {
	if _, err := m.runner.Output(ctx, "pactl", "set-default-sink", id); err != nil {
		return fmt.Errorf("audiooutput: 切换默认输出失败: %s", trimCommandError(err))
	}
	inputs, err := m.runner.Output(ctx, "pactl", "list", "sink-inputs")
	if err != nil {
		return nil // 默认输出已切换；没有迁移能力也不影响下一次播放。
	}
	for _, index := range parsePactlOwnSinkInputs(inputs, m.appName) {
		_, _ = m.runner.Output(ctx, "pactl", "move-sink-input", index, id)
	}
	return nil
}

// parsePactlSinks 把 `pactl list short sinks` 与 `pactl list sinks` 合并成
// 设备列表。short 每行：id<TAB>name<TAB>driver<TAB>spec<TAB>state。
// 展示名优先用 long 的 Description，缺失时回退 name。
func parsePactlSinks(short, long []byte, defaultName string) []Device {
	descriptions := parsePactlDescriptions(long)
	var out []Device
	for _, line := range strings.Split(string(short), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 {
			fields = strings.Fields(line)
		}
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSpace(fields[1])
		if name == "" {
			continue
		}
		label := descriptions[name]
		if label == "" {
			label = name
		}
		out = append(out, Device{ID: name, Name: label, Default: name == defaultName})
	}
	return out
}

// parsePactlDescriptions 从 `pactl list sinks` 的块里取 Name → Description。
func parsePactlDescriptions(long []byte) map[string]string {
	out := make(map[string]string)
	var name, desc string
	flush := func() {
		if name != "" && desc != "" {
			out[name] = desc
		}
		name, desc = "", ""
	}
	for _, line := range strings.Split(string(long), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "Sink #"):
			flush()
		case strings.HasPrefix(trimmed, "Name: "):
			name = strings.TrimSpace(strings.TrimPrefix(trimmed, "Name: "))
		case strings.HasPrefix(trimmed, "Description: "):
			desc = strings.TrimSpace(strings.TrimPrefix(trimmed, "Description: "))
		}
	}
	flush()
	return out
}

// parsePactlDefaultSink 从 `pactl info` 的 "Default Sink: xxx" 行取默认设备，
// 兼容不支持 `pactl get-default-sink` 的旧版本。
func parsePactlDefaultSink(info []byte) string {
	for _, line := range strings.Split(string(info), "\n") {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "Default Sink:"); ok {
			return strings.TrimSpace(after)
		}
	}
	return ""
}

// parsePactlOwnSinkInputs 找出本进程的 sink-input 编号。匹配
// application.name 或 application.process.binary 与 appName 相等/包含。
func parsePactlOwnSinkInputs(raw []byte, appName string) []string {
	appName = strings.ToLower(strings.TrimSpace(appName))
	if appName == "" {
		return nil
	}
	var out []string
	var index string
	matched := false
	flush := func() {
		if index != "" && matched {
			out = append(out, index)
		}
		index, matched = "", false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "Sink Input #"):
			flush()
			index = strings.TrimSpace(strings.TrimPrefix(trimmed, "Sink Input #"))
		case strings.HasPrefix(trimmed, "application.name = "):
			if strings.Contains(strings.ToLower(unquotePactl(trimmed)), appName) {
				matched = true
			}
		case strings.HasPrefix(trimmed, "application.process.binary = "):
			if strings.Contains(strings.ToLower(unquotePactl(trimmed)), appName) {
				matched = true
			}
		}
	}
	flush()
	return out
}

func unquotePactl(line string) string {
	_, value, _ := strings.Cut(line, "=")
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"`)
	return value
}
