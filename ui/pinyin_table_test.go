package ui

import (
	"fmt"
	"sort"
	"testing"
)

// ---------------- 拼音表与比较器 ----------------

// 23 个声母代表字，必须全部收录，且排序结果正好是 a–z。
func TestPinyinRankCoversEveryInitial(t *testing.T) {
	seeds := []struct {
		ch      rune
		initial string
	}{
		{'阿', "a"}, {'八', "b"}, {'擦', "c"}, {'搭', "d"}, {'鹅', "e"},
		{'发', "f"}, {'噶', "g"}, {'哈', "h"}, {'机', "j"}, {'咖', "k"},
		{'拉', "l"}, {'妈', "m"}, {'那', "n"}, {'哦', "o"}, {'怕', "p"},
		{'七', "q"}, {'然', "r"}, {'撒', "s"}, {'他', "t"}, {'挖', "w"},
		{'西', "x"}, {'呀', "y"}, {'匝', "z"},
	}
	for _, s := range seeds {
		if _, ok := pinyinRank(s.ch); !ok {
			t.Fatalf("表里应收录代表字 %q U+%04X（首字母 %s）", s.ch, s.ch, s.initial)
		}
	}
	// 代表字本身已按 a–z 排列，比较器必须保持这个顺序。
	for i := 0; i+1 < len(seeds); i++ {
		if pinyinCompare(string(seeds[i].ch), string(seeds[i+1].ch)) >= 0 {
			t.Fatalf("%q(%s) 应排在 %q(%s) 之前",
				seeds[i].ch, seeds[i].initial, seeds[i+1].ch, seeds[i+1].initial)
		}
	}
}

// 常用字与多音字（取 kMandarin 第一个读音）都要在表内。
func TestPinyinRankCoversCommonHan(t *testing.T) {
	common := []rune("的一是了我不人在他有这个上们来到时大地为子中你说生国年着就那和要她出也得里后自以会家可下而过天去能对小多然于心学么之都好看起发当没成只如事把还用第样道想作种开美总从无情己面最女但现前些所同日手又行意动方期它头经长儿回位分爱老因很给名法间斯知世什两次使身者被高已亲其进此话常与活正感")
	for _, r := range common {
		if _, ok := pinyinRank(r); !ok {
			t.Fatalf("常用字 %q U+%04X 应被收录", r, r)
		}
	}
	// 多音字固定取第一个读音：长=zhang、重=zhong、乐=le、行=xing。
	// 与同首字母的字比较，确认落在该首字母段内（同音节内按字典序）。
	if pinyinCompare("长", "匝") <= 0 {
		t.Fatal("长(zhang) 与 匝(za) 同首字母 z，应按音节 zhang > za")
	}
	if pinyinCompare("乐", "拉") <= 0 {
		t.Fatal("乐(le) 应排在 拉(la) 之后")
	}
	if pinyinCompare("行", "匝") >= 0 {
		t.Fatal("行(xing) 的首字母 x 应排在 z 段之前")
	}
}

// 表外码位（扩展B 及以后、无读音的生僻字）安全回落，不 panic。
func TestPinyinRankMissesFallBack(t *testing.T) {
	for _, r := range []rune{'𠀀', '𪚥', '𠀁'} {
		if _, ok := pinyinRank(r); ok {
			t.Fatalf("扩展B %q 不应在表内", r)
		}
		// 查询本身不能 panic；未收录走 codepoint 兜底。
		_ = pinyinCompare(string(r), "阿")
	}
	// 扩展A 里没有 kMandarin 的字同样回落到「未收录」。
	if _, ok := pinyinRank('㐂'); ok {
		t.Fatal("㐂 没有 kMandarin，应视为未收录")
	}
}

// 「阿」在「不」之前；纯 codepoint 比较会把「不」排最前。
func TestPinyinCompareInitialOrder(t *testing.T) {
	if pinyinCompare("阿", "不") >= 0 {
		t.Fatal("阿(a) 应排在 不(b) 之前")
	}
	if pinyinCompare("不", "长") >= 0 {
		t.Fatal("不(bu) 应排在 长(zhang) 之前")
	}
	if pinyinCompare("阿", "阿") != 0 {
		t.Fatal("同串应相等")
	}
}

// 同首字母内按音节排，不只是按首字母分桶。
func TestPinyinCompareSyllableWithinInitial(t *testing.T) {
	ordered := []string{"安", "昂", "奥"} // an < ang < ao
	for i := 0; i+1 < len(ordered); i++ {
		if pinyinCompare(ordered[i], ordered[i+1]) >= 0 {
			t.Fatalf("%s 应排在 %s 之前", ordered[i], ordered[i+1])
		}
	}
	ordered = []string{"八", "白", "班", "包"} // ba < bai < ban < bao
	for i := 0; i+1 < len(ordered); i++ {
		if pinyinCompare(ordered[i], ordered[i+1]) >= 0 {
			t.Fatalf("%s 应排在 %s 之前", ordered[i], ordered[i+1])
		}
	}
}

// 常用中文歌名一段有序：按拼音排序后应得到确定的顺序。
func TestPinyinSortsCommonSongTitles(t *testing.T) {
	titles := []string{
		"夜曲", "晴天", "稻香", "后来", "演员", "体面", "七里香", "起风了",
		"光年之外", "告白气球",
	}
	got := append([]string(nil), titles...)
	sort.SliceStable(got, func(i, j int) bool { return pinyinCompare(got[i], got[j]) < 0 })
	want := []string{
		"稻香", "告白气球", "光年之外", "后来", "七里香", "起风了", "晴天", "体面", "演员", "夜曲",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("拼音序不符:\n got %v\nwant %v", got, want)
	}
}

