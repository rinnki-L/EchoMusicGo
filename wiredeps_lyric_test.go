package main

import (
	"testing"
	"time"

	"probe/api/search_lyric"
	"probe/services"
)

func u64(v uint64) *uint64 { return &v }
func u32(v uint32) *uint32 { return &v }
func bptr(v bool) *bool    { return &v }

// mapLyricCandidates 把端点候选映射成界面 view model，字段不丢。
func TestMapLyricCandidates(t *testing.T) {
	cands := []search_lyric.Candidate{
		{
			SourceID: "137", AccessKey: "ak", Title: "歌", Artist: "甲", Nickname: "昵称",
			SourceLabel: "官方推荐歌词", Language: "zh",
			DurationMS: u64(200000), WordTimed: bptr(true), Scrollable: bptr(false), Score: u32(90),
		},
		{SourceID: "138", AccessKey: "ak2", Title: "歌2"},
	}
	rows := mapLyricCandidates(cands)
	if len(rows) != 2 {
		t.Fatalf("行数=%d", len(rows))
	}
	r := rows[0]
	if r.SourceID != "137" || r.AccessKey != "ak" || r.Title != "歌" || r.Artist != "甲" ||
		r.SourceLabel != "官方推荐歌词" || r.Language != "zh" {
		t.Fatalf("字段映射不符：%+v", r)
	}
	if !r.HasDuration || r.DurationMS != 200000 {
		t.Fatalf("时长映射不符：%+v", r)
	}
	if !r.WordTimed || r.Scrollable || r.Score != 90 {
		t.Fatalf("标记映射不符：%+v", r)
	}
	if rows[1].HasDuration || rows[1].WordTimed {
		t.Fatalf("缺省候不应有值：%+v", rows[1])
	}
}

// mapLyricDoc 把 services.Lyrics 映射成界面文档，逐字时间轴与译文/音译一并搬。
func TestMapLyricDoc(t *testing.T) {
	src := &services.Lyrics{Lines: []services.LyricLine{
		{
			At: time.Second, Text: "行", Translation: "译", Romanization: "ro",
			Words: []services.LyricWord{{At: time.Second, Duration: 500 * time.Millisecond, Text: "行"}},
		},
	}}
	doc := mapLyricDoc(src)
	if doc == nil || len(doc.Lines) != 1 {
		t.Fatalf("doc=%+v", doc)
	}
	line := doc.Lines[0]
	if line.Text != "行" || line.Translation != "译" || line.Romanization != "ro" || line.At != time.Second {
		t.Fatalf("行映射不符：%+v", line)
	}
	if len(line.Words) != 1 || line.Words[0].Duration != 500*time.Millisecond {
		t.Fatalf("逐字映射不符：%+v", line.Words)
	}
	// nil 输入返回 nil。
	if mapLyricDoc(nil) != nil {
		t.Fatal("nil 应返回 nil")
	}
}
