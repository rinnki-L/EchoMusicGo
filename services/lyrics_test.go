package services

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"probe/api/search_lyric"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

func buildKRC(t testing.TB, plain string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write([]byte(plain)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	payload := buf.Bytes()
	for i := range payload {
		payload[i] ^= krcKey[i%len(krcKey)]
	}
	return base64.StdEncoding.EncodeToString(append([]byte("krc1"), payload...))
}

func TestDecodeKRC(t *testing.T) {
	plain := strings.Join([]string{
		"[id:$00000000]",
		"[ti:测试]",
		"[offset:200]",
		"[1000,500]<0,100,0>Hello <100,100,0>world",
		"[3000,400]<0,120,0>第二行",
	}, "\n")
	doc, err := DecodeLyrics("krc", "base64", buildKRC(t, plain))
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Synced || len(doc.Lines) != 2 {
		t.Fatalf("doc=%+v", doc)
	}
	if doc.Lines[0].Text != "Hello world" || doc.Lines[0].At != 1200*time.Millisecond {
		t.Fatalf("line0=%+v", doc.Lines[0])
	}
	if doc.Lines[1].At != 3200*time.Millisecond {
		t.Fatalf("line1=%+v", doc.Lines[1])
	}
}

// KRC 的逐字时间轴必须保留：每段有绝对起始（行起始 + 段偏移 + [offset:]）
// 与时长，整行文本仍由片段拼成（对齐 LyricParser.cpp:299-318）。
func TestDecodeKRCWordTimings(t *testing.T) {
	plain := strings.Join([]string{
		"[offset:200]",
		"[1000,900]<0,300,0>晴天 <300,300,0>的 <600,300,0>故事",
	}, "\n")
	doc, err := DecodeLyrics("krc", "base64", buildKRC(t, plain))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 {
		t.Fatalf("lines=%+v", doc.Lines)
	}
	line := doc.Lines[0]
	if line.Text != "晴天 的 故事" {
		t.Fatalf("text=%q", line.Text)
	}
	if line.At != 1200*time.Millisecond {
		t.Fatalf("line at=%v", line.At)
	}
	if len(line.Words) != 3 {
		t.Fatalf("words=%+v", line.Words)
	}
	want := []struct {
		at   time.Duration
		dur  time.Duration
		text string
	}{
		{1200 * time.Millisecond, 300 * time.Millisecond, "晴天 "},
		{1500 * time.Millisecond, 300 * time.Millisecond, "的 "},
		{1800 * time.Millisecond, 300 * time.Millisecond, "故事"},
	}
	for i, w := range want {
		got := line.Words[i]
		if got.At != w.at || got.Duration != w.dur || got.Text != w.text {
			t.Errorf("word[%d]=%+v，期望 %+v", i, got, w)
		}
	}
}

// 纯文本 KRC 行（没有片段标签）没有逐字数据，退回整行文本。
func TestDecodeKRCWithoutWordTags(t *testing.T) {
	doc, err := DecodeLyrics("krc", "base64", buildKRC(t, "[1000,500]纯文本一行"))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].Text != "纯文本一行" {
		t.Fatalf("doc=%+v", doc)
	}
	if doc.Lines[0].Words != nil {
		t.Fatalf("没有片段标签时 Words 应为 nil: %+v", doc.Lines[0].Words)
	}
}

