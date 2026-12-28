package cast

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return u
}

func TestFormatParseTime(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "0:00:00"},
		{time.Hour + 2*time.Minute + 3*time.Second, "1:02:03"},
		{3723 * time.Second, "1:02:03"},
	}
	for _, c := range cases {
		if got := formatTime(c.d); got != c.want {
			t.Errorf("formatTime(%v)=%q want %q", c.d, got, c.want)
		}
	}
	for _, v := range []string{"0:00:00", "1:02:03", "00:00:05.500"} {
		if _, err := parseTime(v); err != nil {
			t.Errorf("parseTime(%q) unexpected error %v", v, err)
		}
	}
	got, err := parseTime("1:02:03")
	if err != nil || got != 3723*time.Second {
		t.Errorf("parseTime 1:02:03 = %v,%v", got, err)
	}
	for _, bad := range []string{"", "1:2", "1:99:00", "x:00:00", "1:00:99"} {
		if _, err := parseTime(bad); err == nil {
			t.Errorf("parseTime(%q) expected error", bad)
		}
	}
}

func TestBuildSOAPAndParse(t *testing.T) {
	body := string(buildSOAP("urn:schemas-upnp-org:service:AVTransport:1", "Seek", []Arg{
		{Name: "InstanceID", Value: "0"},
		{Name: "Unit", Value: "REL_TIME"},
		{Name: "Target", Value: "0:01:30"},
	}))
	for _, want := range []string{
		`<u:Seek xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">`,
		`<InstanceID>0</InstanceID>`,
		`<Target>0:01:30</Target>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SOAP body missing %q\n%s", want, body)
		}
	}

	resp := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<u:GetPositionInfoResponse xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">` +
		`<RelTime>0:00:42</RelTime><TrackDuration>0:03:10</TrackDuration><TrackURI>http://x/a.mp3</TrackURI>` +
		`</u:GetPositionInfoResponse></s:Body></s:Envelope>`
	out, err := parseSOAP([]byte(resp))
	if err != nil {
		t.Fatalf("parseSOAP: %v", err)
	}
	if out["RelTime"] != "0:00:42" || out["TrackURI"] != "http://x/a.mp3" {
		t.Errorf("parseSOAP out=%v", out)
	}

	fault := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<s:Fault><faultcode>s:Client</faultcode><faultstring>Transition not available</faultstring></s:Fault>` +
		`</s:Body></s:Envelope>`
	if _, err := parseSOAP([]byte(fault)); err == nil || !strings.Contains(err.Error(), "Transition") {
		t.Errorf("fault not surfaced: %v", err)
	}
}

const sampleDescription = `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
  <specVersion><major>1</major><minor>0</minor></specVersion>
  <device>
    <deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>
    <friendlyName>客厅音箱</friendlyName>
    <manufacturer>ACME</manufacturer>
    <modelName>Speaker X</modelName>
    <UDN>uuid:1234-abcd</UDN>
    <serviceList>
      <service>
        <serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType>
        <serviceId>urn:upnp-org:serviceId:AVTransport</serviceId>
        <controlURL>/ctrl/av</controlURL>
        <eventSubURL>/evt/av</eventSubURL>
        <SCPDURL>/scpd/av.xml</SCPDURL>
      </service>
      <service>
        <serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType>
        <serviceId>urn:upnp-org:serviceId:RenderingControl</serviceId>
        <controlURL>/ctrl/rc</controlURL>
      </service>
    </serviceList>
    <deviceList>
      <device>
        <deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>
        <friendlyName>子设备</friendlyName>
        <serviceList>
          <service>
            <serviceType>urn:schemas-upnp-org:service:ConnectionManager:1</serviceType>
            <serviceId>urn:upnp-org:serviceId:ConnectionManager</serviceId>
            <controlURL>http://media.local/cm</controlURL>
          </service>
        </serviceList>
      </device>
    </deviceList>
  </device>
</root>`

func TestParseDescriptionResolvesServices(t *testing.T) {
	doc, err := parseDescription([]byte(sampleDescription))
	if err != nil {
		t.Fatalf("parseDescription: %v", err)
	}
	base := mustURL(t, "http://192.168.1.5:1234/desc.xml")
	dev := buildDevice("http://192.168.1.5:1234/desc.xml", base, doc)
	if dev.FriendlyName != "客厅音箱" {
		t.Errorf("friendlyName=%q", dev.FriendlyName)
	}
	av := dev.AVTransport()
	if av == nil || av.ControlURL != "http://192.168.1.5:1234/ctrl/av" {
		t.Fatalf("AVTransport=%+v", av)
	}
	rc := dev.RenderingControl()
	if rc == nil || rc.ControlURL != "http://192.168.1.5:1234/ctrl/rc" {
		t.Fatalf("RenderingControl=%+v", rc)
	}
	// Nested device service with absolute URL must be discovered too.
	cm := dev.ConnectionManager()
	if cm == nil || cm.ControlURL != "http://media.local/cm" {
		t.Fatalf("ConnectionManager=%+v", cm)
	}
}

func TestValidateDeviceURL(t *testing.T) {
	ok := []string{"http://1.2.3.4/d.xml", "https://h:8080/desc"}
	for _, u := range ok {
		if err := validateDeviceURL(u); err != nil {
			t.Errorf("validateDeviceURL(%q) unexpected %v", u, err)
		}
	}
	bad := []string{"ftp://h/x", "http://user:pw@h/x", "http:///x", "nonsense", "http://:80/x"}
	for _, u := range bad {
		if err := validateDeviceURL(u); err == nil {
			t.Errorf("validateDeviceURL(%q) expected error", u)
		}
	}
}

func TestSSDPAccept(t *testing.T) {
	d := NewDiscovery()
	pkt := []byte("HTTP/1.1 200 OK\r\n" +
		"USN: uuid:abc-123::urn:schemas-upnp-org:device:MediaRenderer:1\r\n" +
		"LOCATION: http://0.0.0.0:49152/description.xml\r\n" +
		"ST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n" +
		"CACHE-CONTROL: max-age=1800\r\n" +
		"SERVER: Linux UPnP/1.0 Test/1.0\r\n\r\n")
	d.accept(pkt, net.IPv4(192, 168, 1, 20))
	cands := d.Candidates()
	if len(cands) != 1 {
		t.Fatalf("candidates=%d want 1", len(cands))
	}
	c := cands[0]
	if c.Identity != "uuid:abc-123" {
		t.Errorf("identity=%q", c.Identity)
	}
	if c.Location != "http://192.168.1.20:49152/description.xml" {
		t.Errorf("location not filled from sender: %q", c.Location)
	}
	if c.ST == "" || c.Server == "" {
		t.Errorf("st/server not captured: %+v", c)
	}
}

func TestSSDPRejectsBadLocationAndIdentity(t *testing.T) {
	d := NewDiscovery()
	bad := []string{
		"HTTP/1.1 200 OK\r\nUSN: not-a-uuid\r\nLOCATION: http://1.2.3.4/x\r\n\r\n",
		"HTTP/1.1 200 OK\r\nUSN: uuid:ok\r\nLOCATION: ftp://1.2.3.4/x\r\n\r\n",
		"HTTP/1.1 200 OK\r\nUSN: uuid:ok\r\nLOCATION: http://user:pw@1.2.3.4/x\r\n\r\n",
		"garbage without header end",
	}
	for _, p := range bad {
		d.accept([]byte(p), net.IPv4(192, 168, 1, 9))
	}
	if got := len(d.Candidates()); got != 0 {
		t.Fatalf("candidates=%d want 0", got)
	}
}

func TestParseStrictURLFrom(t *testing.T) {
	if _, err := parseStrictURLFrom("http://0.0.0.0:80/d", net.IPv4(10, 0, 0, 2)); err != nil {
		t.Fatalf("fill 0.0.0.0: %v", err)
	}
	if u, _ := parseStrictURLFrom("http://0.0.0.0:80/d", net.IPv4(10, 0, 0, 2)); !strings.HasPrefix(u, "http://10.0.0.2:80") {
		t.Errorf("fill result=%q", u)
	}
	if _, err := parseStrictURLFrom("http://localhost/d", net.IPv4(10, 0, 0, 2)); err == nil {
		t.Error("loopback with remote sender must be rejected")
	}
	if _, err := parseStrictURLFrom("http://localhost/d", net.IPv4(127, 0, 0, 1)); err != nil {
		t.Errorf("loopback with loopback sender should pass: %v", err)
	}
}

func TestBuildDIDL(t *testing.T) {
	xml := buildDIDL(Media{Title: "歌 <1>", Artist: "A", Duration: 90 * time.Second, MIME: "audio/mpeg"}, "http://1.2.3.4:5/tok")
	for _, want := range []string{
		"<dc:title>歌 &lt;1&gt;</dc:title>",
		`protocolInfo="http-get:*:audio/mpeg:*"`,
		`duration="0:01:30"`,
		"http://1.2.3.4:5/tok",
		"object.item.audioItem.musicTrack",
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("DIDL missing %q\n%s", want, xml)
		}
	}
}

func newTestRelay(entries map[string]*relayEntry) *Relay {
	return &Relay{
		entries: entries,
		expired: make(map[string]bool),
		baseURL: "http://1.2.3.4:9999",
		client:  &http.Client{},
	}
}

func TestRelayProxyForwardsRange(t *testing.T) {
	var gotRange string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRange = r.Header.Get("Range")
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Range", "bytes 0-3/100")
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("abcd"))
	}))
	defer upstream.Close()

	r := newTestRelay(map[string]*relayEntry{"tok": {source: Source{URL: upstream.URL}}})
	req := httptest.NewRequest(http.MethodGet, "/tok", nil)
	req.Header.Set("Range", "bytes=0-3")
	rec := httptest.NewRecorder()
	r.handle(rec, req)

	if gotRange != "bytes=0-3" {
		t.Errorf("upstream Range=%q", gotRange)
	}
	if rec.Code != http.StatusPartialContent {
		t.Errorf("relay status=%d", rec.Code)
	}
	if rec.Header().Get("Content-Range") != "bytes 0-3/100" {
		t.Errorf("Content-Range not forwarded: %q", rec.Header().Get("Content-Range"))
	}
	if rec.Body.String() != "abcd" {
		t.Errorf("body=%q", rec.Body.String())
	}
}

func TestRelayRejectsUnknownAndMethods(t *testing.T) {
	r := newTestRelay(map[string]*relayEntry{})
	rec := httptest.NewRecorder()
	r.handle(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown token status=%d", rec.Code)
	}
	r.entries["tok"] = &relayEntry{source: Source{URL: "http://x"}}
	rec = httptest.NewRecorder()
	r.handle(rec, httptest.NewRequest(http.MethodPost, "/tok", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status=%d", rec.Code)
	}
}

// ---- fake renderer for session integration tests ----

type fakeRenderer struct {
	mu       sync.Mutex
	uri      string
	playing  bool
	position time.Duration
	duration time.Duration
	volume   int
	actions  []string
	onSetURI func(string)
}

func actionOf(h string) string {
	h = strings.Trim(h, `"`)
	if i := strings.Index(h, "#"); i >= 0 {
		return h[i+1:]
	}
	return h
}

func (f *fakeRenderer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	action := actionOf(req.Header.Get("SOAPAction"))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, action)
	var out strings.Builder
	switch action {
	case "SetAVTransportURI":
		f.uri = extractTag(string(body), "CurrentURI")
		f.playing = false
		f.position = 0
		if f.onSetURI != nil {
			f.onSetURI(f.uri)
		}
	case "SetPlayMode":
	case "Play":
		f.playing = true
	case "Pause":
		f.playing = false
	case "Stop":
		f.playing = false
		f.position = 0
	case "Seek":
		if d, err := parseTime(extractTag(string(body), "Target")); err == nil {
			f.position = d
		}
	case "GetPositionInfo":
		out.WriteString("<TrackURI>" + f.uri + "</TrackURI>")
		out.WriteString("<RelTime>" + formatTime(f.position) + "</RelTime>")
		out.WriteString("<TrackDuration>" + formatTime(f.duration) + "</TrackDuration>")
	case "GetTransportInfo":
		state := "STOPPED"
		if f.playing {
			state = "PLAYING"
		}
		out.WriteString("<CurrentTransportState>" + state + "</CurrentTransportState>")
	case "GetVolume":
		out.WriteString("<CurrentVolume>" + itoa(f.volume) + "</CurrentVolume>")
	case "SetVolume":
		if n := extractTag(string(body), "DesiredVolume"); n != "" {
			f.volume = atoi(n)
		}
		out.WriteString("<CurrentVolume>" + itoa(f.volume) + "</CurrentVolume>")
	}
	resp := `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<u:` + action + `Response xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">` + out.String() +
		`</u:` + action + `Response></s:Body></s:Envelope>`
	w.Header().Set("Content-Type", "text/xml")
	_, _ = w.Write([]byte(resp))
}

