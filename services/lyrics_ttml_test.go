package services

import (
	"errors"
	"testing"
	"time"

	"probe/apierr"
)

func ttmlKind(err error) string {
	var apiErr *apierr.ApiError
	if errors.As(err, &apiErr) {
		return apiErr.Kind
	}
	return ""
}

const mediaTTMLFixture = `<?xml version="1.0" encoding="UTF-8"?>
<tt xmlns="http://www.w3.org/ns/ttml" xmlns:ttm="http://www.w3.org/ns/ttml#metadata" xmlns:itunes="http://music.apple.com/lyric-ttml-internal">
  <head><metadata>
    <ttm:agent xml:id="lead" type="person"><ttm:name>Alice</ttm:name></ttm:agent>
    <ttm:agent xml:id="back" type="person"><ttm:name>Bob</ttm:name></ttm:agent>
  </metadata></head>
  <body><div itunes:songPart="Chorus">
    <p xml:id="line-1" ttm:agent="lead" begin="10s" end="14s"><span begin="0s" end="1s">甲👩🏽‍🚀</span><span ttm:role="x-bg" ttm:agent="back" begin="1s" end="3s"><span begin="0s" end="2s">和声</span><span ttm:role="x-translation">Harmony</span></span><span ttm:role="x-translation">Main</span><span ttm:role="x-roman">jiǎ</span></p>
  </div></body>
</tt>`

const appleTTMLFixture = `<tt xmlns="http://www.w3.org/ns/ttml" xmlns:ttm="http://www.w3.org/ns/ttml#metadata" xmlns:itunes="http://music.apple.com/lyric-ttml-internal" itunes:timing="Word">
  <body><div itunes:songPart="Chorus">
    <p ttm:agent="v1" begin="0:10.000" end="0:14.000"><span begin="0:10.000" end="0:11.000">甲👩🏽‍🚀</span><span ttm:role="x-bg" ttm:agent="v2" begin="0:11.000" end="0:13.000"><span begin="0:11.000" end="0:13.000">和声</span></span></p>
  </div></body>
</tt>`

// media profile：背景声部（x-bg）不进主文本；x-translation/x-roman 落到
// translation/romanization；逐字片段保留绝对时间。
func TestParseTTMLMediaProfile(t *testing.T) {
	doc, err := parseTTML(mediaTTMLFixture)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Synced || len(doc.Lines) != 1 {
		t.Fatalf("doc=%+v", doc)
	}
	line := doc.Lines[0]
	if line.Text != "甲👩🏽‍🚀" {
		t.Fatalf("主文本=%q（背景声部不应进主文本）", line.Text)
	}
	if line.At != 10*time.Second {
		t.Fatalf("起始=%v", line.At)
	}
	if line.Translation != "Main" || line.Romanization != "jiǎ" {
		t.Fatalf("译文/音译=%q/%q", line.Translation, line.Romanization)
	}
	if len(line.Words) != 1 {
		t.Fatalf("逐字=%+v", line.Words)
	}
	w := line.Words[0]
	if w.At != 10*time.Second || w.Duration != time.Second || w.Text != "甲👩🏽‍🚀" {
		t.Fatalf("逐字片段=%+v", w)
	}
}

