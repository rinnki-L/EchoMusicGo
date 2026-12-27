package services

// 歌词解码：KRC（base64 + "krc1" + XOR + zlib）与 LRC 时间戳。
// 逐条对齐上游 services/lyrics/LyricParser.cpp 的语义，错误只给分类。

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"probe/apierr"
)

func resourceLimitLyrics() error {
	return apierr.ResourceLimit()
}

func lyricDecodeError() error { return apierr.Decode() }

// decodeBase64String 解码歌词正文；容忍换行/空白，其余非法字符报 decode。
func decodeBase64String(encoded string) ([]byte, error) {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t', ' ':
			return -1
		}
		return r
	}, encoded)
	out, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return nil, lyricDecodeError()
	}
	return out, nil
}

// decodeKRC 对齐 LyricParser.cpp:517-560：base64 → 校验 "krc1" → 16 字节 XOR
// → zlib inflate → UTF-8。
func decodeKRC(encoded string) (string, error) {
	packed, err := decodeBase64String(encoded)
	if err != nil {
		return "", err
	}
	if len(packed) < 4 || string(packed[:4]) != "krc1" {
		return "", lyricDecodeError()
	}
	payload := make([]byte, len(packed)-4)
	copy(payload, packed[4:])
	for i := range payload {
		payload[i] ^= krcKey[i%len(krcKey)]
	}
	reader, err := zlib.NewReader(bytes.NewReader(payload))
	if err != nil {
		return "", lyricDecodeError()
	}
	defer reader.Close()
	plain, err := io.ReadAll(io.LimitReader(reader, maxLyricDecodedBytes+1))
	if err != nil {
		return "", lyricDecodeError()
	}
	if len(plain) > maxLyricDecodedBytes {
		return "", resourceLimitLyrics()
	}
	if !utf8.Valid(plain) {
		return "", lyricDecodeError()
	}
	return string(plain), nil
}

// parseKRC 解析解包后的 KRC：时间行形如 [start,dur]<off,dur,0>词…
// 元数据行（[id:…]、[ti:…]、[offset:…]）不进入歌词列表。
// 逐字片段保留每段的起始偏移与时长（对齐 LyricParser.cpp:299-318）。
func parseKRC(text string) (*Lyrics, error) {
	lines := make([]LyricLine, 0, 64)
	offset := time.Duration(0)
	words := 0
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "[") {
			continue
		}
		end := strings.Index(line, "]")
		if end < 0 {
			continue
		}
		head := line[1:end]
		body := line[end+1:]
		if !strings.Contains(head, ",") {
			// 元数据：只认 offset，其余忽略。
			if key, value, ok := strings.Cut(head, ":"); ok && strings.EqualFold(key, "offset") {
				if ms, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
					offset = time.Duration(ms) * time.Millisecond
				}
			}
			continue
		}
		startMS, _, ok := parseKRCHeader(head)
		if !ok {
			continue
		}
		at := time.Duration(startMS)*time.Millisecond + offset
		content, lineWords := parseKRCWords(body, at)
		if strings.TrimSpace(content) == "" {
			continue
		}
		words += len(lineWords)
		if words > maxLyricWords {
			return nil, resourceLimitLyrics()
		}
		lines = append(lines, LyricLine{
			At:    at,
			Text:  content,
			Words: lineWords,
		})
		if len(lines) > maxLyricLines {
			return nil, resourceLimitLyrics()
		}
	}
	sortLines(lines)
	return &Lyrics{Lines: lines, Synced: true}, nil
}

// parseKRCWords 拆出行体里的 <off,dur,flag>词 片段。
// 对齐 LyricParser.cpp:299-318（krcRow）：
//   - 只有 <数字,数字,数字> 形态的标签算片段；其它 <…> 原样跳过；
//   - 片段文本取到下一个 '<' 或行尾，片段之前的游离文本不进入整行文本；
//   - 有片段时整行文本由片段依次拼成，没有片段时退回原文（trim 后）。
//
// 返回的片段时间是绝对时间（行起始 + 片段偏移），与 LyricLine.At 同一时间轴。
// 整行文本保留旧行为（拼好后 trim），片段文本原样保留——上游 krcRow 也不裁
// 片段，裁整行只为沿用既有显示形态。
func parseKRCWords(body string, lineStart time.Duration) (string, []LyricWord) {
	var parsed []LyricWord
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
		off, dur, ok := parseKRCWordTag(body[open+1 : close])
		if !ok {
			i = close + 1
			continue
		}
		end := len(body)
		if next := strings.IndexByte(body[close+1:], '<'); next >= 0 {
			end = close + 1 + next
		}
		parsed = append(parsed, LyricWord{
			At:       lineStart + time.Duration(off)*time.Millisecond,
			Duration: time.Duration(dur) * time.Millisecond,
			Text:     body[close+1 : end],
		})
		i = end
	}
	if len(parsed) == 0 {
		return strings.TrimSpace(body), nil
	}
	var out strings.Builder
	for _, word := range parsed {
		out.WriteString(word.Text)
	}
	return strings.TrimSpace(out.String()), parsed
}