// 比较器是全序：任意两个字符串比较结果稳定、反对称，且表外字不 panic。
func TestPinyinCompareTotalOrder(t *testing.T) {
	samples := []string{
		"", " ", "-", "0", "9", "10", "a", "A", "ab", "Ab", "阿", "阿妹",
		"不", "长夜", "㐂", "𠀀", "😀", "あ", "한", "é", "e", "周杰伦",
	}
	for _, a := range samples {
		for _, b := range samples {
			ab := pinyinCompare(a, b)
			ba := pinyinCompare(b, a)
			if ab != -ba {
				t.Fatalf("反对称性破坏: %q vs %q = %d, 反向 = %d", a, b, ab, ba)
			}
			if a == b && ab != 0 {
				t.Fatalf("同串应相等: %q = %d", a, ab)
			}
		}
	}
	sorted := append([]string(nil), samples...)
	sort.SliceStable(sorted, func(i, j int) bool { return pinyinCompare(sorted[i], sorted[j]) < 0 })
	for i := 0; i+1 < len(sorted); i++ {
		if pinyinCompare(sorted[i], sorted[i+1]) > 0 {
			t.Fatalf("排序非降被破坏: %q > %q", sorted[i], sorted[i+1])
		}
	}
}

// 非汉字排在汉字之前（与 collate 的中文排序一致），数字、拉丁各有分档。
func TestPinyinCompareNonHanBeforeHan(t *testing.T) {
	if pinyinCompare("abc", "阿") >= 0 {
		t.Fatal("拉丁字母应排在汉字之前")
	}
	if pinyinCompare("123", "阿") >= 0 {
		t.Fatal("数字应排在汉字之前")
	}
	if pinyinCompare("9", "10") <= 0 {
		t.Fatal("数字按字符串比较：9 应排在 10 之后")
	}
	if pinyinCompare("😀", "阿") >= 0 {
		t.Fatal("符号应排在汉字之前")
	}
}

// 稳定性：同名同键的行保持输入顺序。
func TestPinyinSortIsStableForEqualKeys(t *testing.T) {
	type row struct{ title, artist string }
	rows := []row{
		{"同名", "甲"},
		{"同名", "乙"},
		{"同名", "丙"},
	}
	out := append([]row(nil), rows...)
	sort.SliceStable(out, func(i, j int) bool {
		return pinyinCompare(out[i].title, out[j].title) < 0
	})
	if fmt.Sprint(out) != fmt.Sprint(rows) {
		t.Fatalf("同键行应保持原顺序: %v", out)
	}
}

// 表文件本身：长度与两个区间的偏移正确。
func TestPinyinTableLayout(t *testing.T) {
	wantLen := (pinyinExtAHi - pinyinExtALo + 1 + pinyinUROHi - pinyinUROLo + 1) * 2
	if len(pinyinTable) != wantLen {
		t.Fatalf("表长度 = %d, want %d", len(pinyinTable), wantLen)
	}
	// 区间边界：首字（扩展A 起点）与基本区起点都要能换算到正确的槽位。
	if _, ok := pinyinRank(pinyinExtALo); ok {
		// 若起点字有读音，序号必须落在扩展A 的范围内。
		if r, _ := pinyinRank(pinyinExtALo); r >= uint16(len(pinyinTable)) {
			t.Fatal("扩展A 起点偏移错误")
		}
	}
	if _, ok := pinyinRank(pinyinUROLo); !ok {
		t.Fatal("基本区起点「一」应被收录")
	}
	if _, ok := pinyinRank(pinyinUROHi); !ok {
		t.Fatal("基本区终点 U+9FFF 应被收录")
	}
}

// 未收录字的回退规则：排到所有已收录汉字之后，但仍按 codepoint 全序。
func TestPinyinUnknownHanSortsAfterKnown(t *testing.T) {
	if pinyinCompare("阿", "𠀀") >= 0 {
		t.Fatal("已收录汉字应排在未收录扩展B之前")
	}
	if pinyinCompare("𠀀", "𠀁") >= 0 {
		t.Fatal("未收录字之间应按 codepoint 排序")
	}
	// 表内区间但没有读音的字（㐂）也走「未收录汉字」档。
	if pinyinCompare("阿", "㐂") >= 0 {
		t.Fatal("无读音的扩展A字应排在已收录汉字之后")
	}
}

// 空串、空格、前缀的边界行为。
func TestPinyinCompareEmptyAndSpaces(t *testing.T) {
	if pinyinCompare("", "") != 0 {
		t.Fatal("空串应相等")
	}
	if pinyinCompare("", " ") >= 0 {
		t.Fatal("空串应排在空格之前")
	}
	if pinyinCompare(" ", "阿") >= 0 {
		t.Fatal("空格应排在汉字之前")
	}
	if pinyinCompare("阿", "阿妹") >= 0 {
		t.Fatal("前缀应排在更长串之前")
	}
}

// 混排：中文歌名里带数字/英文，整体仍是确定的拼音序。
func TestPinyinCompareMixedTitles(t *testing.T) {
	titles := []string{"7 rings", "阿妹", "24K", "不散", "Hello", "长夜"}
	got := append([]string(nil), titles...)
	sort.SliceStable(got, func(i, j int) bool { return pinyinCompare(got[i], got[j]) < 0 })
	// 非汉字整体在前（数字按字符串、拉丁按字母），汉字按拼音在后。
	want := []string{"24K", "7 rings", "Hello", "阿妹", "不散", "长夜"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("混排顺序不符:\n got %v\nwant %v", got, want)
	}
}
