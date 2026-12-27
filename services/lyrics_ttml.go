package services

// TTML 歌词交换 profile 解析器：移植自上游 470c938
// services/lyrics/TtmlParser.cpp（C++/Qt QXmlStreamReader 版本），语义逐条对齐
// docs/lyrics-ttml.md：
//   - 两个 profile：ttml-media（begin/end/dur 相对父容器，par 容器）与
//     apple-lyrics-absolute（itunes:timing=Word/Line，begin/end 绝对媒体时间）。
//   - 时间表达式支持非负 h/m/s/ms、HH:MM:SS.f；Apple 另支持 mm:ss.f；
//     小数最多 18 位，父子容器累加后才向公开毫秒四舍五入。
//   - 行文本排除 ttm:role="x-bg" 背景声部；x-translation / x-roman 作为
//     translation / romanization，取首个同角色。
//   - 明确拒绝 frame/tick/frameRateMultiplier/seq/ruby/外部资源等不支持结构。
//   - 预算：输入 4 MiB、节点 65536、文本 1Mi 单元、单行 16384、行 8192、
//     逐字片段 65536。XML DTD / 实体引用拒绝。
//
// 用标准库 encoding/xml（无第三方依赖）读 XML，不执行 DTD、外部实体、文件或
// 网络引用。错误只给固定分类（decode / unsupported / numeric_overflow /
// resource_limit），不回显原文。

import (
	"encoding/xml"
	"io"
	"math/big"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"probe/apierr"
)

const (
	ttmlNS    = "http://www.w3.org/ns/ttml"
	ttmNS     = "http://www.w3.org/ns/ttml#metadata"
	ttpNS     = "http://www.w3.org/ns/ttml#parameter"
	ttmlXMLNS = "http://www.w3.org/XML/1998/namespace"
	appleNS   = "http://music.apple.com/lyric-ttml-internal"
	stylingNS = "http://www.w3.org/ns/ttml#styling"

	ttmlSafeTime = int64(9007199254740991) // 2^53-1，JSON 安全整数
	ttmlMaxNodes = 65536
	ttmlMaxText  = 1048576
	ttmlMaxLine  = 16384
)

// ttmlFailure 是解析过程中用 panic 抛出的分类错误，对齐上游 throw Failure。
type ttmlFailure struct {
	kind string
	msg  string
}

func ttmlInvalid() { panic(ttmlFailure{apierr.KindDecode, "TTML 歌词结构或时间无效"}) }
func ttmlUnsupported() {
	panic(ttmlFailure{apierr.KindUnsupported, "TTML 使用了当前歌词 profile 不支持的结构或时间模式"})
}
func ttmlOverflow() {
	panic(ttmlFailure{apierr.KindNumericOverflow, "歌词时间超出可表示范围"})
}
func ttmlLimit() { panic(ttmlFailure{apierr.KindResourceLimit, "歌词超过解析资源预算"}) }

// isTTML 判断文本是否是明确的 TTML/XML 歌词（对齐 TtmlParser.cpp:632-638）。
func isTTML(text string) bool {
	text = strings.TrimLeftFunc(text, func(r rune) bool {
		return r == '\ufeff' || unicode.IsSpace(r)
	})
	return strings.HasPrefix(text, "<?xml") || strings.HasPrefix(text, "<tt") ||
		(strings.HasPrefix(text, "<") && strings.Contains(text, ttmlNS))
}

// ttmlAttrKey 是 (namespace, local) 二元属性键。
type ttmlAttrKey struct{ space, local string }

type ttmlPart struct {
	element int // >=0 是子元素下标；-1 是文本
	text    string
}

type ttmlNode struct {
	ns       string
	name     string
	attrs    map[ttmlAttrKey]string
	children []ttmlPart
}

func (n ttmlNode) attr(space, local string) (string, bool) {
	v, ok := n.attrs[ttmlAttrKey{space, local}]
	return v, ok
}

