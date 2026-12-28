package airplay

// 纯 Go 的 mDNS/DNS-SD 发现：查询 _airplay._tcp 与 _raop._tcp，解析 PTR /
// SRV / TXT / A / AAAA 记录，并按 deviceid 合并同一台设备的两条服务记录。
// 不依赖 avahi 或任何第三方库；没有组播网卡时静默退回本机查询 socket。

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	mdnsPort        = 5353
	mdnsMaxPacket   = 9000
	mdnsQueryPeriod = 4 * time.Second
	mdnsExpireTick  = 5 * time.Second
	mdnsMaxTTL      = 1800 * time.Second
)

var mdnsGroup = net.IPv4(224, 0, 0, 251)

var airplayServices = []string{"_airplay._tcp.local", "_raop._tcp.local"}

var (
	dnsTypeA    uint16 = 1
	dnsTypePTR  uint16 = 12
	dnsTypeTXT  uint16 = 16
	dnsTypeAAAA uint16 = 28
	dnsTypeSRV  uint16 = 33
)

// ErrNoMDNSNetwork means no socket could be opened for discovery.
var ErrNoMDNSNetwork = errors.New("airplay: 无法打开 mDNS 发现 socket")

type dnsRecord struct {
	Name  string
	Type  uint16
	Class uint16
	TTL   uint32
	PTR   string
	SRV   struct {
		Port   uint16
		Target string
	}
	TXT map[string]string
	IP  net.IP
}

// parseDNSPacket parses one mDNS message (header + all sections). Name
// compression pointers are followed; malformed packets fail closed.
func parseDNSPacket(data []byte) ([]dnsRecord, error) {
	if len(data) < 12 {
		return nil, errors.New("airplay: mDNS 包过短")
	}
	qd := int(binary.BigEndian.Uint16(data[4:6]))
	an := int(binary.BigEndian.Uint16(data[6:8]))
	ns := int(binary.BigEndian.Uint16(data[8:10]))
	ar := int(binary.BigEndian.Uint16(data[10:12]))
	off := 12
	for i := 0; i < qd; i++ {
		_, next, err := readDNSName(data, off)
		if err != nil {
			return nil, err
		}
		off = next + 4
		if off > len(data) {
			return nil, errors.New("airplay: mDNS 问题段截断")
		}
	}
	records := make([]dnsRecord, 0, an+ns+ar)
	for i := 0; i < an+ns+ar; i++ {
		rec, next, err := readDNSRecord(data, off)
		if err != nil {
			return records, err
		}
		records = append(records, rec)
		off = next
	}
	return records, nil
}

func readDNSRecord(data []byte, off int) (dnsRecord, int, error) {
	var rec dnsRecord
	name, next, err := readDNSName(data, off)
	if err != nil {
		return rec, off, err
	}
	off = next
	if off+10 > len(data) {
		return rec, off, errors.New("airplay: mDNS 记录头截断")
	}
	rec.Name = name
	rec.Type = binary.BigEndian.Uint16(data[off : off+2])
	rec.Class = binary.BigEndian.Uint16(data[off+2 : off+4])
	rec.TTL = binary.BigEndian.Uint32(data[off+4 : off+8])
	rdlen := int(binary.BigEndian.Uint16(data[off+8 : off+10]))
	off += 10
	if off+rdlen > len(data) {
		return rec, off, errors.New("airplay: mDNS 记录体截断")
	}
	rdata := data[off : off+rdlen]
	switch rec.Type {
	case dnsTypePTR:
		t, _, err := readDNSName(data, off)
		if err != nil {
			return rec, off, err
		}
		rec.PTR = t
	case dnsTypeSRV:
		if rdlen < 7 {
			return rec, off, errors.New("airplay: SRV 过短")
		}
		rec.SRV.Port = binary.BigEndian.Uint16(rdata[4:6])
		t, _, err := readDNSName(data, off+6)
		if err != nil {
			return rec, off, err
		}
		rec.SRV.Target = t
	case dnsTypeTXT:
		rec.TXT = parseTXT(rdata)
	case dnsTypeA:
		if rdlen == 4 {
			rec.IP = net.IPv4(rdata[0], rdata[1], rdata[2], rdata[3])
		}
	case dnsTypeAAAA:
		if rdlen == 16 {
			rec.IP = append(net.IP(nil), rdata...)
		}
	}
	return rec, off + rdlen, nil
}

