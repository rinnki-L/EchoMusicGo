package services

// 投屏死锁回归：自然播完的同一刻断开投屏。
//
// 历史缺陷：Session 的轮询 goroutine 在 pollOnce 里同步调用 onEnded →
// CastService.fireEnded → 接线层的 PlaySong，而 PlaySong 阻塞等待 CastService
// 的单一 worker；worker 清理会话时（doDisconnect → Session.Close）又要等轮询
// goroutine 退出。于是 worker 等轮询、轮询再等 worker，双向永久卡死。
//
// 这里用一个能跑到终点的假渲染器 + 受控时序复现：让轮询先检出自然结束、进入
// onEnded 回调（用一条阻塞回调代表 PlaySong 等 worker），再触发断开，断言断开
// 能在限定时间内完成。修复后 fireEnded 异步派发，轮询不被回调卡住，Close 正常返回。

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"probe/cast"
	"probe/domain"
	"probe/player"
)

// endableRenderer 是一个可控的 DLNA 渲染器：报告固定的时长/位置，播放态可切换。
type endableRenderer struct {
	mu         sync.Mutex
	uri        string
	playing    bool
	position   time.Duration
	duration   time.Duration
	volume     int
	playedOnce bool
	playedPoll chan struct{} // 第一次「播放中被轮询」时关闭，表示 seenPlay 已建立
}

func (f *endableRenderer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	action := soapAction(req.Header.Get("SOAPAction"))
	f.mu.Lock()
	var out strings.Builder
	switch action {
	case "SetAVTransportURI":
		f.uri = tagValue(string(body), "CurrentURI")
	case "Play":
		f.playing = true
	case "Pause":
		f.playing = false
	case "Stop":
		f.playing = false
		f.position = 0
	case "GetPositionInfo":
		out.WriteString("<TrackURI>" + f.uri + "</TrackURI>")
		out.WriteString("<RelTime>" + formatDuration(f.position) + "</RelTime>")
		out.WriteString("<TrackDuration>" + formatDuration(f.duration) + "</TrackDuration>")
	case "GetTransportInfo":
		state := "STOPPED"
		if f.playing {
			state = "PLAYING"
			if !f.playedOnce && f.playedPoll != nil {
				f.playedOnce = true
				close(f.playedPoll)
			}
		}
		out.WriteString("<CurrentTransportState>" + state + "</CurrentTransportState>")
	case "GetVolume":
		out.WriteString("<CurrentVolume>" + itoa64(int64(f.volume)) + "</CurrentVolume>")
	case "SetVolume":
		if n := tagValue(string(body), "DesiredVolume"); n != "" {
			f.volume = atod(n)
		}
		out.WriteString("<CurrentVolume>" + itoa64(int64(f.volume)) + "</CurrentVolume>")
	}
	f.mu.Unlock()
	resp := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<u:` + action + `Response xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">` + out.String() +
		`</u:` + action + `Response></s:Body></s:Envelope>`
	_, _ = w.Write([]byte(resp))
}

func (f *endableRenderer) setPlaying(playing bool) {
	f.mu.Lock()
	f.playing = playing
	f.mu.Unlock()
}

// formatDuration 把时长格式化成 SOAP 的 H:MM:SS（与 cast 包 parseTime 对齐）。
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	return itoa64(h) + ":" + twoDigit(int(m)) + ":" + twoDigit(int(s))
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + itoa64(int64(n))
	}
	return itoa64(int64(n))
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func atod(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func TestCastNaturalEndWhileDisconnectingNoDeadlock(t *testing.T) {
	rend := &endableRenderer{
		duration:   60 * time.Second,
		position:   60 * time.Second, // 起播就贴着终点，便于自然结束判定
		volume:     40,
		playedPoll: make(chan struct{}),
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>`+
			`<deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>`+
			`<friendlyName>终点音箱</friendlyName><manufacturer>ACME</manufacturer><modelName>X1</modelName>`+
			`<UDN>uuid:endtest</UDN><serviceList>`+
			`<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><serviceId>av</serviceId><controlURL>`+srv.URL+`/av</controlURL></service>`+
			`<service><serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType><serviceId>rc</serviceId><controlURL>`+srv.URL+`/rc</controlURL></service>`+
			`</serviceList></device></root>`)
	})
	mux.Handle("/av", rend)
	mux.Handle("/rc", rend)
	srv = httptest.NewServer(mux)
	defer srv.Close()

	resolve := func(ctx context.Context, song domain.SearchSong) (player.Source, error) {
		return player.Source{URL: srv.URL + "/audio.mp3"}, nil
	}
	c := NewCast(resolve)
	defer c.Close()

	dev, err := cast.LoadDevice(context.Background(), srv.URL+"/desc.xml")
	if err != nil {
		t.Fatalf("load device: %v", err)
	}
	const id = "uuid:endtest"
	c.mu.Lock()
	c.known[id] = &knownDevice{identity: id, location: srv.URL + "/desc.xml", address: "127.0.0.1", av: true, fetched: true, name: "终点音箱"}
	c.devices = map[string]*cast.Device{id: dev}
	c.mu.Unlock()

	dur := uint64(60000)
	song := domain.SearchSong{SongSummary: domain.SongSummary{ID: "1", Title: "歌", DurationMS: &dur}}
	c.Connect(id, &song)
	waitCast(t, c, func(s CastSnapshot) bool { return s.Active && s.HasMedia && s.Playing })

	// 等轮询在「播放中」跑过一次，建立 seenPlay/lastPos，自然结束判定才成立。
	select {
	case <-rend.playedPoll:
	case <-time.After(5 * time.Second):
		t.Fatal("轮询未在播放中采样，无法建立自然结束前提")
	}

	// 自然结束回调：模拟接线层 PlaySong 阻塞在 worker 上（<-release 一直不返回）。
	entered := make(chan struct{})
	release := make(chan struct{})
	c.SetOnEnded(func() {
		close(entered)
		<-release
	})

	// 让渲染器到达终点（位置保持在时长处、停止播放）。
	rend.setPlaying(false)

	// 轮询应在下一拍检出自然结束并进入 onEnded。
	select {
	case <-entered:
	case <-time.After(6 * time.Second):
		close(release)
		t.Fatal("轮询未检出自然结束")
	}

	// 关键：此刻回调仍阻塞（模拟 PlaySong 等 worker），同时发起断开。
	// 修复前：worker 在 doDisconnect → Session.Close 等轮询退出，而轮询卡在回调里 → 死锁。
	done := make(chan struct{})
	go func() {
		c.doDisconnect()
		close(done)
	}()
	select {
	case <-done:
		// 正常返回：死锁已修。
	case <-time.After(5 * time.Second):
		close(release) // 放掉卡住的回调，避免测试收尾自身挂死
		t.Fatal("自然播完的同时断开投屏发生了死锁")
	}
	close(release)
}