func extractTag(body, tag string) string {
	open := "<" + tag + ">"
	close := "</" + tag + ">"
	i := strings.Index(body, open)
	if i < 0 {
		return ""
	}
	rest := body[i+len(open):]
	j := strings.Index(rest, close)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func descriptionFor(serverURL string) string {
	return `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>` +
		`<deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType>` +
		`<friendlyName>Test Speaker</friendlyName><UDN>uuid:test</UDN><serviceList>` +
		`<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType>` +
		`<serviceId>av</serviceId><controlURL>` + serverURL + `/av</controlURL></service>` +
		`<service><serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType>` +
		`<serviceId>rc</serviceId><controlURL>` + serverURL + `/rc</controlURL></service>` +
		`</serviceList></device></root>`
}

func newTestDevice(t *testing.T, descURL string) *Device {
	t.Helper()
	doc, err := parseDescription([]byte(descriptionFor(descURL)))
	if err != nil {
		t.Fatalf("parseDescription: %v", err)
	}
	return buildDevice(descURL+"/desc.xml", mustURL(t, descURL+"/desc.xml"), doc)
}

func TestSessionLoadPlaySeekVolume(t *testing.T) {
	renderer := &fakeRenderer{volume: 40, duration: 200 * time.Second}
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	relay := NewRelay()
	sess, err := NewSession(dev, relay)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	// Relay not started; Register still returns a token URL based on empty base.
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "Song", Duration: 200 * time.Second}, Source{URL: "http://cdn/a.mp3"}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if sess.Status().Loaded != true {
		t.Fatal("status not loaded after Load")
	}
	if err := sess.Play(ctx); err != nil {
		t.Fatalf("Play: %v", err)
	}
	if !sess.Status().Playing {
		t.Fatal("not playing after Play")
	}
	if err := sess.Seek(ctx, 90*time.Second); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if v, err := sess.ReadVolume(ctx); err != nil || v != 40 {
		t.Fatalf("ReadVolume=%v,%v", v, err)
	}
	if err := sess.SetVolume(ctx, 70); err != nil {
		t.Fatalf("SetVolume: %v", err)
	}
	renderer.mu.Lock()
	gotVol := renderer.volume
	renderer.mu.Unlock()
	if gotVol != 70 {
		t.Fatalf("renderer volume=%d want 70", gotVol)
	}
	sess.Close()
}

