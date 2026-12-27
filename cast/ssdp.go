package cast

// SSDP 发现，对齐 EchoMusicNext services/playback/cast/SsdpDiscovery：向
// 239.255.255.250:1900 发 M-SEARCH，收集 MediaRenderer 响应，按 USN 去重，带
// TTL 缓存与容量上限。候选只是「可能可投放」的地址；要等设备描述确认有
// AVTransport 才算可播放目标（由 Session 负责）。
//
// 纯 Go（仅标准库）：每个可用 IPv4 组播网卡各开一个绑定到该网卡地址的临时
// UDP socket，用它发 M-SEARCH 并收单播响应。设备对 M-SEARCH 的回包是单播到
// 请求源地址:端口，所以无需 join 组播组即可收齐响应。另按网卡 join
// 239.255.255.250:1900 组播组接收 NOTIFY 被动公告（ssdp:alive/update/byebye），
// 与主动 M-SEARCH 并存：主动搜索负责冷启动，NOTIFY 让设备上下线及时反映。

import (
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ssdpGroup   = net.IPv4(239, 255, 255, 250)
	ssdpTargets = []string{
		"ssdp:all",
		"urn:schemas-upnp-org:device:MediaRenderer:1",
		"urn:schemas-upnp-org:device:MediaRenderer:2",
		"urn:schemas-upnp-org:service:AVTransport:1",
	}
	ssdpUSNPattern = regexp.MustCompile(`^uuid:[a-z0-9._:-]{1,64}$`)
	ssdpTTLPattern = regexp.MustCompile(`(?i)max-age\s*=\s*(\d+)`)
)

const (
	ssdpMaxCandidates = 64
	ssdpMaxPacket     = 8192
	ssdpDefaultTTL    = 1800 * time.Second
)

// Candidate is one discovered SSDP endpoint, keyed by its canonical USN.
type Candidate struct {
	Identity  string
	Location  string
	ST        string
	Server    string
	Addr      net.IP
	FirstSeen time.Time
	LastSeen  time.Time
	Expires   time.Time
}

// Discovery holds the SSDP sockets and the monotonic candidate cache.
type Discovery struct {
	mu         sync.Mutex
	candidates map[string]*Candidate
	conns      []*net.UDPConn // 主动搜索：每网卡一个临时端口 socket
	notify     []*net.UDPConn // 被动发现：join 1900 组播组
	running    bool
	stop       chan struct{}
	onChange   func()
}

// NewDiscovery returns an idle discovery instance; call Start to search.
func NewDiscovery() *Discovery {
	return &Discovery{candidates: make(map[string]*Candidate)}
}

// SetOnChange registers a callback fired whenever the candidate set changes.
// The callback runs on the reader goroutine and must not block.
func (d *Discovery) SetOnChange(fn func()) {
	d.mu.Lock()
	d.onChange = fn
	d.mu.Unlock()
}

func (d *Discovery) fireChange() {
	d.mu.Lock()
	fn := d.onChange
	d.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Start binds sockets and begins searching. Idempotent.
func (d *Discovery) Start() error {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return nil
	}
	d.mu.Unlock()

	conns := openSearchSockets()
	if len(conns) == 0 {
		return ErrNoLANAddress
	}
	// NOTIFY 监听是增强路径：没有可用组播网卡/端口被占用时静默退化，
	// 主动 M-SEARCH 仍能发现设备。
	notify := openNotifySockets()

	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
		for _, c := range notify {
			c.Close()
		}
		return nil
	}
	d.conns = conns
	d.notify = notify
	d.running = true
	d.stop = make(chan struct{})
	stop := d.stop
	d.mu.Unlock()

	for _, c := range conns {
		go d.readLoop(c, stop)
	}
	for _, c := range notify {
		go d.readLoop(c, stop)
	}
	go d.searchLoop(stop)
	return nil
}

// Stop closes sockets, clears candidates and notifies removal.
func (d *Discovery) Stop() {
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return
	}
	d.running = false
	close(d.stop)
	for _, c := range d.conns {
		c.Close()
	}
	for _, c := range d.notify {
		c.Close()
	}
	d.conns = nil
	d.notify = nil
	d.candidates = make(map[string]*Candidate)
	d.mu.Unlock()
	d.fireChange()
}

// Refresh triggers another round of M-SEARCH immediately.
func (d *Discovery) Refresh() {
	d.mu.Lock()
	conns := append([]*net.UDPConn(nil), d.conns...)
	running := d.running
	d.mu.Unlock()
	if !running {
		return
	}
	for _, c := range conns {
		writeSearch(c)
	}
}

// Running reports whether discovery is active.
func (d *Discovery) Running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.running
}

