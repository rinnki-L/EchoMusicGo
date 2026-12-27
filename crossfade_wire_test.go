package main

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"probe/domain"
	"probe/player"
	"probe/services"
	"probe/store"
)

func TestMaybeCrossfadeAdvancesQueueAtWindow(t *testing.T) {
	oldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(wavForTest(8000))
	}))
	newSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(wavForTest(8000))
	}))
	defer oldSrv.Close()
	defer newSrv.Close()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	lib, err := store.OpenLibrary(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	p := player.New()
	p.SetCrossfade(player.CrossfadeSettings{Enabled: true, Duration: 250 * time.Millisecond, Curve: player.FadeEqualPower})
	q := services.NewQueue(
		domain.SearchSong{SongSummary: domain.SongSummary{ID: "1", Title: "旧"}},
		domain.SearchSong{SongSummary: domain.SongSummary{ID: "2", Title: "新"}},
	)
	s := &appServices{
		st: st, lib: lib, p: p, queue: q,
		playback:         services.NewPlayback(st, lib, nil, p),
		cachePlayedSong:  func(domain.SearchSong) {},
		updateNowPlaying: func(domain.SearchSong) {},
	}
	defer p.Close()
	if err := p.Open(context.Background(), player.Source{URL: oldSrv.URL + "/old"}); err != nil {
		t.Fatal(err)
	}
	p.Play()
	p.SetVolume(0.8)
	p.Seek(980 * time.Millisecond)
	nextSrc := player.Source{URL: newSrv.URL + "/new"}
	if err := p.Preload(context.Background(), nextSrc); err != nil {
		t.Fatal(err)
	}
	s.setPreparedNext("2", nextSrc)

	s.maybeCrossfade()
	if q.Index() != 1 {
		t.Fatalf("交叠后队列索引=%d want 1", q.Index())
	}
	if got := p.Source().URL; got != nextSrc.URL {
		t.Fatalf("交叠后 Source=%q want %q", got, nextSrc.URL)
	}
	time.Sleep(350 * time.Millisecond)
	if p.Crossfading() {
		t.Fatal("交叠应结束")
	}
}

func wavForTest(frames int) []byte {
	const rate, channels, bits = 8000, 1, 16
	data := make([]byte, frames*channels*bits/8)
	for i := 0; i < frames; i++ {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(int16(i*97%30000)))
	}
	buf := make([]byte, 44+len(data))
	copy(buf, "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+len(data)))
	copy(buf[8:], "WAVE")
	copy(buf[12:], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1)
	binary.LittleEndian.PutUint16(buf[22:], channels)
	binary.LittleEndian.PutUint32(buf[24:], rate)
	binary.LittleEndian.PutUint32(buf[28:], rate*channels*bits/8)
	binary.LittleEndian.PutUint16(buf[32:], channels*bits/8)
	binary.LittleEndian.PutUint16(buf[34:], bits)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(len(data)))
	copy(buf[44:], data)
	return buf
}