func TestSessionDetectsNaturalEnd(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	relay := NewRelay()
	sess, err := NewSession(dev, relay)
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	now := time.Unix(1700000000, 0)
	sess.now = func() time.Time { return now }
	var ended int
	var mu sync.Mutex
	sess.SetOnEnded(func() { mu.Lock(); ended++; mu.Unlock() })
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "S", Duration: 100 * time.Second}, Source{URL: "http://cdn/a.mp3"}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := sess.Play(ctx); err != nil {
		t.Fatalf("Play: %v", err)
	}
	now = now.Add(3 * time.Second) // 越过 Play 后的 2.5s pending 宽限
	// Simulate playback near the end (a playing poll establishes seenPlay+lastPos).
	renderer.mu.Lock()
	renderer.position = 99 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce()
	// Renderer reaches end: STOPPED at duration.
	renderer.mu.Lock()
	renderer.playing = false
	renderer.position = 100 * time.Second
	renderer.mu.Unlock()
	sess.pollOnce()
	mu.Lock()
	got := ended
	mu.Unlock()
	if got != 1 {
		t.Fatalf("onEnded fired %d times want 1", got)
	}
	// Polling again must not fire twice for the same track.
	sess.pollOnce()
	mu.Lock()
	got = ended
	mu.Unlock()
	if got != 1 {
		t.Fatalf("onEnded fired %d times after repeat poll", got)
	}
	sess.Close()
}

