//go:build pinyin_gen

// Command genpinyin 生成 ui/pinyin_table.bin —— 汉字到拼音排序序号的紧凑查找表。
//
// 它**不进默认构建**（pinyin_gen tag），也不进 main 的依赖闭包：只有改表时才手动跑。
// 之所以用自定义 tag 而不是 //go:build ignore，是因为 go mod tidy 只忽略 ignore
// 标记的文件；用 pinyin_gen 时 tidy 仍把 x/text 认作本模块的直接依赖，go.mod 不用动
// （生产二进制里 collate 的词表仍会被链接器丢掉，因为没有任何生产代码 import 它）。
//
// 用法（仓库根）：
//
//	curl -O https://www.unicode.org/Public/18.0.0/ucd/Unihan.zip
//	unzip -p Unihan.zip Unihan_Readings.txt > /tmp/Unihan_Readings.txt
//	go run -tags pinyin_gen ./tools/genpinyin -unihan /tmp/Unihan_Readings.txt
//
// 数据来源：Unicode Unihan 数据库（Unicode 18.0.0，2026-07-31）的 kMandarin 字段。
// 每个字取 kMandarin 的**第一个读音**（Unihan 约定第一个是最常用读音），去掉声调后
// 得到无声调音节；所有音节按字典序排名，序号同时编码了「拼音首字母 + 同声母内音节」，
// 所以直接比较序号 = 先比首字母、再比音节。109 个多音字因此只保留一个读音。
//
// 覆盖范围与布局见 ui/pinyin_table.go。
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// 表覆盖的码位区间，必须与 ui/pinyin_table.go 的常量一致。
const (
	extALo = 0x3400
	extAHi = 0x4DBF
	uroLo  = 0x4E00
	uroHi  = 0x9FFF

	// unknown 是表内「没有 kMandarin」的占位序号，运行时按 codepoint 兜底。
	unknown = 0xFFFF
)

// unihanZipSHA256 是生成这批数据用的 Unihan.zip 校验和；换 Unicode 版本时同步更新。
const unihanZipSHA256 = "4c93ea9c1f636451729a840978f1667a53886af37ba854fdcce109721c63d43e"

func main() {
	unihan := flag.String("unihan", "", "Unihan_Readings.txt 路径")
	out := flag.String("out", "ui/pinyin_table.bin", "输出文件")
	flag.Parse()
	if *unihan == "" {
		fmt.Fprintln(os.Stderr, "genpinyin: 需要 -unihan <Unihan_Readings.txt>")
		os.Exit(2)
	}

	raw, err := os.ReadFile(*unihan)
	if err != nil {
		fmt.Fprintf(os.Stderr, "genpinyin: 读 Unihan: %v\n", err)
		os.Exit(1)
	}

	// 码位 → 无声调音节。
	syllables := parseMandarin(string(raw))

	// 音节按字典序排名；同名音节共用一个序号。
	distinct := make([]string, 0, 512)
	seen := make(map[string]bool, 512)
	for _, syl := range syllables {
		if !seen[syl] {
			seen[syl] = true
			distinct = append(distinct, syl)
		}
	}
	sort.Strings(distinct)
	rank := make(map[string]uint16, len(distinct))
	for i, syl := range distinct {
		rank[syl] = uint16(i)
	}

	table := make([]byte, 0, (extAHi-extALo+1+uroHi-uroLo+1)*2)
	table = appendRange(table, syllables, rank, extALo, extAHi)
	table = appendRange(table, syllables, rank, uroLo, uroHi)

	if err := os.WriteFile(*out, table, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genpinyin: 写 %s: %v\n", *out, err)
		os.Exit(1)
	}

	sum := sha256.Sum256(table)
	fmt.Printf("Unihan.zip sha256: %s\n", unihanZipSHA256)
	fmt.Printf("音节数: %d（首字母 %c–%c）\n", len(distinct), distinct[0][0], distinct[len(distinct)-1][0])
	fmt.Printf("表文件: %s  %d 字节  sha256=%x\n", *out, len(table), sum)
	fmt.Printf("扩展A U+%04X–U+%04X: 覆盖 %d/%d\n", extALo, extAHi,
		countKnown(syllables, extALo, extAHi), extAHi-extALo+1)
	fmt.Printf("基本区 U+%04X–U+%04X: 覆盖 %d/%d\n", uroLo, uroHi,
		countKnown(syllables, uroLo, uroHi), uroHi-uroLo+1)

	// 把音节表打进注释，方便人工复核序号含义。
	var b strings.Builder
	b.WriteString("音节表（序号 = 下标）：\n")
	for i, syl := range distinct {
		if i%16 == 0 {
			b.WriteString("//   ")
		}
		fmt.Fprintf(&b, "%d:%s ", i, syl)
		if i%16 == 15 {
			b.WriteString("\n")
		}
	}
	if len(distinct)%16 != 0 {
		b.WriteString("\n")
	}
	fmt.Println(b.String())
}

// parseMandarin 返回 码位 → 无声调音节（如 "zhang"）。
func parseMandarin(text string) map[rune]string {
	out := make(map[rune]string, 32<<10)
	for _, line := range strings.Split(text, "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 || fields[1] != "kMandarin" {
			continue
		}
		var cp rune
		if _, err := fmt.Sscanf(fields[0], "U+%X", &cp); err != nil {
			continue
		}
		// kMandarin 可能给多个读音（"de dì"），第一个最常用。
		first := strings.Fields(fields[2])
		if len(first) == 0 {
			continue
		}
		if syl := toneless(first[0]); syl != "" {
			out[cp] = syl
		}
	}
	return out
}

// toneless 去掉声调：NFD 分解后丢掉组合符号（声调符与 ü 的两点都在这里被丢掉，
// 于是 ü 自然折成 u）。结果只含小写拉丁字母，可直接按字典序排。
func toneless(syllable string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(syllable) {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + ('a' - 'A'))
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// appendRange 把 [lo,hi] 编成每字 2 字节（小端）的序号；未收录写 unknown。
func appendRange(buf []byte, syllables map[rune]string, rank map[string]uint16, lo, hi rune) []byte {
	var pair [2]byte
	for cp := lo; cp <= hi; cp++ {
		v := uint16(unknown)
		if syl, ok := syllables[cp]; ok {
			v = rank[syl]
		}
		binary.LittleEndian.PutUint16(pair[:], v)
		buf = append(buf, pair[:]...)
	}
	return buf
}

func countKnown(syllables map[rune]string, lo, hi rune) int {
	n := 0
	for cp := lo; cp <= hi; cp++ {
		if _, ok := syllables[cp]; ok {
			n++
		}
	}
	return n
}
