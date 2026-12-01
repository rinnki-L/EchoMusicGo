// Package opencc 是纯 Go 的简繁转换引擎，对齐上游 crates/echo-opencc（基于 OpenCC）。
//
// 内置 OpenCC 词典（Apache-2.0，见 dicts/LICENSE，取自 BYVoid/OpenCC 固定
// revision 8cf737a4），并提供与上游一致的多档 profile：
//
//	s2t / t2s / s2tw / s2hk / s2t-variants
//
// 转换采用「最长匹配」扫描：每档 profile 是若干词典的有序串接，逐段应用。
// 纯函数、无网络/文件/全局可变状态；词典只读，进程启动惰性解析一次。
package opencc

import (
	"embed"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed dicts/*.txt
var dictFS embed.FS

type entry struct {
	key []rune
	val string
}

type dictionary struct {
	byFirst map[rune][]entry // 按 key 长度降序，保证最长匹配
}

var (
	once  sync.Once
	dicts map[string]*dictionary
)

func loadAll() {
	dicts = map[string]*dictionary{}
	for _, name := range []string{
		"STCharacters.txt", "STPhrases.txt", "TSCharacters.txt", "TSPhrases.txt",
		"TWVariants.txt", "TWPhrases.txt", "HKVariants.txt", "HKPhrases.txt",
		"TWVariantsRev.txt", "TWVariantsRevPhrases.txt",
	} {
		dicts[name] = parseDict(name)
	}
}

func parseDict(name string) *dictionary {
	raw, err := dictFS.ReadFile("dicts/" + name)
	if err != nil {
		panic("opencc: 缺内置词典 " + name + ": " + err.Error())
	}
	d := &dictionary{byFirst: map[rune][]entry{}}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 || key == "" {
			continue
		}
		kr := []rune(key)
		d.byFirst[kr[0]] = append(d.byFirst[kr[0]], entry{key: kr, val: fields[0]})
	}
	for r := range d.byFirst {
		list := d.byFirst[r]
		sort.SliceStable(list, func(i, j int) bool { return len(list[i].key) > len(list[j].key) })
		d.byFirst[r] = list
	}
	return d
}

// merge 把多个词典合并成一个（用于一个 profile 阶段同时应用 characters 与 phrases）。
// 冲突时先加入者优先（phrases 先于 characters 加入，保证短语优先）。
func merge(names ...string) *dictionary {
	out := &dictionary{byFirst: map[rune][]entry{}}
	seen := map[string]bool{}
	for _, name := range names {
		d := dicts[name]
		for r, list := range d.byFirst {
			for _, e := range list {
				key := string(e.key)
				if seen[key] {
					continue
				}
				seen[key] = true
				out.byFirst[r] = append(out.byFirst[r], e)
			}
		}
	}
	for r := range out.byFirst {
		list := out.byFirst[r]
		sort.SliceStable(list, func(i, j int) bool { return len(list[i].key) > len(list[j].key) })
		out.byFirst[r] = list
	}
	return out
}

func (d *dictionary) convert(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i := 0; i < len(runes); {
		matched := false
		for _, e := range d.byFirst[runes[i]] {
			if i+len(e.key) <= len(runes) && runesEqual(runes[i:i+len(e.key)], e.key) {
				b.WriteString(e.val)
				i += len(e.key)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteRune(runes[i])
			i++
		}
	}
	return b.String()
}

func runesEqual(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Profiles 返回支持的 profile。
func Profiles() []string {
	return []string{"s2t", "t2s", "s2tw", "s2hk", "s2t-variants"}
}

// Convert 按 profile 转换文本。空 profile 视为不转换（原样返回）。
func Convert(text, profile string) (string, error) {
	if profile == "" {
		return text, nil
	}
	once.Do(loadAll)
	switch profile {
	case "s2t":
		return merge("STPhrases.txt", "STCharacters.txt").convert(text), nil
	case "t2s":
		return merge("TSPhrases.txt", "TSCharacters.txt").convert(text), nil
	case "s2tw":
		out := merge("STPhrases.txt", "STCharacters.txt").convert(text)
		return merge("TWPhrases.txt", "TWVariants.txt").convert(out), nil
	case "s2hk":
		out := merge("STPhrases.txt", "STCharacters.txt").convert(text)
		return merge("HKPhrases.txt", "HKVariants.txt").convert(out), nil
	case "s2t-variants":
		out := merge("STPhrases.txt", "STCharacters.txt").convert(text)
		return merge("TWVariantsRevPhrases.txt", "TWVariantsRev.txt").convert(out), nil
	default:
		return "", fmt.Errorf("opencc: 不支持的 profile %q", profile)
	}
}