func TestSessionNoAVTransport(t *testing.T) {
	xmlDoc := `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>` +
		`<deviceType>urn:schemas-upnp-org:device:Basic:1</deviceType><friendlyName>Basic</friendlyName>` +
		`<UDN>uuid:b</UDN><serviceList></serviceList></device></root>`
	doc, err := parseDescription([]byte(xmlDoc))
	if err != nil {
		t.Fatalf("parseDescription: %v", err)
	}
	dev := buildDevice("http://h/d.xml", mustURL(t, "http://h/d.xml"), doc)
	if _, err := NewSession(dev, NewRelay()); err == nil {
		t.Fatal("expected ErrNoAVTransport")
	}
}

func TestDiscoveryStartStopRefresh(t *testing.T) {
	d := NewDiscovery()
	if err := d.Start(); err != nil {
		t.Skipf("no usable multicast interface in sandbox: %v", err)
	}
	if !d.Running() {
		t.Fatal("should be running after Start")
	}
	d.Refresh()
	_ = d.Candidates()
	d.Stop()
	if d.Running() {
		t.Fatal("should not be running after Stop")
	}
	d.Stop() // idempotent
}

func TestMimeForURL(t *testing.T) {
	cases := map[string]string{
		"http://x/a.mp3":     "audio/mpeg",
		"http://x/a.flac":    "audio/flac",
		"http://x/a.m4a?q=1": "audio/mp4",
		"http://x/a.wav":     "audio/wav",
		"http://x/a.ogg":     "audio/ogg",
		"http://x/a.bin":     "audio/*",
	}
	for in, want := range cases {
		if got := mimeForURL(in); got != want {
			t.Errorf("mimeForURL(%q)=%q want %q", in, got, want)
		}
	}
}