func (n ttmlNode) is(space, local string) bool { return n.ns == space && n.name == local }

func ttmlIdentifierOK(value string) bool {
	if value == "" || len(value) > 256 {
		return false
	}
	for _, r := range value {
		if unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// ttmlTree 把文本解析成节点树（对齐 TtmlParser.cpp:170-247 的 tree）。
func ttmlTree(text string) []ttmlNode {
	if len(text) > 4*1024*1024 {
		ttmlLimit()
	}
	dec := xml.NewDecoder(strings.NewReader(text))
	dec.Strict = true

	var nodes []ttmlNode
	var stack []int
	ids := make(map[string]bool)
	textUnits := 0
	events := 0

	budget := func(value string) {
		textUnits += utf8.RuneCountInString(value)
		if textUnits > ttmlMaxText {
			ttmlLimit()
		}
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			ttmlInvalid()
		}
		events++
		if events > ttmlMaxNodes {
			ttmlLimit()
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= 32 || len(nodes) >= ttmlMaxNodes {
				ttmlLimit()
			}
			if len(stack) == 0 && len(nodes) != 0 {
				ttmlInvalid()
			}
			if len(t.Name.Local) > 128 || len(t.Name.Space) > 256 {
				ttmlLimit()
			}
			if len(t.Attr) > 32 {
				ttmlLimit()
			}
			node := ttmlNode{
				ns:    t.Name.Space,
				name:  t.Name.Local,
				attrs: make(map[ttmlAttrKey]string, len(t.Attr)),
			}
			for _, a := range t.Attr {
				value := a.Value
				budget(value)
				if len(a.Name.Local) > 128 || len(a.Name.Space) > 256 || len(value) > ttmlMaxLine {
					ttmlLimit()
				}
				if a.Name.Space == ttmlXMLNS && a.Name.Local == "id" {
					if !ttmlIdentifierOK(value) || ids[value] {
						ttmlInvalid()
					}
					ids[value] = true
				}
				key := ttmlAttrKey{a.Name.Space, a.Name.Local}
				if _, ok := node.attrs[key]; ok {
					ttmlInvalid()
				}
				node.attrs[key] = value
			}
			index := len(nodes)
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				nodes[parent].children = append(nodes[parent].children, ttmlPart{element: index})
			}
			nodes = append(nodes, node)
			stack = append(stack, index)
		case xml.EndElement:
			if len(stack) == 0 {
				ttmlInvalid()
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			value := string(t)
			budget(value)
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				nodes[parent].children = append(nodes[parent].children, ttmlPart{element: -1, text: value})
			} else if strings.TrimSpace(value) != "" {
				ttmlInvalid()
			}
		case xml.Directive:
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(string(t))), "DOCTYPE") {
				ttmlUnsupported()
			}
		case xml.ProcInst:
			if t.Target == "xml" {
				// 声明版本/编码非 1.0/utf-8 时上游拒绝；这里宽松接受常见声明。
				decl := string(t.Inst)
				if strings.Contains(decl, "version=") && !strings.Contains(decl, "1.0") {
					ttmlUnsupported()
				}
			}
		case xml.Comment:
			// 忽略。
		}
	}
	if len(stack) != 0 || len(nodes) == 0 || !nodes[0].is(ttmlNS, "tt") {
		ttmlInvalid()
	}
	return nodes
}

