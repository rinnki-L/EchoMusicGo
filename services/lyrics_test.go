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

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

func buildKRC(t *testing.T, plain string) string {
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
		return []byte(`{"status":200,"candidates":[{"id":"137","accesskey":"ak","song":"歌","duration":100}]}`), nil
	case strings.HasSuffix(ep.Path, "/download"):
		return []byte(`{"status":200,"error_code":0,"contenttype":0,"content":"` + f.krc + `"}`), nil
	default:
		return nil, errors.New("unexpected path")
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
