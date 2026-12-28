package airplay

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestStreamerSendsRTPAndSync(t *testing.T) {
	dataSock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer dataSock.Close()
	ctrlSock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer ctrlSock.Close()

	src := NewPCMSource()
	in := make([]int16, ALACFrameSize*2*4)
	for i := 0; i < ALACFrameSize*4; i++ {
		v := int16((i * 100) % 20000)
		in[i*2], in[i*2+1] = v, -v
	}
	floats := make([]float32, len(in))
	for i, v := range in {
		floats[i] = float32(v) / 32767
	}
	src.Write(floats, 2, 44100)

	cfg := StreamConfig{
		ServerAddr:  dataSock.LocalAddr().(*net.UDPAddr),
		ControlAddr: ctrlSock.LocalAddr().(*net.UDPAddr),
	}
	st, err := NewStreamer(cfg, src)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Start(); err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = ctrlSock.SetReadDeadline(time.Now().Add(2 * time.Second))
	cbuf := make([]byte, 64)
	n, _, err := ctrlSock.ReadFromUDP(cbuf)
	if err != nil {
		t.Fatalf("sync read: %v", err)
	}
	if n != 20 || cbuf[1]&0x7F != rtpSync {
		t.Fatalf("sync len=%d pt=%d", n, cbuf[1]&0x7F)
	}

	_ = dataSock.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 4000)
	n, _, err = dataSock.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("audio read: %v", err)
	}
	if n < 12 || buf[1]&0x7F != rtpAudioRealtime {
		t.Fatalf("audio len=%d pt=%d", n, buf[1]&0x7F)
	}
	if buf[1]&0x80 == 0 {
		t.Fatal("first audio packet should set marker")
	}
	if seq := binary.BigEndian.Uint16(buf[2:4]); seq != 0 {
		t.Fatalf("first seq=%d", seq)
	}
	payload := buf[12:n]
	decoded := decodeALACEscapeForTest(t, payload, 2)
	if len(decoded) != ALACFrameSize*2 {
		t.Fatalf("decoded samples=%d", len(decoded))
	}
	if decoded[0] != in[0] || decoded[1] != in[1] {
		t.Fatalf("decoded first=%d,%d want %d,%d", decoded[0], decoded[1], in[0], in[1])
	}
	if st.PacketsSent() == 0 {
		t.Fatal("PacketsSent=0")
	}

	// Retransmit the first packet.
	req := make([]byte, 12)
	req[0] = 0x80
	req[1] = 0x80 | rtpRetransmitReq
	copy(req[8:10], buf[2:4])
	binary.BigEndian.PutUint16(req[10:12], 1)
	st.HandleRetransmit(req, ctrlSock.LocalAddr().(*net.UDPAddr))
	_ = ctrlSock.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		n, _, err = ctrlSock.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("retransmit read: %v", err)
		}
		if n >= 4 && buf[1]&0x7F == rtpRetransmitReply {
			if binary.BigEndian.Uint16(buf[2:4]) != 0 {
				t.Fatalf("retransmit seq=%d", binary.BigEndian.Uint16(buf[2:4]))
			}
			break
		}
	}
}

func TestStreamerResetSyncAfterFlush(t *testing.T) {
	st, err := NewStreamer(StreamConfig{ServerAddr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 6000}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	st.firstSync = true
	st.lastSyncTS = 12345
	st.firstPacket = false
	st.mu.Unlock()
	st.ResetSync()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.firstSync || st.lastSyncTS != 0 || !st.firstPacket {
		t.Fatalf("ResetSync 状态未清空: firstSync=%v lastSyncTS=%d firstPacket=%v",
			st.firstSync, st.lastSyncTS, st.firstPacket)
	}
}

func TestBuildRTPPacket(t *testing.T) {
	payload := []byte{1, 2, 3}
	p := buildRTPPacket(96, 7, 1234, 0xDEADBEEF, true, payload)
	if len(p) != 15 || p[0] != 0x80 || p[1] != 0x80|96 {
		t.Fatalf("header=% x", p[:2])
	}
	if binary.BigEndian.Uint16(p[2:4]) != 7 || binary.BigEndian.Uint32(p[4:8]) != 1234 ||
		binary.BigEndian.Uint32(p[8:12]) != 0xDEADBEEF {
		t.Fatalf("packet=% x", p)
	}
	if p[12] != 1 || p[14] != 3 {
		t.Fatalf("payload=%v", p[12:])
	}
}
