package ui

import "testing"

// convTag 是一个可辨识的假转换：非空档位给正文加前缀，便于断言“确实调用了”。
func convTag(text, profile string) string {
	if profile == "" {
		return text
	}
	return "[" + profile + "]" + text
}

// TestLyricConvertAppliedInRebuild 断言显示文档按档位转换正文/译文/音译/逐字，
// 关闭档位回到原文，且原始文档不被修改。
func TestLyricConvertAppliedInRebuild(t *testing.T) {
	s := NewShell(ShellDeps{Update: func(fn func()) { fn() }, ConvertLyricText: convTag})
	s.lyricDocRaw = &LyricDoc{Lines: []LyricLine{{
		At: 0, Text: "line1", Translation: "tr1", Romanization: "ro1",
		Words: []LyricWord{{At: 0, Text: "w1"}, {At: 500, Text: "w2"}},
	}}}

	s.lyricConvert = "s2t"
	s.rebuildLyricDoc()
	got := s.lyricDoc.Lines[0]
	if got.Text != "[s2t]line1" {
		t.Fatalf("Text=%q", got.Text)
	}
	if got.Translation != "[s2t]tr1" {
		t.Fatalf("Translation=%q", got.Translation)
	}
	if got.Romanization != "[s2t]ro1" {
		t.Fatalf("Romanization=%q", got.Romanization)
	}
	if got.Words[0].Text != "[s2t]w1" || got.Words[1].Text != "[s2t]w2" {
		t.Fatalf("Words=%+v", got.Words)
	}

	// 关闭后回到原文。
	s.lyricConvert = ""
	s.rebuildLyricDoc()
	if s.lyricDoc.Lines[0].Text != "line1" {
		t.Fatalf("关闭后 Text=%q, want line1", s.lyricDoc.Lines[0].Text)
	}

	// 原始文档必须保持未转换。
	if s.lyricDocRaw.Lines[0].Text != "line1" || s.lyricDocRaw.Lines[0].Words[0].Text != "w1" {
		t.Fatalf("原始文档被改写: %+v", s.lyricDocRaw.Lines[0])
	}
}

// TestChooseLyricConvertPersistsAndRebuilds 断言选择档位会保存、更新下标并立即
// 重建当前歌词（无需重新下载）。
func TestChooseLyricConvertPersistsAndRebuilds(t *testing.T) {
	var saved string
	s := NewShell(ShellDeps{
		Update:           func(fn func()) { fn() },
		ConvertLyricText: convTag,
		SaveLyricConvert: func(p string) error { saved = p; return nil },
	})
	s.lyricDocRaw = &LyricDoc{Lines: []LyricLine{{At: 0, Text: "古"}}}

	s.chooseLyricConvert("t2s")
	if saved != "t2s" {
		t.Fatalf("saved=%q, want t2s", saved)
	}
	if s.lyricConvert != "t2s" || s.lyricConvertPick != 1 {
		t.Fatalf("state=%q pick=%d", s.lyricConvert, s.lyricConvertPick)
	}
	if s.lyricDoc == nil || s.lyricDoc.Lines[0].Text != "[t2s]古" {
		t.Fatalf("未立即重建: %+v", s.lyricDoc)
	}
}

// TestNewShellLoadsLyricConvert 断言启动时从偏好读入档位并定位下标。
func TestNewShellLoadsLyricConvert(t *testing.T) {
	s := NewShell(ShellDeps{
		Update:           func(fn func()) { fn() },
		LoadLyricConvert: func() (string, error) { return "s2hk", nil },
	})
	if s.lyricConvert != "s2hk" {
		t.Fatalf("lyricConvert=%q, want s2hk", s.lyricConvert)
	}
	if s.lyricConvertPick != 4 {
		t.Fatalf("pick=%d, want 4", s.lyricConvertPick)
	}
}

// TestLyricConvertUnknownFallsBackOff 未知档位回落关闭。
func TestLyricConvertUnknownFallsBackOff(t *testing.T) {
	s := NewShell(ShellDeps{
		Update:           func(fn func()) { fn() },
		LoadLyricConvert: func() (string, error) { return "bogus", nil },
	})
	if s.lyricConvert != "" || s.lyricConvertPick != 0 {
		t.Fatalf("未知档位应回落关闭: %q/%d", s.lyricConvert, s.lyricConvertPick)
	}
	if normalizeLyricConvert("s2t") != "s2t" || normalizeLyricConvert("x") != "" {
		t.Fatal("normalizeLyricConvert 不符")
	}
}
