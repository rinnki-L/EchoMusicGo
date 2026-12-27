package main

// 听歌时长归属回归：自动续播（SetNext）与手动 Play 必须共用同一结算函数，
// 连播时每一曲的时长都记到它自己名下（既不漏结算上一曲，也不把时长错记到
// 上一曲）。这里直接驱动 appServices 上的共用结算/归属函数，模拟「手动播放 A
// →自然播完自动续播 B→再手动切到 C」的切曲序列，并读回每曲的 listened_ms。

import (
	"testing"
	"time"

	"probe/services"
	"probe/store"
)

func TestSwitchListenedSongAttributesDurationAcrossAutoAdvance(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	lib, err := store.OpenLibrary(st.Dir())
	if err != nil {
		t.Fatalf("open library: %v", err)
	}
	pb := services.NewPlayback(st, lib, nil, nil)
	a := &appServices{playback: pb}

	base := time.Unix(1700000000, 0)

	// 手动播放 A：起播写一行（次数锚点），把它记为当前听歌归属。
	if err := lib.RecordPlay("A", base, "playback"); err != nil {
		t.Fatalf("record A: %v", err)
	}
	a.setListenedSong("A")

	// 自然播完自动续播到 B：先结算 A（用其最终媒体位置 100s），再切归属到 B。
	if err := lib.RecordPlay("B", base.Add(time.Second), "playback"); err != nil {
		t.Fatalf("record B: %v", err)
	}
	a.switchListenedSong("", 100000)
	a.setListenedSong("B")

	// 再手动切到 C：结算 B（80s），归属切到 C。
	if err := lib.RecordPlay("C", base.Add(2*time.Second), "playback"); err != nil {
		t.Fatalf("record C: %v", err)
	}
	a.switchListenedSong("", 80000)
	a.setListenedSong("C")

	stats, err := lib.PlayStats(base.Add(time.Hour), 100)
	if err != nil {
		t.Fatalf("play stats: %v", err)
	}
	got := map[string]int64{}
	for _, s := range stats.All.TopSongs {
		got[s.Key] = s.ListenedMS
	}
	if got["A"] != 100000 {
		t.Fatalf("A listened=%d，想要 100000（自动续播应结算上一曲）", got["A"])
	}
	if got["B"] != 80000 {
		t.Fatalf("B listened=%d，想要 80000（续播出的曲应归到自己名下）", got["B"])
	}
	if got["C"] != 0 {
		t.Fatalf("C listened=%d，想要 0（尚未结算）", got["C"])
	}
}

// 续播到队尾（没有再下一曲）时也要结算结束曲的时长，不能因为不续播就漏记。
func TestSwitchListenedSongSettlesEndOfQueueTrack(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	lib, err := store.OpenLibrary(st.Dir())
	if err != nil {
		t.Fatalf("open library: %v", err)
	}
	a := &appServices{playback: services.NewPlayback(st, lib, nil, nil)}

	base := time.Unix(1700000000, 0)
	if err := lib.RecordPlay("Z", base, "playback"); err != nil {
		t.Fatalf("record Z: %v", err)
	}
	a.setListenedSong("Z")

	// 队尾自然播完：结算 Z，归属清空（不再续播）。
	a.switchListenedSong("", 45500)

	stats, err := lib.PlayStats(base.Add(time.Hour), 100)
	if err != nil {
		t.Fatalf("play stats: %v", err)
	}
	var got int64 = -1
	for _, s := range stats.All.TopSongs {
		if s.Key == "Z" {
			got = s.ListenedMS
		}
	}
	if got != 45500 {
		t.Fatalf("Z listened=%d，想要 45500（队尾曲也要结算）", got)
	}
	a.listenMu.Lock()
	id := a.listenedSongID
	a.listenMu.Unlock()
	if id != "" {
		t.Fatalf("队尾结算后归属应清空，实际 %q", id)
	}
}
