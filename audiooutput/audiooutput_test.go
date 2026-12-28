package audiooutput

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRunner struct {
	outputs map[string][]byte
	errs    map[string]error
	calls   []string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, key)
	if err := f.errs[key]; err != nil {
		return nil, err
	}
	if out, ok := f.outputs[key]; ok {
		return out, nil
	}
	return nil, errors.New("exit status 1")
}

func (f *fakeRunner) called(want string) bool {
	for _, c := range f.calls {
		if c == want {
			return true
		}
	}
	return false
}

const pactlShort = "0\talsa_output.pci\tmodule-alsa-card.c\ts16le 2ch 48000Hz\tRUNNING\n" +
	"1\talsa_output.usb\tmodule-alsa-card.c\ts16le 2ch 48000Hz\tSUSPENDED\n"

const pactlLong = `Sink #0
	State: RUNNING
	Name: alsa_output.pci
	Description: 内置音频 模拟立体声
	Driver: module-alsa-card.c
Sink #1
	State: SUSPENDED
	Name: alsa_output.usb
	Description: USB 耳机
	Driver: module-alsa-card.c
`

func TestSnapshotPactl(t *testing.T) {
	r := &fakeRunner{outputs: map[string][]byte{
		"pactl info":             []byte("Server Name: pulseaudio\nDefault Sink: alsa_output.usb\n"),
		"pactl list short sinks": []byte(pactlShort),
		"pactl list sinks":       []byte(pactlLong),
		"pactl get-default-sink": []byte("alsa_output.usb\n"),
	}}
	m := NewWithRunner(r, "echomusic")
	state, err := m.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Backend != "pulse" || !state.Available || len(state.Devices) != 2 {
		t.Fatalf("state=%+v", state)
	}
	if state.Devices[0].ID != "alsa_output.pci" || state.Devices[0].Name != "内置音频 模拟立体声" || state.Devices[0].Default {
		t.Errorf("device[0]=%+v", state.Devices[0])
	}
	if state.Devices[1].ID != "alsa_output.usb" || !state.Devices[1].Default {
		t.Errorf("device[1]=%+v", state.Devices[1])
	}
}

func TestSnapshotPactlDefaultFallbackInfo(t *testing.T) {
	r := &fakeRunner{
		outputs: map[string][]byte{
			"pactl info":             []byte("Server Name: pulseaudio\nDefault Sink: alsa_output.pci\n"),
			"pactl list short sinks": []byte(pactlShort),
			"pactl list sinks":       []byte(pactlLong),
		},
		errs: map[string]error{"pactl get-default-sink": errors.New("unknown command")},
	}
	state, err := NewWithRunner(r, "x").Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !state.Devices[0].Default {
		t.Fatalf("旧版 pactl 的 Default Sink 回退未生效: %+v", state.Devices)
	}
}

func TestSnapshotFallsBackToPipeWire(t *testing.T) {
	wpctl := `Audio
 ├─ Devices:
 │      46. Built-in Audio                      [vol: 1.00]
 ├─ Sinks:
 │  *   48. Built-in Audio Analog Stereo        [vol: 0.40]
 │      52. USB Audio                           [vol: 0.65]
 ├─ Sources:
 │      49. Built-in Audio Analog Stereo
`
	r := &fakeRunner{
		outputs: map[string][]byte{"wpctl status": []byte(wpctl)},
		errs:    map[string]error{"pactl info": errors.New("executable file not found")},
	}
	state, err := NewWithRunner(r, "x").Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Backend != "pipewire" || !state.Available || len(state.Devices) != 2 {
		t.Fatalf("state=%+v", state)
	}
	if state.Devices[0].ID != "48" || state.Devices[0].Name != "Built-in Audio Analog Stereo" || !state.Devices[0].Default {
		t.Errorf("device[0]=%+v", state.Devices[0])
	}
	if state.Devices[1].ID != "52" || state.Devices[1].Name != "USB Audio" || state.Devices[1].Default {
		t.Errorf("device[1]=%+v", state.Devices[1])
	}
}

func TestSnapshotNoBackend(t *testing.T) {
	r := &fakeRunner{}
	state, err := NewWithRunner(r, "x").Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Available || state.Backend != "none" || !strings.Contains(state.Message, "跟随系统默认输出") {
		t.Fatalf("state=%+v", state)
	}
	if len(state.Devices) != 0 {
		t.Fatalf("无后端不应伪造设备: %+v", state.Devices)
	}
}