func TestBuildDIDLDefaultMime(t *testing.T) {
	xml := buildDIDL(Media{Title: "t"}, "http://h/tok")
	if !strings.Contains(xml, "audio/mpeg") {
		t.Errorf("default mime not applied: %s", xml)
	}
}

func TestSessionTakeoverDetection(t *testing.T) {
	renderer := &fakeRenderer{duration: 100 * time.Second}
	srv := httptest.NewServer(renderer)
	defer srv.Close()
	dev := newTestDevice(t, srv.URL)
	sess, err := NewSession(dev, NewRelay())
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	ctx := context.Background()
	if err := sess.Load(ctx, Media{Title: "S", Duration: 100 * time.Second}, Source{URL: "http://cdn/a.mp3"}); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := sess.Play(ctx); err != nil {
		t.Fatalf("Play: %v", err)
	}
	// A device that re-encodes our URI must NOT be read as an external takeover.
	renderer.mu.Lock()
	renderer.uri += "?reencoded=1"
	renderer.playing = true
	renderer.mu.Unlock()
	sess.pollOnce()
	if !sess.Status().Loaded {
		t.Fatal("re-encoded URI wrongly treated as takeover")
	}
	// A genuinely different URI (no relay token) is an external takeover.
	renderer.mu.Lock()
	renderer.uri = "http://other-host/other.mp3"
	renderer.mu.Unlock()
	sess.pollOnce()
	if sess.Status().Loaded {
		t.Fatal("external takeover not detected")
	}
	sess.Close()
}

// countingTransport 记录 CloseIdleConnections 是否被调用。
type countingTransport struct{ closed int }

func (t *countingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, nil }
func (t *countingTransport) CloseIdleConnections()                           { t.closed++ }

// Relay.Close 应关闭到上游的空闲连接，避免会话切换后残留 keep-alive。
func TestRelayCloseClosesIdleConnections(t *testing.T) {
	r := NewRelay()
	ct := &countingTransport{}
	r.client = &http.Client{Transport: ct}
	r.Close()
	if ct.closed != 1 {
		t.Fatalf("CloseIdleConnections 调用 %d 次，想要 1", ct.closed)
	}
}