// ttmlDecimal 解析十进制分量并乘以 scale（毫秒/单位），返回精确毫秒有理数。
// 对齐 TtmlParser.cpp:86-112：整数部分非空、小数最多 18 位、都可为空的分数。
func ttmlDecimal(value string, scale int64) *big.Rat {
	dot := strings.IndexByte(value, '.')
	whole, frac := value, ""
	hasFrac := false
	if dot >= 0 {
		whole = value[:dot]
		frac = value[dot+1:]
		hasFrac = true
	}
	if !ttmlDigits(whole) {
		ttmlInvalid()
	}
	if hasFrac && !ttmlDigits(frac) {
		ttmlInvalid()
	}
	if len(frac) > 18 {
		ttmlInvalid()
	}
	w, ok := new(big.Int).SetString(whole, 10)
	if !ok {
		ttmlInvalid()
	}
	r := new(big.Rat).SetInt(w)
	if frac != "" {
		f, ok := new(big.Int).SetString(frac, 10)
		if !ok {
			ttmlInvalid()
		}
		den := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(frac))), nil)
		r.Add(r, new(big.Rat).SetFrac(f, den))
	}
	r.Mul(r, new(big.Rat).SetInt64(scale))
	if r.Cmp(new(big.Rat).SetInt64(ttmlSafeTime)) > 0 {
		ttmlOverflow()
	}
	return r
}

func ttmlDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ttmlTime 解析时间表达式（对齐 TtmlParser.cpp:113-140）。
func ttmlTime(value string, apple bool) *big.Rat {
	value = strings.TrimSpace(value)
	if strings.ContainsRune(value, ':') {
		parts := strings.Split(value, ":")
		if len(parts) != 3 && !(apple && len(parts) == 2) {
			ttmlUnsupported()
		}
		last := parts[len(parts)-1]
		seconds := ttmlDecimal(last, 1000)
		if seconds.Cmp(new(big.Rat).SetInt64(60000)) >= 0 {
			ttmlInvalid()
		}
		prev := parts[len(parts)-2]
		if strings.ContainsRune(prev, '.') {
			ttmlInvalid()
		}
		minutes := ttmlDecimal(prev, 60000)
		if len(parts) == 3 && minutes.Cmp(new(big.Rat).SetInt64(3600000)) >= 0 {
			ttmlInvalid()
		}
		var hours = new(big.Rat)
		if len(parts) == 3 {
			if strings.ContainsRune(parts[0], '.') {
				ttmlInvalid()
			}
			hours = ttmlDecimal(parts[0], 3600000)
		}
		return new(big.Rat).Add(new(big.Rat).Add(hours, minutes), seconds)
	}
	units := []struct {
		suffix string
		scale  int64
	}{{"ms", 1}, {"h", 3600000}, {"m", 60000}, {"s", 1000}}
	for _, u := range units {
		if strings.HasSuffix(value, u.suffix) {
			return ttmlDecimal(strings.TrimSuffix(value, u.suffix), u.scale)
		}
	}
	ttmlUnsupported()
	return nil
}

func ratMin(a, b *big.Rat) *big.Rat {
	if a.Cmp(b) <= 0 {
		return a
	}
	return b
}

type ttmlInterval struct {
	start  *big.Rat
	end    *big.Rat
	hasEnd bool
}

// ttmlIntervalOf 计算元素区间（对齐 TtmlParser.cpp:253-274）。
func ttmlIntervalOf(node ttmlNode, parent ttmlInterval, apple bool) ttmlInterval {
	if c, ok := node.attr("", "timeContainer"); ok && c != "par" {
		ttmlUnsupported()
	}
	var reference *big.Rat
	if apple {
		reference = new(big.Rat)
	} else {
		reference = parent.start
	}
	start := parent.start
	if v, ok := node.attr("", "begin"); ok {
		start = new(big.Rat).Add(reference, ttmlTime(v, apple))
	}
	end := parent.end
	hasEnd := parent.hasEnd
	if v, ok := node.attr("", "end"); ok {
		end = new(big.Rat).Add(reference, ttmlTime(v, apple))
		hasEnd = true
	}
	if v, ok := node.attr("", "dur"); ok {
		until := new(big.Rat).Add(start, ttmlTime(v, apple))
		if hasEnd {
			end = ratMin(end, until)
		} else {
			end = until
			hasEnd = true
		}
	}
	if hasEnd && end.Cmp(start) < 0 {
		ttmlInvalid()
	}
	if start.Cmp(parent.start) < 0 {
		start = parent.start
	}
	if parent.hasEnd {
		if hasEnd {
			end = ratMin(end, parent.end)
		} else {
			end = parent.end
			hasEnd = true
		}
	}
	if hasEnd && end.Cmp(start) < 0 {
		ttmlInvalid()
	}
	return ttmlInterval{start: start, end: end, hasEnd: hasEnd}
}