func parseTXT(rdata []byte) map[string]string {
	out := make(map[string]string)
	for i := 0; i < len(rdata); {
		l := int(rdata[i])
		i++
		if l == 0 || i+l > len(rdata) {
			break
		}
		kv := string(rdata[i : i+l])
		i += l
		if eq := strings.IndexByte(kv, '='); eq >= 0 {
			out[strings.ToLower(kv[:eq])] = kv[eq+1:]
		} else {
			out[strings.ToLower(kv)] = ""
		}
	}
	return out
}

func readDNSName(data []byte, off int) (string, int, error) {
	var labels []string
	pos := off
	next := off
	jumped := false
	for hops := 0; hops < 64; hops++ {
		if pos >= len(data) {
			return "", next, errors.New("airplay: mDNS 名称截断")
		}
		l := int(data[pos])
		if l == 0 {
			pos++
			if !jumped {
				next = pos
			}
			return strings.Join(labels, "."), next, nil
		}
		if l&0xC0 == 0xC0 {
			if pos+1 >= len(data) {
				return "", next, errors.New("airplay: mDNS 压缩指针截断")
			}
			ptr := int(data[pos]&0x3F)<<8 | int(data[pos+1])
			if ptr >= len(data) {
				return "", next, errors.New("airplay: mDNS 压缩指针越界")
			}
			if !jumped {
				next = pos + 2
				jumped = true
			}
			pos = ptr
			continue
		}
		if l > 63 || pos+1+l > len(data) {
			return "", next, errors.New("airplay: mDNS 标签非法")
		}
		labels = append(labels, unescapeDNSLabel(data[pos+1:pos+1+l]))
		pos += 1 + l
		if !jumped {
			next = pos
		}
	}
	return "", next, errors.New("airplay: mDNS 名称指针成环")
}

// unescapeDNSLabel decodes DNS-SD presentation escapes (\DDD decimal and \x).
func unescapeDNSLabel(b []byte) string {
	var out []byte
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' || i+1 >= len(b) {
			out = append(out, b[i])
			continue
		}
		if i+3 < len(b) && isDigit(b[i+1]) && isDigit(b[i+2]) && isDigit(b[i+3]) {
			n := int(b[i+1]-'0')*100 + int(b[i+2]-'0')*10 + int(b[i+3]-'0')
			if n <= 255 {
				out = append(out, byte(n))
				i += 3
				continue
			}
		}
		i++
		out = append(out, b[i])
	}
	return string(out)
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func normalizeDNSName(s string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}

// instancePrefix strips the service suffix from a DNS-SD instance name while
// preserving the original display spelling (DNS names are case-insensitive,
// but device names shown to the user are not lowercased).
func instancePrefix(instance, service string) string {
	name := strings.TrimSuffix(strings.TrimSpace(instance), ".")
	if len(name) > len(service) && strings.EqualFold(name[len(name)-len(service):], service) {
		name = strings.TrimSuffix(name[:len(name)-len(service)], ".")
	}
	return name
}

// buildDNSQuery encodes one question. The QU bit requests a unicast response
// so discovery does not depend on being able to bind :5353 (avahi often owns it).
func buildDNSQuery(name string, qtype uint16) []byte {
	var b []byte
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[4:6], 1)
	b = append(b, hdr...)
	for _, label := range strings.Split(name, ".") {
		if label == "" {
			continue
		}
		if len(label) > 63 {
			continue
		}
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	b = append(b, 0)
	q := make([]byte, 4)
	binary.BigEndian.PutUint16(q[0:2], qtype)
	binary.BigEndian.PutUint16(q[2:4], 0x8001) // IN + QU
	return append(b, q...)
}

type srvEntry struct {
	port    uint16
	target  string
	expires time.Time
}

type txtEntry struct {
	txt     map[string]string
	expires time.Time
}