// parseKRCWordTag 解析片段标签的 "off,dur,flag" 三段；三段都必须是十进制
// 非负整数（对齐 LyricParser.cpp:306 的正则 <(\d+),(\d+),\d+>）。
func parseKRCWordTag(tag string) (offset, duration int64, ok bool) {
	parts := strings.Split(tag, ",")
	if len(parts) != 3 {
		return 0, 0, false
	}
	offset, ok = parseKRCNonNegative(parts[0])
	if !ok {
		return 0, 0, false
	}
	duration, ok = parseKRCNonNegative(parts[1])
	if !ok {
		return 0, 0, false
	}
	if _, ok = parseKRCNonNegative(parts[2]); !ok {
		return 0, 0, false
	}
	return offset, duration, true
}

func parseKRCNonNegative(value string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func parseKRCHeader(head string) (start, duration int64, ok bool) {
	left, right, found := strings.Cut(head, ",")
	if !found {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(left), 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false
	}
	duration, err = strconv.ParseInt(strings.TrimSpace(right), 10, 64)
	if err != nil || duration < 0 {
		return 0, 0, false
	}
	return start, duration, true
}

// parseLRC 解析 [mm:ss.xx] 时间行；支持一行多个时间戳、[offset:ms] 与
// 增强标签 <mm:ss.xx>；元数据标签（[ar:…] 等）忽略。
func parseLRC(text string) (*Lyrics, error) {
	lines := make([]LyricLine, 0, 64)
	offset := time.Duration(0)
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[offset:") && strings.HasSuffix(line, "]") {
			value := strings.TrimSpace(line[len("[offset:") : len(line)-1])
			if ms, err := strconv.ParseInt(value, 10, 64); err == nil {
				offset = time.Duration(ms) * time.Millisecond
			}
			continue
		}
		stamps, content := splitLRCStamps(line)
		content = strings.TrimSpace(stripEnhancedTags(content))
		if len(stamps) == 0 || content == "" {
			continue
		}
		for _, at := range stamps {
			lines = append(lines, LyricLine{At: at + offset, Text: content})
			if len(lines) > maxLyricLines {
				return nil, resourceLimitLyrics()
			}
		}
	}
	sortLines(lines)
	if len(lines) == 0 {
		// 没有时间轴：按纯文本处理（整段一行，不假装有同步）。
		return parsePlain(text), nil
	}
	return &Lyrics{Lines: lines, Synced: true}, nil
}

// splitLRCStamps 消费行首连续的 [..] 标签：数字开头的是时间戳，
// 其余是元数据（丢弃）。
func splitLRCStamps(line string) ([]time.Duration, string) {
	var stamps []time.Duration
	rest := line
	for strings.HasPrefix(rest, "[") {
		end := strings.Index(rest, "]")
		if end < 0 {
			break
		}
		tag := rest[1:end]
		if at, ok := parseLRCStamp(tag); ok {
			stamps = append(stamps, at)
		}
		rest = rest[end+1:]
	}
	return stamps, rest
}