func TestSwitchPactlSetsDefaultAndMovesOwnStreams(t *testing.T) {
	sinkInputs := `Sink Input #41
	Driver: protocol-native.c
	Properties:
		application.name = "echomusic"
		application.process.binary = "echomusic"
Sink Input #42
	Driver: protocol-native.c
	Properties:
		application.name = "firefox"
		application.process.binary = "firefox"
`
	r := &fakeRunner{outputs: map[string][]byte{
		"pactl info":                                  []byte("Server Name: pulse\nDefault Sink: alsa_output.pci\n"),
		"pactl list short sinks":                      []byte(pactlShort),
		"pactl list sinks":                            []byte(pactlLong),
		"pactl get-default-sink":                      []byte("alsa_output.pci\n"),
		"pactl list sink-inputs":                      []byte(sinkInputs),
		"pactl set-default-sink -- alsa_output.usb":   []byte{},
		"pactl move-sink-input -- 41 alsa_output.usb": []byte{},
	}}
	if err := NewWithRunner(r, "echomusic").Switch(context.Background(), "alsa_output.usb"); err != nil {
		t.Fatal(err)
	}
	if !r.called("pactl set-default-sink -- alsa_output.usb") {
		t.Fatalf("未切换默认 sink: %v", r.calls)
	}
	if !r.called("pactl move-sink-input -- 41 alsa_output.usb") {
		t.Fatalf("未迁移本进程串流: %v", r.calls)
	}
	if r.called("pactl move-sink-input -- 42 alsa_output.usb") {
		t.Fatalf("不应迁移其他应用串流: %v", r.calls)
	}
}

func TestSwitchPipeWire(t *testing.T) {
	r := &fakeRunner{
		outputs: map[string][]byte{
			"wpctl status":         []byte("Sinks:\n │  *   48. Built-in Audio [vol: 0.40]\n"),
			"wpctl set-default 48": []byte{},
		},
		errs: map[string]error{"pactl info": errors.New("not found")},
	}
	if err := NewWithRunner(r, "x").Switch(context.Background(), "48"); err != nil {
		t.Fatal(err)
	}
	if !r.called("wpctl set-default 48") {
		t.Fatalf("未调用 wpctl set-default: %v", r.calls)
	}
}

func TestSwitchRejectsUnknownOrUnavailable(t *testing.T) {
	noBackend := NewWithRunner(&fakeRunner{}, "x")
	if err := noBackend.Switch(context.Background(), "48"); !errors.Is(err, errNoBackend) {
		t.Fatalf("无后端应报 errNoBackend，实际 %v", err)
	}

	r := &fakeRunner{outputs: map[string][]byte{
		"pactl info":             []byte("Server Name: pulse\n"),
		"pactl list short sinks": []byte(pactlShort),
		"pactl list sinks":       []byte(pactlLong),
		"pactl get-default-sink": []byte("alsa_output.pci\n"),
	}}
	if err := NewWithRunner(r, "x").Switch(context.Background(), "does-not-exist"); !errors.Is(err, errUnknownDevice) {
		t.Fatalf("未知设备应报 errUnknownDevice，实际 %v", err)
	}
	if r.called("pactl set-default-sink does-not-exist") {
		t.Fatal("未知设备不应执行切换命令")
	}
}

func TestParsePactlOwnSinkInputsMatchesExactly(t *testing.T) {
	raw := `Sink Input #7
	Properties:
		application.name = "other"
		application.process.binary = "echomusic-go"
Sink Input #8
	Properties:
		application.name = "EchoMusicGo"
Sink Input #9
	Properties:
		application.name = "not-echomusic"
Sink Input #10
	Properties:
		application.process.binary = "echomusic-go-helper"
Sink Input #11
	Properties:
		application.process.binary = "echomusic-go-bi"
`
	got := parsePactlOwnSinkInputs([]byte(raw), "echomusic-go")
	if len(got) != 1 || got[0] != "7" {
		t.Fatalf("大小写精确匹配 binary 应只命中 #7: %v", got)
	}
	if got := parsePactlOwnSinkInputs([]byte(raw), "EchoMusicGo"); len(got) != 1 || got[0] != "8" {
		t.Fatalf("application.name 应大小写不敏感精确匹配: %v", got)
	}
	// comm 截断到 15 字节时允许前缀匹配。
	got = parsePactlOwnSinkInputs([]byte(raw), "echomusic-go-binary")
	if len(got) != 1 || got[0] != "11" {
		t.Fatalf("截断的 comm 应命中 #11: %v", got)
	}
	if got := parsePactlOwnSinkInputs([]byte(raw), ""); got != nil {
		t.Fatalf("空 appName 不应匹配: %v", got)
	}
}