type addrEntry struct {
	ips     []net.IP
	expires time.Time
}

type mdnsCache struct {
	ptr     map[string]map[string]time.Time // service -> instance -> expires
	srv     map[string]srvEntry
	txt     map[string]txtEntry
	addr    map[string]addrEntry
	display map[string]string // normalized instance -> original DNS-SD instance name
}

func newMDNSCache() *mdnsCache {
	return &mdnsCache{
		ptr:     make(map[string]map[string]time.Time),
		srv:     make(map[string]srvEntry),
		txt:     make(map[string]txtEntry),
		addr:    make(map[string]addrEntry),
		display: make(map[string]string),
	}
}

func expiry(now time.Time, ttl uint32) time.Time {
	d := time.Duration(ttl) * time.Second
	if d <= 0 {
		return now
	}
	if d > mdnsMaxTTL {
		d = mdnsMaxTTL
	}
	return now.Add(d)
}

// apply folds parsed records into the cache. It only reports true when a
// record relevant to AirPlay was stored or deleted. DNS-SD TTL=0 is a
// goodbye/delete record, not "use the default TTL".
func (c *mdnsCache) apply(records []dnsRecord, now time.Time) bool {
	changed := false
	for _, rec := range records {
		name := normalizeDNSName(rec.Name)
		if rec.TTL == 0 {
			if c.deleteRecord(rec, name) {
				changed = true
			}
			continue
		}
		exp := expiry(now, rec.TTL)
		switch rec.Type {
		case dnsTypePTR:
			svc := name
			if !isAirplayService(svc) {
				continue
			}
			inst := normalizeDNSName(rec.PTR)
			if inst == "" {
				continue
			}
			m := c.ptr[svc]
			if m == nil {
				m = make(map[string]time.Time)
				c.ptr[svc] = m
			}
			m[inst] = exp
			c.display[inst] = strings.TrimSuffix(strings.TrimSpace(rec.PTR), ".")
			changed = true
		case dnsTypeSRV:
			if !belongsToAirplay(name) || rec.SRV.Port == 0 {
				continue
			}
			c.srv[name] = srvEntry{port: rec.SRV.Port, target: normalizeDNSName(rec.SRV.Target), expires: exp}
			changed = true
		case dnsTypeTXT:
			if !belongsToAirplay(name) {
				continue
			}
			c.txt[name] = txtEntry{txt: rec.TXT, expires: exp}
			changed = true
		case dnsTypeA, dnsTypeAAAA:
			if rec.IP == nil {
				continue
			}
			ent := c.addr[name]
			ent.ips = appendUniqueIP(ent.ips, rec.IP)
			ent.expires = exp
			c.addr[name] = ent
			changed = true
		}
	}
	return changed
}

// deleteRecord removes one TTL=0 goodbye record. Only records that were
// actually present count as a change, so duplicate goodbyes stay idempotent.
func (c *mdnsCache) deleteRecord(rec dnsRecord, name string) bool {
	switch rec.Type {
	case dnsTypePTR:
		if !isAirplayService(name) {
			return false
		}
		inst := normalizeDNSName(rec.PTR)
		if inst == "" {
			return false
		}
		m := c.ptr[name]
		if m == nil {
			return false
		}
		if _, ok := m[inst]; !ok {
			return false
		}
		delete(m, inst)
		if len(m) == 0 {
			delete(c.ptr, name)
		}
		delete(c.display, inst)
		return true
	case dnsTypeSRV:
		if !belongsToAirplay(name) {
			return false
		}
		if _, ok := c.srv[name]; !ok {
			return false
		}
		delete(c.srv, name)
		return true
	case dnsTypeTXT:
		if !belongsToAirplay(name) {
			return false
		}
		if _, ok := c.txt[name]; !ok {
			return false
		}
		delete(c.txt, name)
		return true
	case dnsTypeA, dnsTypeAAAA:
		ent, ok := c.addr[name]
		if !ok {
			return false
		}
		if rec.IP == nil {
			delete(c.addr, name)
			return true
		}
		kept := ent.ips[:0]
		removed := false
		for _, ip := range ent.ips {
			if ip.Equal(rec.IP) {
				removed = true
				continue
			}
			kept = append(kept, ip)
		}
		if !removed {
			return false
		}
		if len(kept) == 0 {
			delete(c.addr, name)
		} else {
			ent.ips = kept
			c.addr[name] = ent
		}
		return true
	}
	return false
}

