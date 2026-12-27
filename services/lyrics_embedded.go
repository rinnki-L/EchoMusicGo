package services

// 内嵌歌词与 LRC 双语解析：移植自上游 b46fd2f
// services/lyrics/LyricParser.cpp 的 `lrc(...)`（321-478）、`pairLayout`/
// `paired`（260-319）、`enrich`（205-260）、`enhanced`（264-297）、
// `languageTag`（213-232）与内嵌来源分支（631-646）。
//
// 与上游的差异（本仓库 Lyrics 结构决定，不影响显示正确性）：
//   - 上游把 offset 与 duration 作为 JSON 字段单独输出；本仓库只有绝对时间轴，
//     故 [offset:] 在最后统一折进每行/每段的 At，行时长不落库（界面不用）。
//   - 上游输出 romanization_segments；本仓库只保留整行 Romanization 文本。
//
// 覆盖能力：
//   - 内嵌 LRC：enhanced 逐字标签 <mm:ss.xx>、多时间戳展开、同时间戳双行配对为
//     翻译（pairLayout 判定）、[language:] base64 JSON 提供翻译/罗马音、KRC 行
//     混排（[start,dur]body）、无时间轴时退回逐行纯文本。
//   - 所有预算沿用 lyrics.go 的 maxLyricLines / maxLyricWords / 4 MiB 输入上限。

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

// embeddedLangEntry 对应上游 [language:] base64 JSON 里的 content 数组元素。
type embeddedLangEntry struct {
	Language     *int       `json:"language"`
	Type         *int       `json:"type"`
	LyricContent [][]string `json:"lyricContent"`
}

// DecodeEmbeddedLyrics 解码内嵌歌词（音频文件内嵌的歌词文本），对齐
// LyricParser.cpp:631-646 的 Embedded 来源：
//  1. 首尾去空白/NUL/BOM；
//  2. 若是 TTML/XML → TTML 解析；
//  3. 否则按「内嵌 LRC」解析（含增强标签、配对、language 标签、混排 KRC）；
//  4. 仍无有效行 → 退回逐行纯文本（去掉 [ar:...] 等头部，Synced=false）。
func DecodeEmbeddedLyrics(text string) (*Lyrics, error) {
	if len(text) > maxLyricEncodedBytes {
		return nil, resourceLimitLyrics()
	}
	trimmed := strings.Trim(text, " \t\r\n\x00\ufeff")
	if isTTML(trimmed) {
		return parseTTML(trimmed)
	}
	out, err := parseEmbeddedLRC(trimmed)
	if err != nil {
		return nil, err
	}
	if len(out.Lines) > 0 {
		return out, nil
	}
	return parseEmbeddedPlain(trimmed), nil
}

// parseEmbeddedLRC 是内嵌 LRC 的完整解析（scrollable=true, embedded=true,
// mixed=true）。offset 在构造完成后统一折进时间。
func parseEmbeddedLRC(text string) (*Lyrics, error) {
	if len(text) > maxLyricEncodedBytes {
		return nil, resourceLimitLyrics()
	}
	pairing := pairLayout(text)
	rows := make([]LyricLine, 0, 64)
	schedules := make([][]time.Duration, 0, 64)
	var lang []embeddedLangEntry
	pending := -1
	offset := time.Duration(0)
	words := 0

	for _, raw := range strings.Split(text, "\n") {
		source := strings.TrimSpace(raw)
		if source == "" {
			pending = -1
			continue
		}
		if strings.HasPrefix(source, "[offset:") && strings.HasSuffix(source, "]") {
			if ms, err := strconv.ParseInt(strings.TrimSpace(source[8:len(source)-1]), 10, 64); err == nil {
				offset = time.Duration(ms) * time.Millisecond
			}
			pending = -1
			continue
		}
		if entries, ok, err := parseLanguageTag(source); err != nil {
			return nil, err
		} else if ok {
			lang = entries
			pending = -1
			continue
		}
		// 混排列：以 '[' 开头且首个 ']' 前含 ',' 的是 KRC 行。
		if strings.HasPrefix(source, "[") {
			if close := strings.IndexByte(source, ']'); close > 0 && strings.ContainsRune(source[1:close], ',') {
				pending = -1
				if startMS, _, ok := parseKRCHeader(source[1:close]); ok {
					at := time.Duration(startMS) * time.Millisecond
					content, lineWords := parseKRCWords(source[close+1:], at)
					words += len(lineWords)
					if words > maxLyricWords {
						return nil, resourceLimitLyrics()
					}
					rows = append(rows, LyricLine{At: at, Text: content, Words: lineWords})
					schedules = append(schedules, []time.Duration{at})
					if len(rows) > maxLyricLines {
						return nil, resourceLimitLyrics()
					}
				}
				continue
			}
		}
		times, body := lrcSchedule(source)
		if len(times) == 0 {
			pending = -1
			continue
		}
		content := strings.TrimSpace(body)
		if compactLyric(content) == "" {
			pending = -1
			continue
		}
		if pairing && pending >= 0 {
			i := pending
			pending = -1
			if lrcPaired(schedules[i], compactLyric(rows[i].Text), times, compactLyric(content)) {
				rows[i].Translation = strings.TrimSpace(stripEnhancedTags(content))
				continue
			}
		}
		lineWords := enhancedWords(content, times[0])
		words += len(lineWords)
		if words > maxLyricWords {
			return nil, resourceLimitLyrics()
		}
		row := LyricLine{Words: lineWords}
		if len(lineWords) > 0 {
			var b strings.Builder
			for _, w := range lineWords {
				b.WriteString(w.Text)
			}
			row.Text = b.String()
			row.At = lineWords[0].At
		} else {
			row.Text = content
			row.At = times[0]
		}
		rows = append(rows, row)
		schedules = append(schedules, times)
		pending = len(rows) - 1
		if len(rows) > maxLyricLines {
			return nil, resourceLimitLyrics()
		}
	}

	enrichEmbeddedLanguage(rows, lang)

	// 按每条 schedule 展开多时间戳行，行内字段时间随 delta 平移。
	out := &Lyrics{Synced: true, Lines: make([]LyricLine, 0, len(rows))}
	for i := range rows {
		row := rows[i]
		times := schedules[i]
		base := times[0]
		for _, t := range times {
			delta := t - base
			repeat := row
			repeat.At += delta
			if len(row.Words) > 0 {
				wordsCopy := make([]LyricWord, len(row.Words))
				for j, w := range row.Words {
					w.At += delta
					wordsCopy[j] = w
				}
				repeat.Words = wordsCopy
			}
			out.Lines = append(out.Lines, repeat)
			if len(out.Lines) > maxLyricLines {
				return nil, resourceLimitLyrics()
			}
		}
	}

	// 统一折叠 [offset:] 到绝对时间轴。
	if offset != 0 {
		for i := range out.Lines {
			out.Lines[i].At += offset
			for j := range out.Lines[i].Words {
				out.Lines[i].Words[j].At += offset
			}
		}
	}
	sortLines(out.Lines)
	return out, nil
}