// Candidates returns a first-seen sorted copy of the current candidates.
func (d *Discovery) Candidates() []Candidate {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Candidate, 0, len(d.candidates))
	for _, c := range d.candidates {
		out = append(out, *c)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].FirstSeen.Before(out[j-1].FirstSeen); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func (d *Discovery) searchLoop(stop chan struct{}) {
	// Kick an initial search right away, then every few seconds while open.
	search := time.NewTicker(4 * time.Second)
	defer search.Stop()
	expire := time.NewTicker(5 * time.Second)
	defer expire.Stop()
	d.Refresh()
	for {
		select {
		case <-stop:
			return
		case <-search.C:
			d.Refresh()
		case <-expire.C:
			d.expire()
		}
	}
}

// openSearchSockets opens one UDP socket per multicast-capable IPv4 interface,
// bound to that interface's address so egress and replies use the right NIC.
func openSearchSockets() []*net.UDPConn {
	var conns []*net.UDPConn
	seen := make(map[string]bool)
	for _, ip := range multicastIPv4() {
		if ip == nil || seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: 0})
		if err != nil {
			continue
		}
		conns = append(conns, c)
	}
	if len(conns) == 0 {
		if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0}); err == nil {
			conns = append(conns, c)
		}
	}
	return conns
}

// openNotifySockets joins the SSDP multicast group on every multicast-capable
// IPv4 interface, one socket per interface. Failures are ignored: NOTIFY is an
// enhancement over active search, never a requirement for discovery.
func openNotifySockets() []*net.UDPConn {
	all, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var conns []*net.UDPConn
	for i := range all {
		ifi := &all[i]
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 || ifi.Flags&net.FlagMulticast == 0 {
			continue
		}
		c, err := net.ListenMulticastUDP("udp4", ifi, &net.UDPAddr{IP: ssdpGroup, Port: 1900})
		if err != nil {
			continue
		}
		conns = append(conns, c)
	}
	return conns
}

// writeSearch sends an M-SEARCH round for every target on one socket.
func writeSearch(conn *net.UDPConn) {
	dst := &net.UDPAddr{IP: ssdpGroup, Port: 1900}
	for _, st := range ssdpTargets {
		pkt := "M-SEARCH * HTTP/1.1\r\n" +
			"HOST: 239.255.255.250:1900\r\n" +
			"MAN: \"ssdp:discover\"\r\n" +
			"MX: 2\r\n" +
			"ST: " + st + "\r\n" +
			"USER-AGENT: EchoMusic/1.0 UPnP/1.1\r\n\r\n"
		_, _ = conn.WriteToUDP([]byte(pkt), dst)
	}
}

// multicastIPv4 returns the IPv4 address of every up, non-loopback,
// multicast-capable interface.
func multicastIPv4() []net.IP {
	all, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []net.IP
	for i := range all {
		ifi := &all[i]
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 || ifi.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if v4 := ipn.IP.To4(); v4 != nil {
					out = append(out, v4)
					break
				}
			}
		}
	}
	return out
}

func (d *Discovery) readLoop(conn *net.UDPConn, stop chan struct{}) {
	buf := make([]byte, ssdpMaxPacket+1)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if n > ssdpMaxPacket {
			continue
		}
		d.mu.Lock()
		running := d.running
		d.mu.Unlock()
		if !running {
			return
		}
		d.accept(buf[:n], addr.IP)
	}
}

// accept parses one SSDP datagram and updates the candidate cache.
// Handles M-SEARCH responses and passive NOTIFY announcements.
func (d *Discovery) accept(packet []byte, sender net.IP) {
	end := indexHeaderEnd(packet)
	if end < 0 {
		return
	}
	lines := strings.Split(string(packet[:end]), "\n")
	if len(lines) == 0 {
		return
	}
	first := strings.TrimSpace(lines[0])
	isResponse := strings.HasPrefix(first, "HTTP/1.1 200") || strings.HasPrefix(first, "HTTP/1.0 200")
	isNotify := strings.HasPrefix(first, "NOTIFY")
	if !isResponse && !isNotify {
		return
	}
	headers := make(map[string]string)
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if i := strings.IndexByte(line, ':'); i > 0 {
			headers[strings.ToLower(strings.TrimSpace(line[:i]))] = strings.TrimSpace(line[i+1:])
		}
	}
	if isNotify {
		d.acceptNotify(headers, sender)
		return
	}
	st := headers["st"]
	if st == "" {
		st = headers["nt"]
	}
	d.upsert(headers["usn"], headers["location"], st, headers["server"], headers["cache-control"], sender)
}