func isAirplayService(name string) bool {
	for _, s := range airplayServices {
		if name == s {
			return true
		}
	}
	return false
}

func belongsToAirplay(name string) bool {
	for _, s := range airplayServices {
		if strings.HasSuffix(name, "."+s) {
			return true
		}
	}
	return false
}

func appendUniqueIP(ips []net.IP, ip net.IP) []net.IP {
	for _, old := range ips {
		if old.Equal(ip) {
			return ips
		}
	}
	return append(ips, append(net.IP(nil), ip...))
}

// buildDevices merges both service types into Device values, keyed by deviceid.
func (c *mdnsCache) buildDevices(now time.Time) []Device {
	type svcDevice struct {
		service      string
		instance     string
		name         string
		id           string
		model        string
		manufacturer string
		features     uint64
		flags        uint64
		pw           bool
		et           []int
		cn           []int
		srcvers      string
		protovers    string
		port         int
		addresses    []net.IP
	}
	var svcDevices []svcDevice
	for _, service := range airplayServices {
		for instance, exp := range c.ptr[service] {
			if now.After(exp) {
				continue
			}
			srv, ok := c.srv[instance]
			if !ok || now.After(srv.expires) {
				continue
			}
			txtEnt, ok := c.txt[instance]
			if !ok || now.After(txtEnt.expires) {
				continue
			}
			rawInstance := c.display[instance]
			if rawInstance == "" {
				rawInstance = instance
			}
			prefix := instancePrefix(rawInstance, service)
			name := prefix
			idPart := ""
			if strings.HasPrefix(service, "_raop") {
				if at := strings.IndexByte(prefix, '@'); at >= 0 {
					idPart = prefix[:at]
					name = prefix[at+1:]
				}
			}
			if name == "" {
				name = prefix
			}
			txt := txtEnt.txt
			id := txt["deviceid"]
			if id == "" {
				id = idPart
			}
			if norm, ok := normalizeMAC(id); ok {
				id = norm
			}
			features := uint64(0)
			if f := txt["features"]; f != "" {
				features, _ = ParseFeatures(f)
			} else if f := txt["ft"]; f != "" {
				features, _ = ParseFeatures(f)
			} else if f := txt["sf"]; f != "" {
				features = parseHexOrDecimal(f)
			}
			flags := parseHexOrDecimal(txt["flags"])
			if flags == 0 {
				flags = parseHexOrDecimal(txt["sf"])
			}
			sd := svcDevice{
				service:      service,
				instance:     instance,
				name:         name,
				id:           id,
				model:        firstNonEmpty(txt["model"], txt["am"]),
				manufacturer: txt["manufacturer"],
				features:     features,
				flags:        flags,
				pw:           txt["pw"] == "true" || txt["pw"] == "1",
				et:           parseIntList(txt["et"]),
				cn:           parseIntList(txt["cn"]),
				srcvers:      firstNonEmpty(txt["srcvers"], txt["vs"], txt["vn"]),
				protovers:    txt["protovers"],
				port:         int(srv.port),
			}
			if ent, ok := c.addr[srv.target]; ok && now.Before(ent.expires) {
				sd.addresses = append(sd.addresses, ent.ips...)
			}
			svcDevices = append(svcDevices, sd)
		}
	}

	merged := make(map[string]*Device)
	ids := make([]string, 0, len(svcDevices))
	for _, sd := range svcDevices {
		key := sd.id
		if key == "" {
			key = sd.service + "/" + sd.instance
		}
		d := merged[key]
		if d == nil {
			d = &Device{ID: sd.id, Protocol: "AirPlay"}
			merged[key] = d
			ids = append(ids, key)
		}
		isAirplay := strings.HasPrefix(sd.service, "_airplay")
		if isAirplay {
			d.Name = sd.name
			d.Port = sd.port
			d.Model = sd.model
			d.Manufacturer = sd.manufacturer
			d.Features = sd.features
			d.Flags = sd.flags
			d.SourceVersion = sd.srcvers
			d.ProtocolVersion = sd.protovers
		} else {
			if d.Name == "" {
				d.Name = sd.name
			}
			d.RAOPPort = sd.port
			if d.Model == "" {
				d.Model = sd.model
			}
			if d.Features == 0 {
				d.Features = sd.features
			}
			if d.Flags == 0 {
				d.Flags = sd.flags
			}
			if d.SourceVersion == "" {
				d.SourceVersion = sd.srcvers
			}
			d.EncryptionTypes = append([]int(nil), sd.et...)
			d.Codecs = append([]int(nil), sd.cn...)
		}
		d.RequiresPassword = d.RequiresPassword || sd.pw
		if d.ID == "" {
			d.ID = sd.id
		}
		for _, ip := range sd.addresses {
			d.Addresses = appendUniqueIP(d.Addresses, ip)
		}
	}

	out := make([]Device, 0, len(merged))
	for _, key := range ids {
		if d := merged[key]; d != nil && d.ID != "" {
			sort.SliceStable(d.Addresses, func(i, j int) bool {
				ii, jj := d.Addresses[i].To4() != nil, d.Addresses[j].To4() != nil
				if ii != jj {
					return ii
				}
				return d.Addresses[i].String() < d.Addresses[j].String()
			})
			out = append(out, *d)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// Discovery is a running mDNS browser for AirPlay/RAOP receivers.
type Discovery struct {
	mu          sync.Mutex
	cache       *mdnsCache
	devices     map[string]Device
	order       []string
	fingerprint string
	running     bool
	stop        chan struct{}
	queryConns  []*net.UDPConn
	listenConns []*net.UDPConn
	onChange    func()
}

// NewDiscovery returns an idle discovery instance; call Start to search.
func NewDiscovery() *Discovery {
	return &Discovery{cache: newMDNSCache(), devices: make(map[string]Device)}
}

// SetOnChange registers a callback fired whenever the device list changes.
func (d *Discovery) SetOnChange(fn func()) {
	d.mu.Lock()
	d.onChange = fn
	d.mu.Unlock()
}

// Running reports whether discovery is active.
func (d *Discovery) Running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.running
}

// Devices returns the current device list sorted by name.
func (d *Discovery) Devices() []Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Device, 0, len(d.order))
	for _, id := range d.order {
		if dev, ok := d.devices[id]; ok {
			out = append(out, dev)
		}
	}
	return out
}