// 畸形片段标签：非数字、段数不足、未闭合都不产生片段；整行退回原文
// （与上游 krcRow 的 row.text = captured(3) 一致，不吞掉原文）。
func TestDecodeKRCMalformedWordTags(t *testing.T) {
	cases := []struct {
		body string
		text string
	}{
		{"<a,b,c>词", "<a,b,c>词"},
		{"<0,100>词", "<0,100>词"},
		{"<0,100,0,9>词", "<0,100,0,9>词"},
		{"<0,100,0词", "<0,100,0词"},
	}
	for _, tc := range cases {
		doc, err := DecodeLyrics("krc", "base64", buildKRC(t, "[0,500]"+tc.body))
		if err != nil {
			t.Fatalf("%q: %v", tc.body, err)
		}
		if len(doc.Lines) != 1 {
			t.Fatalf("%q: lines=%+v", tc.body, doc.Lines)
		}
		if doc.Lines[0].Text != tc.text {
			t.Errorf("%q: text=%q，期望 %q", tc.body, doc.Lines[0].Text, tc.text)
		}
		if len(doc.Lines[0].Words) != 0 {
			t.Errorf("%q: 畸形标签不应产生片段: %+v", tc.body, doc.Lines[0].Words)
		}
	}

	// 合法片段后面跟未闭合的 '<'：上游正则只取到下一个 '<'，片段保留，
	// 未闭合部分被丢弃（LyricParser.cpp:305-313 的 ([^<]*)）。
	doc, err := DecodeLyrics("krc", "base64", buildKRC(t, "[0,500]<0,100,0>词<未闭合"))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].Text != "词" || len(doc.Lines[0].Words) != 1 {
		t.Fatalf("未闭合尾部处理不符: %+v", doc.Lines)
	}
}

// 逐字片段总数超预算 → resource_limit（LyricParser.cpp:21 MaxWords）。
func TestDecodeKRCWordLimit(t *testing.T) {
	var body strings.Builder
	for i := 0; i < maxLyricWords+1; i++ {
		body.WriteString("<0,10,0>字")
	}
	_, err := DecodeLyrics("krc", "base64", buildKRC(t, "[0,500]"+body.String()))
	if err == nil {
		t.Fatal("超过逐字片段预算应报错")
	}
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindResourceLimit {
		t.Fatalf("kind=%v", err)
	}
}

// 纯 LRC 不产生逐字数据，调用方必须能退回整行显示。
func TestDecodeLRCWithoutWords(t *testing.T) {
	doc, err := DecodeLyrics("lrc", "text", "[00:01.00]第一行\n[00:02.00]第二行")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range doc.Lines {
		if line.Words != nil {
			t.Fatalf("LRC 行不应带逐字片段: %+v", line)
		}
	}
}

func TestDecodeKRCRejectsBadInput(t *testing.T) {
	cases := []string{
		base64.StdEncoding.EncodeToString([]byte("nope")), // 缺 krc1
		"!!!not-base64",
	}
	for _, encoded := range cases {
		if _, err := DecodeLyrics("krc", "base64", encoded); err == nil {
			t.Errorf("%q 应报错", encoded)
		}
	}
}

func TestDecodeLRC(t *testing.T) {
	raw := strings.Join([]string{
		"[ar:歌手]",
		"[offset:500]",
		"[00:01.00]第一行",
		"[00:02.50][00:03.50]重复行",
		"[00:04.00]<00:04.00>增强<00:04.50>标签",
	}, "\n")
	doc, err := DecodeLyrics("lrc", "text", raw)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Synced || len(doc.Lines) != 4 {
		t.Fatalf("lines=%d doc=%+v", len(doc.Lines), doc)
	}
	if doc.Lines[0].At != 1500*time.Millisecond || doc.Lines[0].Text != "第一行" {
		t.Fatalf("line0=%+v", doc.Lines[0])
	}
	if doc.Lines[1].Text != "重复行" || doc.Lines[2].Text != "重复行" {
		t.Fatalf("多时间戳行未展开: %+v", doc.Lines[:3])
	}
	if doc.Lines[3].Text != "增强标签" {
		t.Fatalf("增强标签未剥离: %q", doc.Lines[3].Text)
	}
}

func TestDecodePlainTextNotSynced(t *testing.T) {
	doc, err := DecodeLyrics("text", "base64", base64.StdEncoding.EncodeToString([]byte("第一行\n第二行")))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Synced || len(doc.Lines) != 1 {
		t.Fatalf("doc=%+v", doc)
	}
	if doc.Lines[0].Text != "第一行\n第二行" {
		t.Fatalf("text=%q", doc.Lines[0].Text)
	}
}

