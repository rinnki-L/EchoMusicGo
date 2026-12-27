package cast

import (
	"net"
	"testing"
	"time"
)

func notifyPacket(nts, usn, nt, location string) []byte {
	pkt := "NOTIFY * HTTP/1.1\r\n" +
		"HOST: 239.255.255.250:1900\r\n"
	if location != "" {
		pkt += "LOCATION: " + location + "\r\n"
	}
	pkt += "NT: " + nt + "\r\n" +
		"NTS: " + nts + "\r\n" +
		"USN: " + usn + "\r\n" +
		"CACHE-CONTROL: max-age=120\r\n" +
		"SERVER: Linux UPnP/1.0 Test/1.0\r\n\r\n"
	return []byte(pkt)
}

func TestSSDPNotifyAliveAddsCandidate(t *testing.T) {
	d := NewDiscovery()
	changes := 0
	d.SetOnChange(func() { changes++ })

	d.accept(notifyPacket("ssdp:alive", "uuid:notify-1::urn:schemas-upnp-org:device:MediaRenderer:1",
		"urn:schemas-upnp-org:device:MediaRenderer:1", "http://0.0.0.0:49152/description.xml"),
		net.IPv4(192, 168, 1, 42))

	cands := d.Candidates()
	if len(cands) != 1 {
		t.Fatalf("candidates=%d want 1", len(cands))
	}
	c := cands[0]
	if c.Identity != "uuid:notify-1" || c.Location != "http://192.168.1.42:49152/description.xml" {
		t.Fatalf("unexpected candidate: %+v", c)
	}
	if c.ST != "urn:schemas-upnp-org:device:MediaRenderer:1" || c.Server == "" {
		t.Errorf("ST/Server not captured: %+v", c)
	}
	if c.Expires.Sub(c.LastSeen) != 120*time.Second {
		t.Errorf("cache-control TTL not applied: last=%v expires=%v", c.LastSeen, c.Expires)
	}
	if changes != 1 {
		t.Errorf("change callbacks=%d want 1", changes)
	}

	// Re-announcing the same endpoint refreshes LastSeen without a set change.
	before := c.LastSeen
	time.Sleep(2 * time.Millisecond)
	d.accept(notifyPacket("ssdp:alive", "uuid:notify-1::urn:schemas-upnp-org:device:MediaRenderer:1",
		"urn:schemas-upnp-org:device:MediaRenderer:1", "http://0.0.0.0:49152/description.xml"),
		net.IPv4(192, 168, 1, 42))
	cands = d.Candidates()
	if len(cands) != 1 {
		t.Fatalf("re-announce changed candidate count to %d", len(cands))
	}
	if !cands[0].LastSeen.After(before) {
		t.Error("re-announce did not refresh LastSeen")
	}
	if changes != 1 {
		t.Errorf("re-announce fired change callback: %d", changes)
	}
}

func TestSSDPNotifyByebyeRemovesCandidate(t *testing.T) {
	d := NewDiscovery()
	changes := 0
	d.SetOnChange(func() { changes++ })

	usn := "uuid:gone-1::urn:schemas-upnp-org:device:MediaRenderer:1"
	d.accept(notifyPacket("ssdp:alive", usn,
		"urn:schemas-upnp-org:device:MediaRenderer:1", "http://192.168.1.7/d.xml"),
		net.IPv4(192, 168, 1, 7))
	if len(d.Candidates()) != 1 {
		t.Fatal("alive did not add candidate")
	}
	d.accept(notifyPacket("ssdp:byebye", usn,
		"urn:schemas-upnp-org:device:MediaRenderer:1", ""),
		net.IPv4(192, 168, 1, 7))
	if got := len(d.Candidates()); got != 0 {
		t.Fatalf("byebye left %d candidates", got)
	}
	if changes != 2 {
		t.Errorf("change callbacks=%d want 2 (add + remove)", changes)
	}
	// Unknown byebye is a no-op, not an error and not a spurious callback.
	d.accept(notifyPacket("ssdp:byebye", "uuid:never-seen",
		"urn:schemas-upnp-org:device:MediaRenderer:1", ""), net.IPv4(192, 168, 1, 9))
	if changes != 2 {
		t.Errorf("unknown byebye fired callback: %d", changes)
	}
}

func TestSSDPNotifyUpdateKeepsLocation(t *testing.T) {
	d := NewDiscovery()
	usn := "uuid:upd-1::urn:schemas-upnp-org:device:MediaRenderer:1"
	d.accept(notifyPacket("ssdp:alive", usn,
		"urn:schemas-upnp-org:device:MediaRenderer:1", "http://192.168.1.8/a.xml"),
		net.IPv4(192, 168, 1, 8))
	d.accept(notifyPacket("ssdp:update", usn,
		"urn:schemas-upnp-org:device:MediaRenderer:2", ""),
		net.IPv4(192, 168, 1, 8))
	cands := d.Candidates()
	if len(cands) != 1 {
		t.Fatalf("candidates=%d", len(cands))
	}
	if cands[0].Location != "http://192.168.1.8/a.xml" {
		t.Errorf("update dropped known location: %q", cands[0].Location)
	}
	if cands[0].ST != "urn:schemas-upnp-org:device:MediaRenderer:2" {
		t.Errorf("update did not refresh NT: %q", cands[0].ST)
	}
}

func TestSSDPNotifyIgnoresMalformed(t *testing.T) {
	d := NewDiscovery()
	bad := [][]byte{
		[]byte("NOTIFY * HTTP/1.1\r\nNTS: ssdp:alive\r\nLOCATION: http://1.2.3.4/x\r\n\r\n"), // no USN
		notifyPacket("ssdp:alive", "uuid:bad-loc", "urn:schemas-upnp-org:device:MediaRenderer:1", "ftp://1.2.3.4/x"),
		notifyPacket("ssdp:something-else", "uuid:bad-nts", "urn:schemas-upnp-org:device:MediaRenderer:1", "http://1.2.3.4/x"),
		[]byte("M-SEARCH * HTTP/1.1\r\nUSN: uuid:x\r\n\r\n"),
	}
	for _, p := range bad {
		d.accept(p, net.IPv4(192, 168, 1, 3))
	}
	if got := len(d.Candidates()); got != 0 {
		t.Fatalf("malformed NOTIFY added %d candidates", got)
	}
}

func TestSSDPResponseStillWorksAfterNotifySupport(t *testing.T) {
	d := NewDiscovery()
	pkt := []byte("HTTP/1.1 200 OK\r\n" +
		"USN: uuid:resp-1::urn:schemas-upnp-org:device:MediaRenderer:1\r\n" +
		"LOCATION: http://192.168.1.5:9/d.xml\r\n" +
		"ST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n" +
		"CACHE-CONTROL: max-age=300\r\n\r\n")
	d.accept(pkt, net.IPv4(192, 168, 1, 5))
	if len(d.Candidates()) != 1 {
		t.Fatal("M-SEARCH response no longer accepted")
	}
}