// ttmlPreserve 处理 xml:space（对齐 TtmlParser.cpp:275-285）。
func ttmlPreserve(node ttmlNode, inherited bool) bool {
	if v, ok := node.attr(ttmlXMLNS, "space"); ok {
		if v == "preserve" {
			return true
		}
		if v == "default" {
			return false
		}
		ttmlInvalid()
	}
	return inherited
}

// ttmlSpecialRoles 提取 ttm:role 里的 x-bg / x-translation / x-roman 标记。
func ttmlSpecialRoles(node ttmlNode) []string {
	v, ok := node.attr(ttmNS, "role")
	if !ok {
		return nil
	}
	var out []string
	for _, tok := range strings.Fields(v) {
		switch tok {
		case "x-bg", "x-translation", "x-roman":
			out = append(out, tok)
		}
	}
	return out
}

// ttmlNormalized 在非 preserve 下把连续空白压成单个空格（对齐 :299-316）。
func ttmlNormalized(text string, keep bool) string {
	if keep {
		return text
	}
	var b strings.Builder
	space := false
	for _, r := range text {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		b.WriteRune(r)
		space = false
	}
	return b.String()
}

func ttmlTrimSpaces(s string) string { return strings.Trim(s, " ") }

type ttmlWord struct {
	startMS int64
	durMS   int64
	text    string
}

type ttmlAlt struct {
	role string // "translation" / "romanization"
	text string
}

type ttmlBody struct {
	text  string
	units int
	words []ttmlWord
	alts  []ttmlAlt
}

// appendText 追加正文，非 preserve 下避免跨片段出现连续空格；并计文本预算。
func (b *ttmlBody) appendText(value string, keep bool) {
	b.units += utf8.RuneCountInString(value)
	if b.units > ttmlMaxLine {
		ttmlLimit()
	}
	if keep {
		b.text += value
		return
	}
	for _, r := range value {
		if r == ' ' && strings.HasSuffix(b.text, " ") {
			continue
		}
		b.text += string(r)
	}
}

type ttmlLine struct {
	startMS      int64
	durMS        int64
	text         string
	words        []ttmlWord
	translation  string
	romanization string
}

type ttmlParser struct {
	nodes  []ttmlNode
	apple  bool
	pieces int
	blocks int
	lines  []ttmlLine
}

// alternate 只取文本（用于 x-translation / x-roman 子树）；含特殊角色或 ruby
// 明确不支持（对齐 TtmlParser.cpp:393-417）。
func (p *ttmlParser) alternate(index int, keep bool) string {
	node := p.nodes[index]
	keep = ttmlPreserve(node, keep)
	var b strings.Builder
	for _, part := range node.children {
		if part.element < 0 {
			b.WriteString(ttmlNormalized(part.text, keep))
			continue
		}
		child := p.nodes[part.element]
		if child.is(ttmlNS, "br") {
			b.WriteByte('\n')
			continue
		}
		if !child.is(ttmlNS, "span") || len(ttmlSpecialRoles(child)) > 0 || hasAttr(child, stylingNS, "ruby") {
			ttmlUnsupported()
		}
		b.WriteString(p.alternate(part.element, keep))
	}
	return b.String()
}

func hasAttr(node ttmlNode, space, local string) bool {
	_, ok := node.attr(space, local)
	return ok
}