// Start opens multicast listeners and query sockets. Idempotent.
func (d *Discovery) Start() error {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return nil
	}
	d.mu.Unlock()

	query, listen := openMDNSSockets()
	if len(query) == 0 && len(listen) == 0 {
		return ErrNoMDNSNetwork
	}
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		closeConns(query)
		closeConns(listen)
		return nil
	}
	d.queryConns = query
	d.listenConns = listen
	d.running = true
	d.stop = make(chan struct{})
	stop := d.stop
	d.mu.Unlock()

	for _, c := range query {
		go d.readLoop(c, stop)
	}
	for _, c := range listen {
		go d.readLoop(c, stop)
	}
	go d.searchLoop(stop)
	return nil
}

// Stop closes sockets and clears the device list.
func (d *Discovery) Stop() {
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return
	}
	d.running = false
	close(d.stop)
	query, listen := d.queryConns, d.listenConns
	d.queryConns, d.listenConns = nil, nil
	d.cache = newMDNSCache()
	d.devices = make(map[string]Device)
	d.order = nil
	d.fingerprint = ""
	fn := d.onChange
	d.mu.Unlock()
	closeConns(query)
	closeConns(listen)
	if fn != nil {
		fn()
	}
}

// Refresh sends another round of mDNS queries immediately.
func (d *Discovery) Refresh() {
	d.mu.Lock()
	conns := append([]*net.UDPConn(nil), d.queryConns...)
	instances := d.instancesLocked()
	running := d.running
	d.mu.Unlock()
	if !running {
		return
	}
	d.sendQueries(conns, instances)
}

