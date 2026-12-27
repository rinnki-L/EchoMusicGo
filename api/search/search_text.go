package search

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"probe/domain"
)

// parseSearchText 逐行移植上游 util/search_text.rs 的 parse：
//
//   - 只有服务端的精确 <em>…</em> 标记带展示含义，转成 UTF-16 highlight 区间；
//   - 其余标记（如 <img src=x>）与不配对 <em>/</em> 一律按文本保留，不伪造区间；
//   - HTML 实体解码为对应字符（&amp; &lt; &gt; &quot; &apos; &#39; &nbsp;
//     &#xHH; / &#DDD;），未知或非法实体保留原始 '&'。
//
// highlight offset 以 UTF-16 code unit 计（与上游 offset += ch.len_utf16() 一致，
// 共享给 QString/QML）。序列化时 highlights 永远是非 nil slice（对齐 Vec::new() → []）。
func parseSearchText(input string) domain.Text {
	result := domain.Text{Highlights: []domain.Range{}}
	rest := input
	start := -1 // -1 表示 None；否则为当前高亮起点（UTF-16 offset）
	offset := 0
	for len(rest) > 0 {
		if strings.HasPrefix(rest, "<em>") {
			if start < 0 {
				start = offset
			}
			rest = rest[len("<em>"):]
			continue
		}
		if strings.HasPrefix(rest, "</em>") {
			if start >= 0 {
				begin := start
				start = -1
				if offset > begin {
					result.Highlights = append(result.Highlights, domain.Range{
						Start:  begin,
						Length: offset - begin,
					})
				}
			}
			rest = rest[len("</em>"):]
			continue
		}
		if rest[0] == '&' {
			if ch, size, ok := decodeHTMLEntity(rest); ok {
				result.Text += string(ch)
				offset += utf16.RuneLen(ch)
				rest = rest[size:]
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(rest)
		result.Text += string(r)
		offset += utf16.RuneLen(r)
		rest = rest[size:]
	}
	return result
}

// decodeHTMLEntity 对齐 search_text.rs:24-44：s 必须以 '&' 开头，找到 ';' 后
// 按命名实体或数字实体（#xHH 十六进制 / #DDD 十进制）解码；非法/未知返回 ok=false。
func decodeHTMLEntity(s string) (ch rune, size int, ok bool) {
	tail := s[1:]
	end := strings.IndexByte(tail, ';')
	if end < 0 {
		return 0, 0, false
	}
	value := tail[:end]
	switch value {
	case "amp":
		return '&', end + 2, true
	case "lt":
		return '<', end + 2, true
	case "gt":
		return '>', end + 2, true
	case "quot":
		return '"', end + 2, true
	case "apos", "#39":
		return '\'', end + 2, true
	case "nbsp":
		return '\u00a0', end + 2, true
	}
	var digits string
	base := 10
	switch {
	case strings.HasPrefix(value, "#x"), strings.HasPrefix(value, "#X"):
		digits, base = value[2:], 16
	case strings.HasPrefix(value, "#"):
		digits = value[1:]
	default:
		return 0, 0, false
	}
	n, err := strconv.ParseUint(digits, base, 32)
	if err != nil {
		return 0, 0, false
	}
	// char::from_u32 只接受合法 Unicode 标量：拒绝代理区与 > U+10FFFF。
	if n > 0x10FFFF || (n >= 0xD800 && n <= 0xDFFF) {
		return 0, 0, false
	}
	return rune(n), end + 2, true
}