// content 收集一个行/片段下的正文、逐字与备用文本（对齐 :418-496）。
func (p *ttmlParser) content(index int, bounds ttmlInterval, keep bool, vocal bool) ttmlBody {
	node := p.nodes[index]
	keep = ttmlPreserve(node, keep)
	var res ttmlBody
	for _, part := range node.children {
		if part.element < 0 {
			res.appendText(ttmlNormalized(part.text, keep), keep)
			continue
		}
		child := p.nodes[part.element]
		if child.is(ttmlNS, "br") {
			res.appendText("\n", true)
			continue
		}
		if !child.is(ttmlNS, "span") || hasAttr(child, stylingNS, "ruby") {
			ttmlUnsupported()
		}
		roles := ttmlSpecialRoles(child)
		if len(roles) > 1 {
			ttmlUnsupported()
		}
		role := ""
		if len(roles) == 1 {
			role = roles[0]
		}
		if role == "x-translation" || role == "x-roman" {
			childKeep := ttmlPreserve(child, keep)
			text := p.alternate(part.element, keep)
			if !childKeep {
				text = ttmlTrimSpaces(text)
			}
			if strings.TrimSpace(text) != "" {
				altRole := "translation"
				if role == "x-roman" {
					altRole = "romanization"
				}
				res.alts = append(res.alts, ttmlAlt{altRole, text})
				if len(res.alts) > 64 {
					ttmlLimit()
				}
			}
			continue
		}
		childBounds := ttmlIntervalOf(child, bounds, p.apple)
		sub := p.content(part.element, childBounds, keep, role == "x-bg" || vocal)
		if role == "x-bg" {
			// 背景声部不进主文本；LyricLine 无对应字段，跳过。
			continue
		}
		if len(sub.words) == 0 && sub.text != "" &&
			(hasAttr(child, "", "begin") || hasAttr(child, "", "end") || hasAttr(child, "", "dur")) {
			if !childBounds.hasEnd {
				ttmlUnsupported()
			}
			p.pieces++
			if p.pieces > 65536 {
				ttmlLimit()
			}
			start := p.millis(childBounds.start)
			res.words = append(res.words, ttmlWord{start, p.millis(childBounds.end) - start, sub.text})
		}
		res.appendText(sub.text, keep)
		res.words = append(res.words, sub.words...)
		res.alts = append(res.alts, sub.alts...)
		if len(res.alts) > 64 {
			ttmlLimit()
		}
	}
	return res
}

// walk 遍历 body/div/p（对齐 :497-554）。
func (p *ttmlParser) walk(index int, parent ttmlInterval, keep bool, part string, block int) {
	node := p.nodes[index]
	if node.ns != ttmlNS {
		ttmlUnsupported()
	}
	bounds := ttmlIntervalOf(node, parent, p.apple)
	keep = ttmlPreserve(node, keep)
	if node.name == "div" {
		p.blocks++
		block = p.blocks
		if sp, ok := node.attr(appleNS, "songPart"); ok {
			part = sp
		} else if sp, ok := node.attr(appleNS, "song-part"); ok {
			part = sp
		}
	}
	if node.name == "p" {
		if len(ttmlSpecialRoles(node)) > 0 {
			ttmlUnsupported()
		}
		if len(p.lines) >= 8192 {
			ttmlLimit()
		}
		if !bounds.hasEnd {
			ttmlUnsupported()
		}
		body := p.content(index, bounds, keep, false)
		text := body.text
		if !keep {
			text = ttmlTrimSpaces(text)
		}
		start := p.millis(bounds.start)
		end := p.millis(bounds.end)
		p.lines = append(p.lines, ttmlLine{
			startMS:      start,
			durMS:        end - start,
			text:         text,
			words:        body.words,
			translation:  firstAlt(body.alts, "translation"),
			romanization: firstAlt(body.alts, "romanization"),
		})
		return
	}
	if node.name != "body" && node.name != "div" {
		ttmlUnsupported()
	}
	for _, child := range node.children {
		if child.element >= 0 {
			p.walk(child.element, bounds, keep, part, block)
		} else if strings.TrimSpace(child.text) != "" {
			ttmlUnsupported()
		}
	}
}

