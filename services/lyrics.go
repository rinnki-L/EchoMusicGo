package services

// 歌词编排：调 search_lyric 找候选 → lyric 取文档 → 解码 KRC/LRC/纯文本。
//
// 解析规则对齐上游 services/lyrics/LyricParser.cpp 的 KRC 解包
// （base64 → "krc1" → 16 字节 XOR → zlib）与 LRC 时间戳语义；不引入
// 第三方依赖，只用标准库 base64/zlib。
//
// 依赖方向：services → api/lyric + api/search_lyric + store，不碰 ui。

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"probe/api/lyric"
	"probe/api/search_lyric"
	"probe/domain"
	"probe/store"
)

// LyricLine 是一行带起始时间的歌词。
type LyricLine struct {
	At   time.Duration
	Text string
	// Translation 是该行译文、Romanization 是该行音译（TTML 等格式才有），
	// 供界面显示与复制。当前酷狗 KRC/LRC 服务未提供，保留给接入后的语义。
	Translation  string
	Romanization string
	// Words 是行内逐字片段（KRC 的 <off,dur,flag>词），At 与 LyricLine.At
	// 同一时间轴（绝对时间，含 [offset:]）。纯 LRC/纯文本没有逐字数据，为 nil。
	Words []LyricWord
}

// LyricWord 是行内一个逐字片段，对齐上游 LyricParser.cpp:70-74 的 Word
// （start/duration/text；上游 start 已是绝对毫秒）。
type LyricWord struct {
	At       time.Duration
	Duration time.Duration
	Text     string
}

// Lyrics 是解码后的歌词文档。Synced=false 表示没有时间轴（纯文本）。
type Lyrics struct {
	Lines  []LyricLine
	Synced bool
}

// At 返回 position 处应显示的当前行与下一行；越界/空文档返回 ok=false。
func (l *Lyrics) At(position time.Duration) (line, next string, ok bool) {
	if l == nil || len(l.Lines) == 0 {
		return "", "", false
	}
	idx := sort.Search(len(l.Lines), func(i int) bool { return l.Lines[i].At > position }) - 1
	if idx < 0 {
		idx = 0
	}
	line = l.Lines[idx].Text
	if idx+1 < len(l.Lines) {
		next = l.Lines[idx+1].Text
	}
	return line, next, true
}

// LyricsService 负责按歌曲取歌词并解码。
type LyricsService struct {
	st     *store.Store
	client EndpointCaller
}

// NewLyrics 构造歌词服务；st 用于合成身份（匿名也可取公开歌词）。
func NewLyrics(st *store.Store, client EndpointCaller) *LyricsService {
	return &LyricsService{st: st, client: client}
}

// Fetch 对齐「搜索候选 + 下载文档」两步：先按 hash/songid/时长找歌词候选，
// 再用 SourceID + AccessKey 下载。没有候选时返回空文档而非错误。
func (s *LyricsService) Fetch(ctx context.Context, song domain.SearchSong) (*Lyrics, error) {
	if s == nil || s.client == nil {
		return nil, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	songID, _ := parseID("歌曲", song.ID)
	var duration uint64
	if song.DurationMS != nil {
		duration = *song.DurationMS
	}
	candidates, err := search_lyric.Execute(ctx, s.client, id, search_lyric.Query{
		Hash: song.Hash, SongID: songID, DurationMS: duration,
	})
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return &Lyrics{}, nil
	}
	doc, err := lyric.Execute(ctx, s.client, id, lyric.Query{
		ID: candidates[0].SourceID, AccessKey: candidates[0].AccessKey,
	})
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return &Lyrics{}, nil
	}
	return DecodeLyrics(doc.Format, doc.Encoding, doc.Content)
}

// LyricFetchStatus 是取单个候选歌词的显式结果。供「选择歌词」流程区分三种
// 失败：候选缺失、下载失败、解码失败；不再用「空文档」把三者混为一谈。
type LyricFetchStatus int

const (
	// LyricFetchOK 下载并解码成功（或文档为空但流程成功）。
	LyricFetchOK LyricFetchStatus = iota
	// LyricFetchNoCandidate 候选缺失（SourceID/AccessKey 为空或越界）。
	LyricFetchNoCandidate
	// LyricFetchDownloadFailed 下载端点失败（transport/http/business 等）。
	LyricFetchDownloadFailed
	// LyricFetchDecodeFailed 下载成功但 KRC/LRC/文本解码失败。
	LyricFetchDecodeFailed
)

