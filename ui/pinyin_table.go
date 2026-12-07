package ui

// 中文排序用的拼音表：汉字 → 无声调音节的排序序号。
//
// 为什么不用 golang.org/x/text/collate：它的 CLDR 排序词表在二进制里占约 1.43MB
// （压缩后 ~0.49MB），而我们只需要「按读音排序」这一件事。这张表 55KB，覆盖
// 基本区 20924/20992（99.7%）与扩展 A 5787/6592（87.8%），合计 26711 字。
//
// 数据来源与生成方式见 tools/genpinyin/main.go：
//   - Unicode Unihan 18.0.0 的 kMandarin 字段（取每字第一个读音）；
//   - 去掉声调后按字典序给 416 个音节排名，序号同时编码「首字母 + 同声母内音节」；
//   - 表里没有的字（生僻字、扩展 B 及以后）按 codepoint 兜底，排在所有已收录汉字之后。
//
// 已知取舍（用户已确认接受）：多音字只取一个读音，所以「长」「重」「乐」这类字
// 按最常用读音排序，个别歌名会与 collate 的顺序不同。
//
// pinyin_table.bin 由 Unicode Unihan 数据派生，按 Unicode License V3 使用；
// 声明见 NOTICE 与 https://www.unicode.org/license.txt。

import (
	_ "embed"
	"encoding/binary"
	"unicode"
	"unicode/utf8"
)

// 表覆盖的码位区间，必须与 tools/genpinyin/main.go 的常量一致。
const (
	pinyinExtALo = 0x3400
	pinyinExtAHi = 0x4DBF
	pinyinUROLo  = 0x4E00
	pinyinUROHi  = 0x9FFF

	pinyinExtACount = pinyinExtAHi - pinyinExtALo + 1

	// pinyinUnknown 是表内「没有 kMandarin」的占位序号。
	pinyinUnknown = 0xFFFF
)

//go:embed pinyin_table.bin
var pinyinTable []byte

// pinyinRank 查一个汉字的音节序号；第二个返回值为 false 表示表里没有。
func pinyinRank(r rune) (uint16, bool) {
	var off int
	switch {
	case r >= pinyinExtALo && r <= pinyinExtAHi:
		off = int(r-pinyinExtALo) * 2
	case r >= pinyinUROLo && r <= pinyinUROHi:
		off = (pinyinExtACount + int(r-pinyinUROLo)) * 2
	default:
		return 0, false
	}
	if off+1 >= len(pinyinTable) {
		return 0, false
	}
	v := binary.LittleEndian.Uint16(pinyinTable[off:])
	if v == pinyinUnknown {
		return 0, false
	}
	return v, true
}

// 排序主键的分档：符号/其他 → 数字 → 拉丁字母 → 其他文字 → 已收录汉字 → 未收录汉字。
// 这个次序与 collate 的中文排序一致：非汉字排在汉字之前，纯 codepoint 比较则不会。
const (
	pinyinClassSymbol = iota
	pinyinClassDigit
	pinyinClassLatin
	pinyinClassLetter
	pinyinClassHan
	pinyinClassHanUnknown
)

// pinyinKey 把一个 rune 折成可逐项比较的 (分档, 主键, 次键) 三元组。
func pinyinKey(r rune) (class, primary, secondary uint32) {
	switch {
	case r >= '0' && r <= '9':
		return pinyinClassDigit, uint32(r), 0
	case r >= 'a' && r <= 'z':
		return pinyinClassLatin, uint32(r), uint32(r)
	case r >= 'A' && r <= 'Z':
		// 大小写同主键，小写在前（与 collate 的 ab < aB < Ab < AB 一致）。
		return pinyinClassLatin, uint32(r) + ('a' - 'A'), uint32(r)
	case unicode.IsLetter(r):
		if rank, ok := pinyinRank(r); ok {
			// 已收录汉字：先比音节，再比 codepoint 保证全序。
			return pinyinClassHan, uint32(rank), uint32(r)
		}
		if unicode.Is(unicode.Han, r) {
			// 汉字但表里没有（扩展B及以后、或基本区里缺读音的字）：
			// 排在所有已收录汉字之后，按 codepoint 保证全序。
			return pinyinClassHanUnknown, uint32(r), 0
		}
		return pinyinClassLetter, uint32(r), 0
	default:
		return pinyinClassSymbol, uint32(r), 0
	}
}

// pinyinCompare 按「拼音首字母 → 音节 → codepoint」比较两个字符串，返回 -1/0/1。
//
// 它是全序且不会 panic：任何 rune 都有分档与主键，逐字比较到较短串结束即判定，
// 因此同名不同写法也有确定顺序（供 sort.SliceStable 之外再收一次尾）。
func pinyinCompare(a, b string) int {
	for a != "" && b != "" {
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		ca, pa, sa := pinyinKey(ra)
		cb, pb, sb := pinyinKey(rb)
		switch {
		case ca != cb:
			return cmpUint32(ca, cb)
		case pa != pb:
			return cmpUint32(pa, pb)
		case sa != sb:
			return cmpUint32(sa, sb)
		}
		a, b = a[na:], b[nb:]
	}
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return -1
	default:
		return 1
	}
}

func cmpUint32(x, y uint32) int {
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	default:
		return 0
	}
}