func (d *Discovery) instancesLocked() []string {
	var out []string
	for _, service := range airplayServices {
		for inst := range d.cache.ptr[service] {
			out = append(out, inst)
		}
	}
	sort.Strings(out)
	return out
}

func (d *Discovery) sendQueries(conns []*net.UDPConn, instances []string) {
	dst := &net.UDPAddr{IP: mdnsGroup, Port: mdnsPort}
	for _, c := range conns {
		for _, service := range airplayServices {
			_, _ = c.WriteToUDP(buildDNSQuery(service, dnsTypePTR), dst)
		}
		for i, inst := range instances {
			if i >= 32 {
				break
			}
			_, _ = c.WriteToUDP(buildDNSQuery(inst, dnsTypeSRV), dst)
			_, _ = c.WriteToUDP(buildDNSQuery(inst, dnsTypeTXT), dst)
		}
	}
}

func (d *Discovery) searchLoop(stop chan struct{}) {
	d.Refresh()
	query := time.NewTicker(mdnsQueryPeriod)
	defer query.Stop()
	expire := time.NewTicker(mdnsExpireTick)
	defer expire.Stop()
	for {
		select {
		case <-stop:
			return
		case <-query.C:
			d.Refresh()
		case <-expire.C:
			d.expire()
		}
	}
}

func (d *Discovery) readLoop(c *net.UDPConn, stop chan struct{}) {
	buf := make([]byte, mdnsMaxPacket)
	for {
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := c.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-stop:
				return
			default:
				continue
			}
		}
		records, err := parseDNSPacket(buf[:n])
		if err != nil || len(records) == 0 {
			continue
		}
		d.ingest(records)
	}
}

func (d *Discovery) ingest(records []dnsRecord) {
	now := time.Now()
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return
	}
	if !d.cache.apply(records, now) {
		d.mu.Unlock()
		return
	}
	changed := d.rebuildLocked(now)
	fn := d.onChange
	d.mu.Unlock()
	if changed && fn != nil {
		fn()
	}
}

func (d *Discovery) expire() {
	now := time.Now()
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return
	}
	changed := d.rebuildLocked(now)
	fn := d.onChange
	d.mu.Unlock()
	if changed && fn != nil {
		fn()
	}
}

func (d *Discovery) rebuildLocked(now time.Time) bool {
	devs := d.cache.buildDevices(now)
	fingerprint := deviceFingerprint(devs)
	if fingerprint == d.fingerprint {
		return false
	}
	d.devices = make(map[string]Device, len(devs))
	d.order = d.order[:0]
	for _, dev := range devs {
		key := dev.ID
		if key == "" {
			continue
		}
		d.devices[key] = dev
		d.order = append(d.order, key)
	}
	d.fingerprint = fingerprint
	return true
}

func deviceFingerprint(devs []Device) string {
	var b strings.Builder
	for _, d := range devs {
		fmt.Fprintf(&b, "%s|%s|%d|%d|%d|%v|%v|%v|%s;", d.ID, d.Name, d.Port, d.RAOPPort, d.Features,
			d.EncryptionTypes, d.RequiresPassword, d.Addresses, d.Model)
	}
	return b.String()
}

func openMDNSSockets() (query, listen []*net.UDPConn) {
	group := &net.UDPAddr{IP: mdnsGroup, Port: mdnsPort}
	ifaces, _ := net.Interfaces()
	for i := range ifaces {
		ifi := &ifaces[i]
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 || ifi.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			ip4 := ip.To4()
			if ip4 == nil {
				continue
			}
			if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip4, Port: 0}); err == nil {
				query = append(query, c)
			}
		}
		if c, err := net.ListenMulticastUDP("udp4", ifi, group); err == nil {
			_ = c.SetReadBuffer(1 << 20)
			listen = append(listen, c)
		}
	}
	if len(query) == 0 {
		if c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0}); err == nil {
			query = append(query, c)
		}
	}
	return query, listen
}

func closeConns(conns []*net.UDPConn) {
	for _, c := range conns {
		_ = c.Close()
	}
}