// FetchCandidate 下载并解码指定候选，不动 lyric 协议（仍走 api/lyric 的
// 单次下载）。候选 SourceID/AccessKey 为空时返回 LyricFetchNoCandidate；
// 下载失败返回 LyricFetchDownloadFailed 并带原始错误；解码失败返回
// LyricFetchDecodeFailed 并带解码错误；成功返回 LyricFetchOK。
func (s *LyricsService) FetchCandidate(ctx context.Context, song domain.SearchSong, cand search_lyric.Candidate) (*Lyrics, LyricFetchStatus, error) {
	if s == nil || s.client == nil {
		return nil, LyricFetchDownloadFailed, fmt.Errorf("services: 缺少传输客户端")
	}
	if cand.SourceID == "" || cand.AccessKey == "" {
		return nil, LyricFetchNoCandidate, nil
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, LyricFetchDownloadFailed, err
	}
	doc, err := lyric.Execute(ctx, s.client, id, lyric.Query{
		ID: cand.SourceID, AccessKey: cand.AccessKey,
	})
	if err != nil {
		return nil, LyricFetchDownloadFailed, err
	}
	if doc == nil {
		return &Lyrics{}, LyricFetchOK, nil
	}
	out, err := DecodeLyrics(doc.Format, doc.Encoding, doc.Content)
	if err != nil {
		return nil, LyricFetchDecodeFailed, err
	}
	return out, LyricFetchOK, nil
}

// SelectCandidate 按 index 从候选列表选一个并下载解码；越界视为空候选。
// 供「选择歌词」弹层把用户选中项落到下载动作。
func (s *LyricsService) SelectCandidate(ctx context.Context, song domain.SearchSong, candidates []search_lyric.Candidate, index int) (*Lyrics, LyricFetchStatus, error) {
	if index < 0 || index >= len(candidates) {
		return nil, LyricFetchNoCandidate, nil
	}
	return s.FetchCandidate(ctx, song, candidates[index])
}

// Candidates 返回曲目的全部歌词候选（search_lyric 的 man=yes 全候选模式），
// 供「选择歌词」弹层展示与切换。每个候选含 SourceID/AccessKey、标题、歌手、
// 昵称、时长、来源标签、语言与是否逐字（WordTimed）/可滚动（Scrollable），
// 由 search_lyric.Convert 从端点响应映射而来。空候选返回空切片而非错误。
func (s *LyricsService) Candidates(ctx context.Context, song domain.SearchSong) ([]search_lyric.Candidate, error) {
	if s == nil || s.client == nil {
		return nil, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	songID, _ := parseID("歌曲", song.ID)
	var duration uint64
	if song.DurationMS != nil {
		duration = *song.DurationMS
	}
	return search_lyric.Execute(ctx, s.client, id, search_lyric.Query{
		Hash: song.Hash, SongID: songID, DurationMS: duration, AllCandidates: true,
	})
}

// 解析资源上限，对齐 LyricParser.cpp:16-18 的预算（4 MiB / 20000 行 / 100000 词）。
const (
	maxLyricEncodedBytes = 4 << 20
	maxLyricLines        = 20000
	maxLyricWords        = 100000
	maxLyricDecodedBytes = 16 << 20
)

// krcKey 对齐 LyricParser.cpp:520-523 的 XOR key。
var krcKey = [16]byte{0x40, 0x47, 0x61, 0x77, 0x5e, 0x32, 0x74, 0x47, 0x51, 0x36, 0x31, 0x2d, 0xce, 0xd2, 0x6e, 0x69}

// DecodeLyrics 解码歌词文档。format: krc/yrc/lrc/text/ttml；encoding: base64/text。
// yrc 逐字歌词（括号标签）与内嵌来源（DecodeEmbeddedLyrics）见 lyrics_embedded.go。
func DecodeLyrics(format, encoding, content string) (*Lyrics, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	encoding = strings.ToLower(strings.TrimSpace(encoding))
	if len(content) > maxLyricEncodedBytes {
		return nil, resourceLimitLyrics()
	}
	text := content
	switch encoding {
	case "base64":
		switch format {
		case "krc":
			decoded, err := decodeKRC(content)
			if err != nil {
				return nil, err
			}
			return parseKRC(decoded)
		case "lrc", "text", "ttml":
			decoded, err := decodeBase64String(content)
			if err != nil {
				return nil, err
			}
			text = string(decoded)
		default:
			return nil, fmt.Errorf("services: 不支持解析该歌词格式")
		}
	case "text", "":
		// 原样
	default:
		return nil, fmt.Errorf("services: 不支持该歌词编码")
	}

	switch format {
	case "krc":
		return parseKRC(text)
	case "yrc":
		return parseYRC(text)
	case "lrc":
		return parseLRC(text)
	case "ttml":
		return parseTTML(text)
	case "text":
		// 明确的 XML/TTML 文档走 TTML 解析（对齐上游在内嵌 KRC/LRC/plain 前
		// 先识别 TTML/XML）；否则按纯文本。
		if isTTML(text) {
			return parseTTML(text)
		}
		return parsePlain(text), nil
	default:
		return nil, fmt.Errorf("services: 不支持解析该歌词格式")
	}
}
