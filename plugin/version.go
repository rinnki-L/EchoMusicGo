package plugin

import (
	"fmt"
	"strconv"
	"strings"
)

// VersionRange 是插件依赖使用的版本约束：空格分隔的比较式交集，例如
// ">=1.0.0 <2.0.0"。只支持 SDK v1 的显式比较式，不实现 npm 的 ^ / ~ / || 等语法；
// 遇到未知语法直接判为无效（fail closed），绝不忽略约束。
type VersionRange struct {
	raw         string
	constraints []versionConstraint
}

type versionConstraint struct {
	op      string
	version semVersion
}

type semVersion struct {
	major int
	minor int
	patch int
}

// ParseVersionRange 解析版本约束。空串、未知操作符、缺段版本号都是错误。
func ParseVersionRange(raw string) (VersionRange, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return VersionRange{}, fmt.Errorf("版本约束不能为空")
	}
	parts := strings.Fields(text)
	constraints := make([]versionConstraint, 0, len(parts))
	for _, part := range parts {
		op, versionText := splitConstraint(part)
		if op == "" && versionText == "" {
			return VersionRange{}, fmt.Errorf("无法解析版本约束 %q", part)
		}
		version, ok := parseStrictVersion(versionText)
		if !ok {
			return VersionRange{}, fmt.Errorf("版本号 %q 必须是 x.y.z 形式", versionText)
		}
		constraints = append(constraints, versionConstraint{op: op, version: version})
	}
	if len(constraints) == 0 {
		return VersionRange{}, fmt.Errorf("版本约束不能为空")
	}
	return VersionRange{raw: strings.Join(parts, " "), constraints: constraints}, nil
}

// splitConstraint 把 ">=1.2.3" 拆成操作符与版本号。无操作符等价于 "="。
func splitConstraint(part string) (op, version string) {
	for _, candidate := range []string{">=", "<=", ">", "<", "="} {
		if strings.HasPrefix(part, candidate) {
			return candidate, strings.TrimSpace(strings.TrimPrefix(part, candidate))
		}
	}
	return "=", part
}

// parseStrictVersion 只接受三段十进制数字（不接受预发布/构建后缀）。
func parseStrictVersion(text string) (semVersion, bool) {
	parts := strings.Split(text, ".")
	if len(parts) != 3 {
		return semVersion{}, false
	}
	values := make([]int, 3)
	for i, part := range parts {
		if part == "" || len(part) > 18 {
			return semVersion{}, false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return semVersion{}, false
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return semVersion{}, false
		}
		values[i] = n
	}
	return semVersion{major: values[0], minor: values[1], patch: values[2]}, true
}

// parseVersionParts 解析插件自身版本号。插件版本允许带 "-beta.1"/"+build" 后缀，
// 比较时只看数字核心（与上游 QVersionNumber 的语义一致）。
func parseVersionParts(text string) (semVersion, bool) {
	core := strings.TrimSpace(text)
	if i := strings.IndexAny(core, "-+"); i >= 0 {
		core = core[:i]
	}
	return parseStrictVersion(core)
}

func compareSemVersion(a, b semVersion) int {
	switch {
	case a.major != b.major:
		if a.major < b.major {
			return -1
		}
		return 1
	case a.minor != b.minor:
		if a.minor < b.minor {
			return -1
		}
		return 1
	case a.patch != b.patch:
		if a.patch < b.patch {
			return -1
		}
		return 1
	}
	return 0
}

// CompareVersions 比较两个插件版本号（只看数字核心，忽略 -beta/+build）。
// ok=false 表示任一侧无法解析。
func CompareVersions(a, b string) (cmp int, ok bool) {
	va, oka := parseVersionParts(a)
	vb, okb := parseVersionParts(b)
	if !oka || !okb {
		return 0, false
	}
	return compareSemVersion(va, vb), true
}

// String 返回规范化后的约束文本。
func (r VersionRange) String() string { return r.raw }

// Matches 报告 version 是否满足全部比较式。无法解析的版本一律不匹配。
func (r VersionRange) Matches(version string) bool {
	if len(r.constraints) == 0 {
		return false
	}
	actual, ok := parseVersionParts(version)
	if !ok {
		return false
	}
	for _, c := range r.constraints {
		cmp := compareSemVersion(actual, c.version)
		switch c.op {
		case ">=":
			if cmp < 0 {
				return false
			}
		case "<=":
			if cmp > 0 {
				return false
			}
		case ">":
			if cmp <= 0 {
				return false
			}
		case "<":
			if cmp >= 0 {
				return false
			}
		case "=":
			if cmp != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// ValidVersionRange 报告约束文本是否合法。
func ValidVersionRange(raw string) bool {
	_, err := ParseVersionRange(raw)
	return err == nil
}

// VersionMatches 是依赖解析用的便捷函数：约束合法且版本满足时返回 true。
func VersionMatches(constraint, version string) bool {
	parsed, err := ParseVersionRange(constraint)
	if err != nil {
		return false
	}
	return parsed.Matches(version)
}
