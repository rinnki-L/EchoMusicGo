package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"probe/cast"
	"probe/domain"
	"probe/player"
)

// countingRenderer 记录 SetVolume 被下发的次数与最终音量，供去抖测试。
type countingRenderer struct {
	mu       sync.Mutex
	uri      string
	playing  bool
	volume   int
	volCalls int
}

func (f *countingRenderer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	action := soapAction(r.Header.Get("SOAPAction"))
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
	case "GetPositionInfo":
		out.WriteString("<RelTime>0:00:00</RelTime><TrackDuration>0:03:00</TrackDuration><TrackURI>" + f.uri + "</TrackURI>")
	case "GetTransportInfo":
		st := "STOPPED"
		if f.playing {
			st = "PLAYING"
		}
		out.WriteString("<CurrentTransportState>" + st + "</CurrentTransportState>")
	case "GetVolume":
		out.WriteString("<CurrentVolume>" + strconv.Itoa(f.volume) + "</CurrentVolume>")
	case "SetVolume":
		f.volCalls++
		if n, err := strconv.Atoi(tagValue(string(body), "DesiredVolume")); err == nil {
			f.volume = n
		}
		out.WriteString("<CurrentVolume>" + strconv.Itoa(f.volume) + "</CurrentVolume>")
	}
	f.mu.Unlock()
	resp := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<u:` + action + `Response xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">` + out.String() +
		`</u:` + action + `Response></s:Body></s:Envelope>`
	_, _ = w.Write([]byte(resp))
}

// 连续 SetVolume 在 60ms 内合并为一次下发，最终音量取最后一个值。
func TestCastVolumeDebounce(t *testing.T) {
	rend := &countingRenderer{volume: 40}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>`+
			`<deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>`+
			`<friendlyName>去抖音箱</friendlyName><UDN>uuid:deb</UDN><serviceList>`+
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
	const id = "uuid:deb"
	c.mu.Lock()
	c.known[id] = &knownDevice{identity: id, location: srv.URL + "/desc.xml", address: "127.0.0.1", av: true, fetched: true, name: "去抖音箱"}
	c.devices = map[string]*cast.Device{id: dev}
	c.mu.Unlock()

	dur := uint64(180000)
	song := domain.SearchSong{SongSummary: domain.SongSummary{ID: "1", Title: "歌", DurationMS: &dur}}
	c.Connect(id, &song)
	waitCast(t, c, func(s CastSnapshot) bool { return s.Active && s.HasMedia && s.Playing })

	// 清零后快速连发 10 次音量。
	rend.mu.Lock()
	rend.volCalls = 0
	rend.mu.Unlock()
	for i := 1; i <= 10; i++ {
		c.SetVolume(float64(i) / 10)
	}
	time.Sleep(180 * time.Millisecond)

	rend.mu.Lock()
	calls := rend.volCalls
	vol := rend.volume
	rend.mu.Unlock()
	if calls > 2 {
		t.Fatalf("10 次快速 SetVolume 应去抖为 ≤2 次下发，实际 %d", calls)
	}
	if vol != 100 {
		t.Fatalf("最终音量应取最后一个值 100，实际 %d", vol)
	}
}

// 无会话/无曲目时 doReload 安全返回 nil（不 panic）。
func TestCastDoReloadNoSession(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	if err := c.doReload(); err != nil {
		t.Fatalf("doReload 无会话应 nil，实际 %v", err)
	}
}
