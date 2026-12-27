package audiooutput

import (
	"regexp"
	"strings"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// wpctlSinkPattern 匹配 wpctl status 的 Sinks 区块条目，例如：
//
//	│  *   48. Built-in Audio Analog Stereo        [vol: 0.40]
//	│      52. USB Audio                           [vol: 0.65]
var wpctlSinkPattern = regexp.MustCompile(`^[\s│├└─]*(?:\*\s*)?(\d+)\.\s+(.+?)(?:\s+\[vol:|\s*$)`)

// parseWpctlSinks 从 `wpctl status` 提取 Sinks 区块。区块从含 "Sinks:" 的
// 行开始，遇到下一个顶层分组（Sources/Filters/Streams/Video/...）结束。
func parseWpctlSinks(raw []byte) []Device {
	text := ansiPattern.ReplaceAllString(string(raw), "")
	inSinks := false
	var out []Device
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inSinks {
			if trimmed == "Sinks:" || strings.HasSuffix(trimmed, " Sinks:") {
				inSinks = true
			}
			continue
		}
		if trimmed == "" {
			continue
		}
		// 下一个顶层分组。
		if isWpctlSectionHeader(trimmed) {
			break
		}
		m := wpctlSinkPattern.FindStringSubmatch(trimmed)
		if m == nil {
			continue
		}
		name := strings.TrimSpace(m[2])
		if name == "" {
			continue
		}
		star := strings.Contains(strings.SplitN(trimmed, ".", 2)[0], "*")
		out = append(out, Device{ID: m[1], Name: name, Default: star})
	}
	return out
}

func isWpctlSectionHeader(trimmed string) bool {
	for _, header := range []string{"Sources:", "Filters:", "Streams:", "Video:", "Settings:", "Clients:", "Devices:"} {
		if trimmed == header || strings.HasSuffix(trimmed, " "+header) {
			return true
		}
	}
	return false
}
