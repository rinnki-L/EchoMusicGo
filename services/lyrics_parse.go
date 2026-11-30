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
func parseKRC(text string) (*Lyrics, error) {
	lines := make([]LyricLine, 0, 64)
	offset := time.Duration(0)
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
		content := stripKRCWords(body)
		if strings.TrimSpace(content) == "" {
			continue
		}
		lines = append(lines, LyricLine{
			At:   time.Duration(startMS)*time.Millisecond + offset,
			Text: content,
		})
		if len(lines) > maxLyricLines {
			return nil, resourceLimitLyrics()
		}
	}
	sortLines(lines)
	return &Lyrics{Lines: lines, Synced: true}, nil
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

// stripKRCWords 把 <off,dur,0>词 逐段拼成整行文本；没有时间标签时退回原文。
func stripKRCWords(body string) string {
	if !strings.Contains(body, "<") {
		return strings.TrimSpace(body)
	}
	var out strings.Builder
	rest := body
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
	return strings.TrimSpace(out.String())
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