func firstAlt(alts []ttmlAlt, role string) string {
	for _, a := range alts {
		if a.role == role {
			return a.text
		}
	}
	return ""
}

// millis 把精确毫秒有理数四舍五入到整数毫秒（对齐 :77-80），并检查安全范围。
func (p *ttmlParser) millis(r *big.Rat) int64 {
	num := new(big.Int).Set(r.Num())
	den := new(big.Int).Set(r.Denom())
	q := new(big.Int)
	rem := new(big.Int)
	q.QuoRem(num, den, rem)
	if rem.Sign() != 0 && new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if !q.IsInt64() || q.Int64() > ttmlSafeTime {
		ttmlOverflow()
	}
	return q.Int64()
}

// ttmlParse 是 parseTtml 的实现，用 panic/recover 复刻上游 try/catch。
func ttmlParse(text string) (out *Lyrics, failure *ttmlFailure) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(ttmlFailure); ok {
				out = nil
				failure = &f
				return
			}
			panic(r)
		}
	}()

	trimmed := strings.Trim(text, " \t\r\n\ufeff")
	nodes := ttmlTree(trimmed)
	apple := false
	if v, ok := nodes[0].attr(appleNS, "timing"); ok {
		if v != "Word" && v != "Line" {
			ttmlUnsupported()
		}
		apple = true
	}
	p := &ttmlParser{nodes: nodes, apple: apple}

	root := nodes[0]
	if v, ok := root.attr(ttpNS, "timeBase"); ok && v != "media" {
		ttmlUnsupported()
	}
	for _, key := range []string{"frameRate", "frameRateMultiplier", "subFrameRate", "tickRate", "clockMode"} {
		if hasAttr(root, ttpNS, key) {
			ttmlUnsupported()
		}
	}
	for _, node := range nodes {
		if node.ns == ttmlNS {
			for _, key := range []string{"repeatCount", "repeatDur", "fill", "restart", "speed", "autoReverse"} {
				if hasAttr(node, "", key) {
					ttmlUnsupported()
				}
			}
		}
		if node.ns == appleNS && (node.name == "translations" || node.name == "transliterations") {
			ttmlUnsupported()
		}
	}

	bodyIdx := -1
	for _, part := range root.children {
		if part.element < 0 {
			continue
		}
		child := nodes[part.element]
		if child.is(ttmlNS, "body") {
			if bodyIdx >= 0 {
				ttmlInvalid()
			}
			bodyIdx = part.element
		} else if !child.is(ttmlNS, "head") {
			ttmlUnsupported()
		}
	}
	if bodyIdx < 0 {
		ttmlInvalid()
	}
	p.walk(bodyIdx, ttmlInterval{start: new(big.Rat)}, ttmlPreserve(root, false), "", 0)

	sort.SliceStable(p.lines, func(i, j int) bool { return p.lines[i].startMS < p.lines[j].startMS })
	out = &Lyrics{Synced: true, Lines: make([]LyricLine, 0, len(p.lines))}
	for _, line := range p.lines {
		var words []LyricWord
		if len(line.words) > 0 {
			words = make([]LyricWord, 0, len(line.words))
			for _, w := range line.words {
				words = append(words, LyricWord{
					At:       time.Duration(w.startMS) * time.Millisecond,
					Duration: time.Duration(w.durMS) * time.Millisecond,
					Text:     w.text,
				})
			}
		}
		out.Lines = append(out.Lines, LyricLine{
			At:           time.Duration(line.startMS) * time.Millisecond,
			Text:         line.text,
			Translation:  line.translation,
			Romanization: line.romanization,
			Words:        words,
		})
	}
	return out, nil
}

// parseTTML 解析 TTML 歌词文档，错误按 kind 分类。对齐 TtmlParser.cpp:639-660。
func parseTTML(text string) (*Lyrics, error) {
	out, failure := ttmlParse(text)
	if failure != nil {
		return nil, apierr.New(failure.kind, failure.msg)
	}
	return out, nil
}