func parseLRCStamp(tag string) (time.Duration, bool) {
	minutes, right, ok := strings.Cut(tag, ":")
	if !ok {
		return 0, false
	}
	m, err := strconv.Atoi(strings.TrimSpace(minutes))
	if err != nil || m < 0 {
		return 0, false
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if err != nil || seconds < 0 {
		return 0, false
	}
	total := float64(m)*60 + seconds
	if total > 86400 {
		return 0, false
	}
	return time.Duration(total * float64(time.Second)), true
}

func stripEnhancedTags(text string) string {
	if !strings.Contains(text, "<") {
		return text
	}
	var out strings.Builder
	rest := text
	for {
		open := strings.Index(rest, "<")
		if open < 0 {
			break
		}
		close := strings.Index(rest[open:], ">")
		if close < 0 {
			break
		}
		out.WriteString(rest[:open])
		rest = rest[open+close+1:]
	}
	out.WriteString(rest)
	return out.String()
}

// parseYRC 解析 YRC 逐字歌词：行头 [startMS,durMS]，行体用圆括号标签
// (startMS,durMS,flag)词。逐条对齐 LyricParser.cpp:481-534 的 yrc()：
//   - 行头与 KRC 相同（[start,dur]body），[offset:] 元数据单独生效；
//   - 标签是圆括号 (start,dur,flag)（KRC 是尖括号 <off,dur,flag>），且首段
//     start 是绝对时间（不叠加行头 start，这点与 KRC 不同）；
//   - 第一个标签前若还有非空白文本，作为行首前导片段（起始=行头 start、时长 0）；
//   - 每段文本取到下一个标签起点（或行尾），整行文本由片段原样拼接（不裁剪）。
//
// 与上游的差异：上游把 offset 单独输出 offset_ms、不并入行时间；本仓库
// Lyrics 只有绝对时间轴（界面按 Line.At 定位），故把 offset 折进行/片段起始
// 时间（与 parseKRC/parseLRC 一致）。
func parseYRC(text string) (*Lyrics, error) {
	lines := make([]LyricLine, 0, 64)
	offset := time.Duration(0)
	words := 0
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[offset:") && strings.HasSuffix(line, "]") {
			value := strings.TrimSpace(line[len("[offset:") : len(line)-1])
			if ms, err := strconv.ParseInt(value, 10, 64); err == nil {
				offset = time.Duration(ms) * time.Millisecond
			}
			continue
		}
		if !strings.HasPrefix(line, "[") {
			continue
		}
		end := strings.Index(line, "]")
		if end < 0 {
			continue
		}
		startMS, _, ok := parseKRCHeader(line[1:end])
		if !ok {
			continue
		}
		at := time.Duration(startMS)*time.Millisecond + offset
		content, lineWords := parseYRCWords(line[end+1:], at, offset)
		words += len(lineWords)
		if words > maxLyricWords {
			return nil, resourceLimitLyrics()
		}
		lines = append(lines, LyricLine{At: at, Text: content, Words: lineWords})
		if len(lines) > maxLyricLines {
			return nil, resourceLimitLyrics()
		}
	}
	sortLines(lines)
	return &Lyrics{Lines: lines, Synced: true}, nil
}

// parseYRCWords 拆出行体里的 (start,dur,flag)词 片段，对齐 yrc() 的逐字逻辑。
// 起始时间是绝对毫秒（直接取标签值，不叠加 lineAt），但会加上 [offset:]。
func parseYRCWords(body string, lineAt, offset time.Duration) (string, []LyricWord) {
	type yrcTag struct {
		begin, end int
		start, dur int64
	}
	var tags []yrcTag
	for i := 0; i < len(body); {
		open := strings.IndexByte(body[i:], '(')
		if open < 0 {
			break
		}
		open += i
		close := strings.IndexByte(body[open:], ')')
		if close < 0 {
			break
		}
		close += open
		if start, dur, ok := parseKRCWordTag(body[open+1 : close]); ok {
			tags = append(tags, yrcTag{begin: open, end: close + 1, start: start, dur: dur})
		}
		i = close + 1
	}
	if len(tags) == 0 {
		return body, nil
	}
	parsed := make([]LyricWord, 0, len(tags)+1)
	if tags[0].begin > 0 {
		if pre := body[:tags[0].begin]; strings.TrimSpace(pre) != "" {
			parsed = append(parsed, LyricWord{At: lineAt, Duration: 0, Text: pre})
		}
	}
	for idx, tag := range tags {
		end := len(body)
		if idx+1 < len(tags) {
			end = tags[idx+1].begin
		}
		parsed = append(parsed, LyricWord{
			At:       time.Duration(tag.start)*time.Millisecond + offset,
			Duration: time.Duration(tag.dur) * time.Millisecond,
			Text:     body[tag.end:end],
		})
	}
	var out strings.Builder
	for _, word := range parsed {
		out.WriteString(word.Text)
	}
	return out.String(), parsed
}

// parsePlain 把纯文本文档合成一行，Synced=false（界面不装成有时间轴）。
func parsePlain(text string) *Lyrics {
	var lines []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return &Lyrics{}
	}
	return &Lyrics{Lines: []LyricLine{{At: 0, Text: strings.Join(lines, "\n")}}}
}

func sortLines(lines []LyricLine) {
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At < lines[j].At })
}