// parseLanguageTag 解析 [language:BASE64] 标签。BASE64 解出的是
// {"content":[{type,language,lyricContent},...]}，对齐 languageTag+enrich。
func parseLanguageTag(source string) ([]embeddedLangEntry, bool, error) {
	if !strings.HasPrefix(source, "[language:") || !strings.HasSuffix(source, "]") {
		return nil, false, nil
	}
	encoded := source[len("[language:") : len(source)-1]
	if len(encoded) > 2*1024*1024 {
		return nil, true, resourceLimitLyrics()
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, true, lyricDecodeError()
	}
	var payload struct {
		Content []embeddedLangEntry `json:"content"`
	}
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return nil, true, lyricDecodeError()
	}
	return payload.Content, true, nil
}

// enrichEmbeddedLanguage 把 [language:] 的翻译/罗马音按行下标对齐到 rows：
// type==1 为译文，type==0 为罗马音；带 language 且非 0 的条目跳过。
func enrichEmbeddedLanguage(rows []LyricLine, entries []embeddedLangEntry) {
	for _, e := range entries {
		if e.Language != nil && *e.Language != 0 {
			continue
		}
		if e.Type == nil || *e.Type > 1 {
			continue
		}
		for i := 0; i < len(rows) && i < len(e.LyricContent); i++ {
			text := strings.TrimSpace(strings.Join(e.LyricContent[i], ""))
			if *e.Type == 1 {
				if text != "" {
					rows[i].Translation = text
				}
			} else {
				rows[i].Romanization = text
			}
		}
	}
}

// pairLayout 判定文本是否是「原文/译文交替、时间戳成对」的布局（对齐
// LyricParser.cpp:281-305）。判定标准：至少 2 对，且非成对行数不超过
// max(2, round(entries*0.3))。
func pairLayout(text string) bool {
	entries, pairs := 0, 0
	var pendingTimes []time.Duration
	var pendingBody string
	hasPending := false
	for _, raw := range strings.Split(text, "\n") {
		times, body := lrcSchedule(strings.TrimSpace(raw))
		compact := compactLyric(body)
		if len(times) == 0 || compact == "" {
			hasPending = false
			continue
		}
		entries++
		if hasPending && lrcPaired(pendingTimes, pendingBody, times, compact) {
			pairs++
			hasPending = false
		} else {
			pendingTimes, pendingBody, hasPending = times, compact, true
		}
	}
	if pairs < 2 {
		return false
	}
	residual := entries - 2*pairs
	limit := int(math.Round(float64(entries) * 0.3))
	if limit < 2 {
		limit = 2
	}
	return residual <= limit
}

// lrcPaired 判定两行是否是「同时间戳、不同文本」的原文/译文对（对齐 paired：
// 时间点数量一致、文本不同、逐点差不超过 250ms）。
func lrcPaired(a []time.Duration, x string, b []time.Duration, y string) bool {
	if len(a) != len(b) || x == y {
		return false
	}
	for i := range a {
		if absDuration(a[i]-b[i]) > 250*time.Millisecond {
			return false
		}
	}
	return true
}

