package ui

// 听歌识曲页三态帧测试：能力提示、idle 入口、loaded（置信度尾注）、empty、error、
// 以及依赖未接线时的 unavailable。用 Tester 建帧断言文本，不起网络/播放。

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func audioMatchDeps() ShellDeps {
	return ShellDeps{
		AudioMatchCaptureAvailable: func() bool { return true },
		AudioMatchListen: func(context.Context) (*AudioMatchResult, error) {
			return &AudioMatchResult{}, nil
		},
		AudioMatchRecognizeFile: func(context.Context, string) (*AudioMatchResult, error) {
			return &AudioMatchResult{}, nil
		},
		PickAudioFile: func() (string, error) { return "", nil },
	}
}

func frameAudioMatch(t *testing.T, s *Shell) *ui.Tester {
	t.Helper()
	s.page = pageAudioMatch
	tt := ui.NewTesterWith(ShellView(s), 1100, 720, ui.TesterOptions{})
	tt.Frame()
	return tt
}

func TestAudioMatchPageIdleAndLoaded(t *testing.T) {
	s := newTestShell(audioMatchDeps())
	tt := frameAudioMatch(t, s)
	// idle：标题 + 采集可用时的「开始识别」入口 + 文件入口。
	if !tt.HasText("听歌识曲") || !tt.HasText("开始识别（录 8 秒）") || !tt.HasText("选择音频文件识别") {
		t.Fatal("idle 态缺少标题或入口")
	}

	// loaded：注入一条带置信度的候选。
	score := 0.9
	s.beginAudioMatchLoad()
	gen := s.amGen
	s.applyAudioMatch(gen, &AudioMatchResult{Matches: []AudioMatchMatch{{
		Song: domain.SearchSong{SongSummary: domain.SongSummary{
			ID: "1", Title: "晴天", Artists: []domain.ArtistRef{{Name: "周杰伦"}},
		}},
		Confidence: &score,
	}}}, nil)
	tt.Frame()
	if !tt.HasText("晴天") || !tt.HasText("置信度 90%") {
		t.Fatal("loaded 态缺少歌曲行或置信度尾注")
	}
}

func TestAudioMatchPageEmptyAndError(t *testing.T) {
	s := newTestShell(audioMatchDeps())

	// empty：识别成功但无匹配。
	s.beginAudioMatchLoad()
	s.applyAudioMatch(s.amGen, &AudioMatchResult{}, nil)
	tt := frameAudioMatch(t, s)
	if !tt.HasText("没有识别到歌曲") {
		t.Fatal("empty 态缺少空提示")
	}

	// error：识别失败给简要原因。
	s.beginAudioMatchLoad()
	s.applyAudioMatch(s.amGen, nil, errors.New("网络连接失败"))
	tt.Frame()
	if !tt.HasText("识别失败") {
		t.Fatal("error 态缺少失败提示")
	}
}

func TestAudioMatchPageUnavailable(t *testing.T) {
	// 依赖全 nil：ensureAudioMatch 标 unavailable，页面提示未接入。
	s := newTestShell(ShellDeps{})
	tt := frameAudioMatch(t, s)
	if !tt.HasText("未接入听歌识曲服务") {
		t.Fatal("unavailable 态缺少未接入提示")
	}
}