// acceptNotify handles ssdp:alive / ssdp:update / ssdp:byebye announcements.
// alive/update refresh or add the candidate; byebye drops it immediately.
func (d *Discovery) acceptNotify(headers map[string]string, sender net.IP) {
	key := canonicalIdentity(headers["usn"])
	if key == "" {
		return
	}
	nts := strings.ToLower(strings.TrimSpace(headers["nts"]))
	switch nts {
	case "ssdp:byebye":
		d.mu.Lock()
		_, ok := d.candidates[key]
		if ok {
			delete(d.candidates, key)
		}
		d.mu.Unlock()
		if ok {
			d.fireChange()
		}
	case "ssdp:alive", "ssdp:update":
		st := headers["nt"]
		if st == "" {
			st = headers["st"]
		}
		// ssdp:update may omit LOCATION; keep the known endpoint then.
		if strings.TrimSpace(headers["location"]) == "" {
			d.mu.Lock()
			c := d.candidates[key]
			changed := false
			if c != nil {
				if st != "" && c.ST != st {
					c.ST = st
					changed = true
				}
				if srv := headers["server"]; srv != "" && c.Server != srv {
					c.Server = srv
					changed = true
				}
				c.LastSeen = time.Now()
				c.Expires = c.LastSeen.Add(ssdpTTL(headers["cache-control"]))
			}
			d.mu.Unlock()
			if changed {
				d.fireChange()
			}
			return
		}
		d.upsert(headers["usn"], headers["location"], st, headers["server"], headers["cache-control"], sender)
	}
}

// upsert inserts or refreshes one discovered endpoint. The change callback
// fires only when the set changes (new identity or new location), not on every
// periodic re-announcement.
func (d *Discovery) upsert(usn, rawLocation, st, server, cacheControl string, sender net.IP) {
	key := canonicalIdentity(usn)
	if key == "" {
		return
	}
	endpoint, ok := sanitizeLocation(rawLocation, sender)
	if !ok {
		return
	}
	now := time.Now()
	ttl := ssdpTTL(cacheControl)

	d.mu.Lock()
	if _, exists := d.candidates[key]; !exists && len(d.candidates) >= ssdpMaxCandidates {
		d.mu.Unlock()
		return
	}
	c := d.candidates[key]
	changed := false
	if c == nil {
		c = &Candidate{Identity: key, FirstSeen: now}
		d.candidates[key] = c
		changed = true
	}
	if c.Location != endpoint {
		changed = true
	}
	c.Location = endpoint
	c.Addr = append(net.IP(nil), sender...)
	c.LastSeen = now
	c.Expires = now.Add(ttl)
	if st != "" {
		c.ST = st
	}
	if server != "" {
		c.Server = server
	}
	d.mu.Unlock()
	if changed {
		d.fireChange()
	}
}

// canonicalIdentity takes the uuid part of a USN ("uuid:x::urn:...") and returns
// it only if it looks like a uuid key; vendor UUIDs need not be hex.
func canonicalIdentity(usn string) string {
	key := strings.ToLower(strings.TrimSpace(usn))
	if i := strings.Index(key, "::"); i >= 0 {
		key = key[:i]
	}
	if ssdpUSNPattern.MatchString(key) {
		return key
	}
	return ""
}

// sanitizeLocation validates the LOCATION header and fills 0.0.0.0 with the
// sender address (SsdpDiscovery::location). Returns ok=false on any problem.
func sanitizeLocation(raw string, sender net.IP) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 4096 || strings.ContainsAny(raw, "\r\n") {
		return "", false
	}
	u, err := parseStrictURLFrom(raw, sender)
	if err != nil {
		return "", false
	}
	return u, true
}

func ssdpTTL(cacheControl string) time.Duration {
	m := ssdpTTLPattern.FindStringSubmatch(cacheControl)
	if m == nil {
		return ssdpDefaultTTL
	}
	secs, err := strconv.ParseUint(m[1], 10, 64)
	if err != nil || secs == 0 {
		return ssdpDefaultTTL
	}
	if secs > 86400 {
		secs = 86400
	}
	return time.Duration(secs) * time.Second
}

func (d *Discovery) expire() {
	now := time.Now()
	d.mu.Lock()
	dropped := false
	for k, c := range d.candidates {
		if !c.Expires.After(now) {
			delete(d.candidates, k)
			dropped = true
		}
	}
	d.mu.Unlock()
	if dropped {
		d.fireChange()
	}
}

func indexHeaderEnd(packet []byte) int {
	for i := 0; i+3 < len(packet); i++ {
		if packet[i] == '\r' && packet[i+1] == '\n' && packet[i+2] == '\r' && packet[i+3] == '\n' {
			return i
		}
	}
	return -1
}
