package services

import (
	"net"
	"strings"
	"testing"
	"time"

	"probe/cast"
	"probe/cast/airplay"
)

func TestReconcileAirPlayDevices(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	c.reconcileAirPlay([]airplay.Device{
		{
			ID: "AA:BB:CC:DD:EE:FF", Name: "客厅音箱", Model: "AudioAccessory5,1",
			Addresses: []net.IP{net.IPv4(192, 168, 1, 23)}, Port: 7000, RAOPPort: 5000,
			EncryptionTypes: []int{0, 1},
		},
		{
			ID: "11:22:33:44:55:66", Name: "HomePod", Model: "AudioAccessory6,1",
			Addresses: []net.IP{net.IPv4(192, 168, 1, 24)}, Port: 7000,
		},
	})
	snap := c.Snapshot()
	if len(snap.Devices) != 2 {
		t.Fatalf("devices=%+v", snap.Devices)
	}
	byName := map[string]CastDevice{}
	for _, d := range snap.Devices {
		byName[d.Name] = d
		if d.Protocol != "AirPlay" {
			t.Fatalf("protocol=%q", d.Protocol)
		}
	}
	if d := byName["客厅音箱"]; !d.Available {
		t.Fatalf("RAOP device should be available: %+v", d)
	}
	if d := byName["HomePod"]; d.Available || !strings.Contains(d.Detail, "Phase1") {
		t.Fatalf("AirPlay2-only device should be unsupported: %+v", d)
	}
	if c.ProtocolOf("airplay:AA:BB:CC:DD:EE:FF") != "AirPlay" {
		t.Fatal("ProtocolOf AirPlay device")
	}

	// Device disappears: entry must be removed.
	c.reconcileAirPlay(nil)
	if got := len(c.Snapshot().Devices); got != 0 {
		t.Fatalf("after removal devices=%d", got)
	}
}

func TestAirPlaySnapshotUsesLocalStatus(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	c.mu.Lock()
	c.active = true
	c.protocol = "AirPlay"
	c.deviceName = "客厅音箱"
	c.hasMedia = false
	c.mu.Unlock()
	c.SetLocalStatus(func() (bool, bool, time.Duration, time.Duration) {
		return true, true, 42 * time.Second, 180 * time.Second
	})
	snap := c.Snapshot()
	if !snap.Playing || !snap.HasMedia || snap.Position != 42*time.Second || snap.Duration != 180*time.Second {
		t.Fatalf("snapshot=%+v", snap)
	}
	if c.RemotePlayback() {
		t.Fatal("AirPlay should not be treated as remote playback")
	}
}

func TestReconcileDLNAKeepsProtocol(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	c.reconcile([]cast.Candidate{{Identity: "uuid:x", Location: "http://192.168.1.9/desc.xml"}})
	if got := c.ProtocolOf("uuid:x"); got != "DLNA" {
		t.Fatalf("protocol=%q", got)
	}
}