func TestDecodeLyricsLimits(t *testing.T) {
	if _, err := DecodeLyrics("krc", "base64", strings.Repeat("A", maxLyricEncodedBytes+1)); err == nil {
		t.Fatal("超限输入应报 resource_limit")
	} else {
		var apiErr *apierr.ApiError
		if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindResourceLimit {
			t.Fatalf("kind=%v", err)
		}
	}
	if _, err := DecodeLyrics("ttml", "text", "<tt/>"); err == nil {
		t.Fatal("不支持的格式应报错")
	}
}

func TestLyricsAt(t *testing.T) {
	doc := &Lyrics{
		Synced: true,
		Lines: []LyricLine{
			{At: 1 * time.Second, Text: "a"},
			{At: 2 * time.Second, Text: "b"},
			{At: 3 * time.Second, Text: "c"},
		},
	}
	line, next, ok := doc.At(0)
	if !ok || line != "a" || next != "b" {
		t.Fatalf("0s: %q %q %v", line, next, ok)
	}
	line, next, _ = doc.At(2500 * time.Millisecond)
	if line != "b" || next != "c" {
		t.Fatalf("2.5s: %q %q", line, next)
	}
	line, next, _ = doc.At(10 * time.Second)
	if line != "c" || next != "" {
		t.Fatalf("10s: %q %q", line, next)
	}
	if _, _, ok := (&Lyrics{}).At(0); ok {
		t.Fatal("空文档 ok 应为 false")
	}
}

// fakeLyricClient 按 path 返回 search_lyric / lyric 的固定响应。
type fakeLyricClient struct {
	krc string
}

func (f fakeLyricClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	switch {
	case strings.HasSuffix(ep.Path, "/v1/search"):
		return []byte(`{"status":200,"candidates":[` +
			`{"id":"137","accesskey":"ak","singer":"歌手甲","nickname":"昵称","song":"歌","duration":100,"product_from":"官方推荐歌词","language":"zh","krctype":1,"score":90,"contenttype":0},` +
			`{"id":"138","accesskey":"ak2","singer":"歌手乙","song":"歌2","duration":101,"product_from":"ugc","language":"en","krctype":3,"contenttype":2}` +
			`]}`), nil
	case strings.HasSuffix(ep.Path, "/download"):
		return []byte(`{"status":200,"error_code":0,"contenttype":0,"content":"` + f.krc + `"}`), nil
	default:
		return nil, errors.New("unexpected path")
	}
}

// Candidates 暴露全部候选（man=yes），字段映射到端点 DTO：来源 ID/AccessKey、
// 标题、歌手、时长、来源标签、语言与逐字标记。
func TestLyricsServiceCandidates(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureDevice(st); err != nil {
		t.Fatal(err)
	}
	krc := buildKRC(t, "[0,500]<0,100,0>hello")
	svc := NewLyrics(st, fakeLyricClient{krc: krc})
	cands, err := svc.Candidates(context.Background(), domainSong("1", "h", 200000))
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 2 {
		t.Fatalf("候选数=%d，期望 2：%+v", len(cands), cands)
	}
	c := cands[0]
	if c.SourceID != "137" || c.AccessKey != "ak" || c.Title != "歌" ||
		c.Artist != "歌手甲" || c.SourceLabel != "官方推荐歌词" || c.Language != "zh" {
		t.Fatalf("候选字段映射不符：%+v", c)
	}
	if c.DurationMS == nil || *c.DurationMS != 100 {
		t.Fatalf("候选时长不符：%+v", c.DurationMS)
	}
	if c.WordTimed == nil || !*c.WordTimed {
		t.Fatalf("krctype=1 应标记逐字：%+v", c.WordTimed)
	}
	if cands[1].WordTimed != nil {
		t.Fatalf("krctype=3 不应标记逐字：%+v", cands[1].WordTimed)
	}
}

// 没有候选时 Candidates 返回空切片而非错误。
func TestLyricsServiceCandidatesEmpty(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureDevice(st); err != nil {
		t.Fatal(err)
	}
	svc := NewLyrics(st, emptyLyricClient{})
	cands, err := svc.Candidates(context.Background(), domainSong("1", "h", 1000))
	if err != nil {
		t.Fatalf("空候选不应报错：%v", err)
	}
	if len(cands) != 0 {
		t.Fatalf("候选应为空：%+v", cands)
	}
}