// Apple profile：begin/end 为绝对媒体时间（mm:ss.f）。
func TestParseTTMLAppleProfile(t *testing.T) {
	doc, err := parseTTML(appleTTMLFixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 {
		t.Fatalf("doc=%+v", doc)
	}
	line := doc.Lines[0]
	if line.Text != "甲👩🏽‍🚀" || line.At != 10*time.Second {
		t.Fatalf("行=%+v", line)
	}
	if line.Translation != "" || line.Romanization != "" {
		t.Fatalf("apple 无译文/音译：%q/%q", line.Translation, line.Romanization)
	}
	if len(line.Words) != 1 || line.Words[0].At != 10*time.Second || line.Words[0].Duration != time.Second {
		t.Fatalf("逐字=%+v", line.Words)
	}
}

func TestIsTTML(t *testing.T) {
	yes := []string{
		`<?xml version="1.0"?><tt/>`,
		`<tt xmlns="http://www.w3.org/ns/ttml"></tt>`,
		"\ufeff  \n<tt xmlns=\"http://www.w3.org/ns/ttml\"/>",
		`<foo xmlns="http://www.w3.org/ns/ttml"></foo>`,
	}
	for _, s := range yes {
		if !isTTML(s) {
			t.Errorf("应识别为 TTML：%q", s)
		}
	}
	for _, s := range []string{"[00:01.00]普通歌词", "", "<html></html>"} {
		if isTTML(s) {
			t.Errorf("不应识别为 TTML：%q", s)
		}
	}
}

func ttmlDoc(inner string) string {
	return `<tt xmlns="http://www.w3.org/ns/ttml" xmlns:ttm="http://www.w3.org/ns/ttml#metadata"><body><div>` + inner + `</div></body></tt>`
}

// 18 位小数四舍五入到公开毫秒：0.000…001s 舍去，0.999…999s 进位。
func TestParseTTMLTimeRounding(t *testing.T) {
	doc, err := parseTTML(ttmlDoc(`<p begin="1.000000000000000001s" end="2s">a</p><p begin="1.999999999999999999s" end="3s">b</p>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 2 {
		t.Fatalf("lines=%+v", doc.Lines)
	}
	if doc.Lines[0].At != 1*time.Second {
		t.Fatalf("line0 At=%v，期望 1s", doc.Lines[0].At)
	}
	if doc.Lines[1].At != 2*time.Second {
		t.Fatalf("line1 At=%v，期望 2s（进位）", doc.Lines[1].At)
	}
}

// 超大时间溢出 → numeric_overflow。
func TestParseTTMLOverflow(t *testing.T) {
	_, err := parseTTML(ttmlDoc(`<p begin="99999999999999999999s" end="100000000000000000000s">a</p>`))
	if ttmlKind(err) != apierr.KindNumericOverflow {
		t.Fatalf("kind=%q err=%v", ttmlKind(err), err)
	}
}

// timeContainer=seq 明确不支持。
func TestParseTTMLUnsupportedSeq(t *testing.T) {
	_, err := parseTTML(ttmlDoc(`<p begin="0s" end="1s" timeContainer="seq">a</p>`))
	if ttmlKind(err) != apierr.KindUnsupported {
		t.Fatalf("kind=%q err=%v", ttmlKind(err), err)
	}
}

// 非法 XML → decode。
func TestParseTTMLInvalidXML(t *testing.T) {
	_, err := parseTTML(`<tt xmlns="http://www.w3.org/ns/ttml"><body>`)
	if ttmlKind(err) != apierr.KindDecode {
		t.Fatalf("kind=%q err=%v", ttmlKind(err), err)
	}
}

// DTD 明确不支持。
func TestParseTTMLRejectsDTD(t *testing.T) {
	src := `<!DOCTYPE tt SYSTEM "x"><tt xmlns="http://www.w3.org/ns/ttml"><body><div><p begin="0s" end="1s">a</p></div></body></tt>`
	_, err := parseTTML(src)
	if ttmlKind(err) != apierr.KindUnsupported {
		t.Fatalf("kind=%q err=%v", ttmlKind(err), err)
	}
}

// DecodeLyrics 支持显式 ttml 格式，也会从 text 内容自动识别 TTML。
func TestDecodeLyricsTTML(t *testing.T) {
	doc, err := DecodeLyrics("ttml", "text", mediaTTMLFixture)
	if err != nil || len(doc.Lines) != 1 {
		t.Fatalf("显式 ttml：doc=%+v err=%v", doc, err)
	}
	doc, err = DecodeLyrics("text", "text", mediaTTMLFixture)
	if err != nil || len(doc.Lines) != 1 || doc.Lines[0].Translation != "Main" {
		t.Fatalf("text 自动识别 TTML：doc=%+v err=%v", doc, err)
	}
}