// lrcSchedule 消费行首连续的 [mm:ss.xx] 时间戳（去重），返回时间点与剩余行体。
// 对齐 schedule（321 附近）：只认数字冒号形态，[ar:…]/[offset:…] 不匹配即刻停止。
func lrcSchedule(line string) ([]time.Duration, string) {
	var times []time.Duration
	seen := make(map[time.Duration]struct{})
	rest := line
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}
		at, ok := parseLRCStamp(rest[1:end])
		if !ok {
			break
		}
		if _, dup := seen[at]; !dup {
			seen[at] = struct{}{}
			times = append(times, at)
		}
		rest = rest[end+1:]
	}
	return times, rest
}

// compactLyric 去掉增强标签与所有空白，用于配对比较（对齐 compact）。
func compactLyric(value string) string {
	return strings.Join(strings.Fields(stripEnhancedTags(value)), "")
}

// enhancedWords 拆出行内 <mm:ss.xx>词 逐字片段（对齐 enhanced，266-297）：
// 第一个标签前的非空白文本作为起始为 start 的前导片段；每段文本取到下一标签
// 起点；末段时长默认 3000ms（与上游一致）。无逐字标签返回 nil。
func enhancedWords(body string, start time.Duration) []LyricWord {
	type tag struct {
		begin, end int
		at         time.Duration
	}
	var tags []tag
	for i := 0; i < len(body); {
		open := strings.IndexByte(body[i:], '<')
		if open < 0 {
			break
		}
		open += i
		close := strings.IndexByte(body[open:], '>')
		if close < 0 {
			break
		}
		close += open
		if at, ok := parseLRCStamp(body[open+1 : close]); ok {
			tags = append(tags, tag{begin: open, end: close + 1, at: at})
		}
		i = close + 1
	}
	if len(tags) == 0 {
		return nil
	}
	if strings.TrimSpace(body[:tags[0].begin]) != "" {
		tags = append([]tag{{0, 0, start}}, tags...)
	}
	var out []LyricWord
	for idx, t := range tags {
		end := len(body)
		if idx+1 < len(tags) {
			end = tags[idx+1].begin
		}
		text := body[t.end:end]
		if text == "" {
			continue
		}
		stop := t.at + 3000*time.Millisecond
		if idx+1 < len(tags) {
			stop = tags[idx+1].at
		}
		dur := stop - t.at
		if dur < time.Millisecond {
			dur = time.Millisecond
		}
		out = append(out, LyricWord{At: t.at, Duration: dur, Text: text})
		if len(out) > maxLyricWords {
			return out
		}
	}
	return out
}

// parseEmbeddedPlain 把无时间轴的内嵌歌词拆成逐行纯文本（Synced=false），
// 去掉 [ar:…]/[ti:…]/[offset:…] 等头部行与行首时间戳、逐字标签（对齐
// 631-646 的 plainWithoutHeaders + 非滚动 lrc 回退）。
func parseEmbeddedPlain(text string) *Lyrics {
	out := &Lyrics{}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || isEmbeddedHeader(line) {
			continue
		}
		clean := strings.TrimSpace(stripEnhancedTags(stripLeadingStamps(line)))
		if clean == "" || isLRCMetadataOnly(clean) {
			continue
		}
		out.Lines = append(out.Lines, LyricLine{At: 0, Text: clean})
		if len(out.Lines) > maxLyricLines {
			break
		}
	}
	return out
}

// isEmbeddedHeader 判断是否是内嵌歌词的头部元数据行（不进入正文）。
func isEmbeddedHeader(line string) bool {
	if !strings.HasPrefix(line, "[") {
		return false
	}
	rest := strings.ToLower(line[1:])
	for _, key := range []string{"id:", "ar:", "ti:", "al:", "by:", "offset:", "hash:", "language:", "kana:", "length:"} {
		if strings.HasPrefix(rest, key) {
			return true
		}
	}
	return false
}

// stripLeadingStamps 去掉行首连续的 [..] 时间戳标签（数字开头）。
func stripLeadingStamps(line string) string {
	rest := line
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}
		tag := rest[1:end]
		if tag == "" || (tag[0] < '0' || tag[0] > '9') {
			break
		}
		rest = rest[end+1:]
	}
	return rest
}

// isLRCMetadataOnly 判断整行是否只是元数据标签 [key:value]（无正文）。
func isLRCMetadataOnly(line string) bool {
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return false
	}
	inner := line[1 : len(line)-1]
	colon := strings.IndexByte(inner, ':')
	if colon <= 0 {
		return false
	}
	key := inner[:colon]
	first := key[0]
	if !((first >= 'A' && first <= 'Z') || (first >= 'a' && first <= 'z') || first == '#') {
		return false
	}
	for _, r := range key {
		if !(r == '_' || r == '-' || (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')) {
			return false
		}
	}
	return true
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
