package services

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

// smallFakeRenderer answers enough SOAP actions for the session to load/play.
type smallFakeRenderer struct {
	mu      sync.Mutex
	uri     string
	playing bool
	volume  int
}

func soapAction(h string) string {
	h = strings.Trim(h, `"`)
	if i := strings.IndexByte(h, '#'); i >= 0 {
		return h[i+1:]
	}
	return h
}

func tagValue(body, tag string) string {
	o, c := "<"+tag+">", "</"+tag+">"
	i := strings.Index(body, o)
	if i < 0 {
		return ""
	}
	rest := body[i+len(o):]
	j := strings.Index(rest, c)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func (f *smallFakeRenderer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	action := soapAction(r.Header.Get("SOAPAction"))
	f.mu.Lock()
	defer f.mu.Unlock()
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
		out.WriteString("<CurrentVolume>40</CurrentVolume>")
	}
	resp := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<u:` + action + `Response xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">` + out.String() +
		`</u:` + action + `Response></s:Body></s:Envelope>`
	_, _ = w.Write([]byte(resp))
}

// fakeDeviceServer serves a description at /desc.xml and SOAP at /av and /rc.
func fakeDeviceServer(t *testing.T) (*smallFakeRenderer, *httptest.Server) {
	t.Helper()
	rend := &smallFakeRenderer{volume: 40}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>`+
			`<deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>`+
			`<friendlyName>测试音箱</friendlyName><manufacturer>ACME</manufacturer><modelName>X1</modelName>`+
			`<UDN>uuid:test</UDN><serviceList>`+
			`<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><serviceId>av</serviceId><controlURL>`+srv.URL+`/av</controlURL></service>`+
			`<service><serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType><serviceId>rc</serviceId><controlURL>`+srv.URL+`/rc</controlURL></service>`+
			`</serviceList></device></root>`)
	})
	mux.Handle("/av", rend)
	mux.Handle("/rc", rend)
	srv = httptest.NewServer(mux)
	return rend, srv
}

func TestCastServiceConnectPlayDisconnect(t *testing.T) {
	_, srv := fakeDeviceServer(t)
	defer srv.Close()

	resolve := func(ctx context.Context, song domain.SearchSong) (player.Source, error) {
		return player.Source{URL: srv.URL + "/audio.mp3"}, nil
	}
	c := NewCast(resolve)
	defer c.Close()

	// Seed a resolved device so connect needs no real SSDP/description round trip.
	dev, err := cast.LoadDevice(context.Background(), srv.URL+"/desc.xml")
	if err != nil {
		t.Fatalf("load device: %v", err)
	}
	const id = "uuid:test"
	c.mu.Lock()
	c.known[id] = &knownDevice{identity: id, location: srv.URL + "/desc.xml", address: "127.0.0.1", av: true, fetched: true, name: "测试音箱"}
	c.devices = map[string]*cast.Device{id: dev}
	c.mu.Unlock()

	dur := uint64(180000)
	song := domain.SearchSong{SongSummary: domain.SongSummary{ID: "1", Title: "歌", DurationMS: &dur}}
	c.Connect(id, &song)

	snap := waitCast(t, c, func(s CastSnapshot) bool { return s.Active })
	if snap.DeviceName != "测试音箱" {
		t.Errorf("deviceName=%q", snap.DeviceName)
	}
	// The connect path loads+plays the provided song.
	snap = waitCast(t, c, func(s CastSnapshot) bool { return s.HasMedia && s.Playing })
	if snap.Duration <= 0 {
		t.Errorf("duration not synced: %v", snap.Duration)
	}

	// PlaySong on an already-connected device.
	if err := c.PlaySong(context.Background(), song); err != nil {
		t.Fatalf("PlaySong: %v", err)
	}

	c.Disconnect()
	waitCast(t, c, func(s CastSnapshot) bool { return !s.Active })
}

func TestCastSnapshotDevicesFiltering(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	c.mu.Lock()
	c.known["a"] = &knownDevice{identity: "a", name: "A", av: true}
	c.known["b"] = &knownDevice{identity: "b", name: "B", fetching: true}
	c.known["c"] = &knownDevice{identity: "c", name: "C", failed: true}
	c.order = []string{"a", "b", "c"}
	c.mu.Unlock()
	snap := c.Snapshot()
	if len(snap.Devices) != 2 {
		t.Fatalf("devices=%d want 2 (a avail + b resolving, c failed hidden): %+v", len(snap.Devices), snap.Devices)
	}
}

func waitCast(t *testing.T, c *CastService, cond func(CastSnapshot) bool) CastSnapshot {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s := c.Snapshot(); cond(s) {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("cast condition not met; last=%+v", c.Snapshot())
	return CastSnapshot{}
}