// emptyLyricClient 让 search 返回空候选。
type emptyLyricClient struct{}

func (emptyLyricClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	if strings.HasSuffix(ep.Path, "/v1/search") {
		return []byte(`{"status":404,"candidates":[]}`), nil
	}
	return nil, errors.New("unexpected path")
}

// downloadFailClient 让 search 返回一个候选、download 直接报错。
type downloadFailClient struct{}

func (downloadFailClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	if strings.HasSuffix(ep.Path, "/v1/search") {
		return []byte(`{"status":200,"candidates":[{"id":"137","accesskey":"ak","song":"歌"}]}`), nil
	}
	return nil, errors.New("download boom")
}

// decodeFailClient 让 download 返回非法 base64，触发解码失败。
type decodeFailClient struct{}

func (decodeFailClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	if strings.HasSuffix(ep.Path, "/v1/search") {
		return []byte(`{"status":200,"candidates":[{"id":"137","accesskey":"ak","song":"歌"}]}`), nil
	}
	return []byte(`{"status":200,"error_code":0,"contenttype":0,"content":"!!!not-base64"}`), nil
}

// FetchCandidate 显式区分成功/空候选/下载失败/解码失败，SelectCandidate 越界
// 视为空候选。
func TestFetchCandidateStatuses(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureDevice(st); err != nil {
		t.Fatal(err)
	}
	song := domainSong("1", "h", 1000)
	cand := search_lyric.Candidate{SourceID: "137", AccessKey: "ak"}

	// 成功。
	okSvc := NewLyrics(st, fakeLyricClient{krc: buildKRC(t, "[0,500]<0,100,0>hello")})
	doc, status, err := okSvc.FetchCandidate(context.Background(), song, cand)
	if err != nil || status != LyricFetchOK || doc == nil || len(doc.Lines) != 1 {
		t.Fatalf("成功取候选：doc=%+v status=%v err=%v", doc, status, err)
	}

	// 空候选。
	if doc, status, err = okSvc.FetchCandidate(context.Background(), song, search_lyric.Candidate{}); err != nil || status != LyricFetchNoCandidate || doc != nil {
		t.Fatalf("空候选：doc=%+v status=%v err=%v", doc, status, err)
	}

	// 下载失败。
	failSvc := NewLyrics(st, downloadFailClient{})
	if _, status, err = failSvc.FetchCandidate(context.Background(), song, cand); err == nil || status != LyricFetchDownloadFailed {
		t.Fatalf("下载失败：status=%v err=%v", status, err)
	}

	// 解码失败。
	decSvc := NewLyrics(st, decodeFailClient{})
	if _, status, err = decSvc.FetchCandidate(context.Background(), song, cand); err == nil || status != LyricFetchDecodeFailed {
		t.Fatalf("解码失败：status=%v err=%v", status, err)
	}

	// SelectCandidate 越界 → 空候选。
	if _, status, err = okSvc.SelectCandidate(context.Background(), song, []search_lyric.Candidate{cand}, 9); err != nil || status != LyricFetchNoCandidate {
		t.Fatalf("越界选择：status=%v err=%v", status, err)
	}
	// SelectCandidate 命中 → 成功。
	if _, status, err = okSvc.SelectCandidate(context.Background(), song, []search_lyric.Candidate{cand}, 0); err != nil || status != LyricFetchOK {
		t.Fatalf("命中选择：status=%v err=%v", status, err)
	}
}

func TestLyricsServiceFetch(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureDevice(st); err != nil {
		t.Fatal(err)
	}
	krc := buildKRC(t, "[0,500]<0,100,0>hello")
	svc := NewLyrics(st, fakeLyricClient{krc: krc})
	duration := uint64(200000)
	doc, err := svc.Fetch(context.Background(), domainSong("1", "h", duration))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].Text != "hello" {
		t.Fatalf("doc=%+v", doc)
	}
}

func domainSong(id, hash string, durationMS uint64) domain.SearchSong {
	return domain.SearchSong{SongSummary: domain.SongSummary{
		ID: id, Hash: hash, DurationMS: &durationMS,
	}}
}
