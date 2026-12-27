package services

// 听歌识曲编排测试：端点装配、结果映射、采集不可用、PCM 归一、重采样/量化、
// 以及 WAV 文件解码（真实 MyGo 解码器）。不触网、不碰真实录音设备。

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const audioMatchJSON = `{"status":1,"error_code":0,"data":[
	{"mixsongid":"339415062","songname":"晴天","singername":"周杰伦","album_id":"77",
	 "hash_hit":"H1","union_cover":"https://img.example/{size}/c.jpg","dist":0.05,
	 "privilege":8,"songid":9001,"timelength_128":269000,
	 "authors":[{"author_id":6452,"author_name":"周杰伦"}],
	 "album":[{"albumid":"77","albumname":"叶惠美"}],
	 "res_privilege":[{"type":"audio","pay_type":0,"trans_param":{}}]}
]}`

func TestAudioMatchRecognizeFileMapsMatches(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(audioMatchJSON)}}
	svc := NewAudioMatch(st, c)
	// 注入解码：跳过真实文件解码，直接给一段 8 字节合法 PCM。
	svc.decodeFile = func(string) ([]byte, error) { return []byte{1, 2, 3, 4, 5, 6, 7, 8}, nil }

	res, err := svc.RecognizeFile(context.Background(), "whatever.mp3")
	if err != nil {
		t.Fatalf("RecognizeFile 失败: %v", err)
	}
	if len(res.Matches) != 1 {
		t.Fatalf("应有 1 条匹配，实际 %d", len(res.Matches))
	}
	m := res.Matches[0]
	if m.Song.ID != "339415062" || m.Song.Title != "晴天" {
		t.Fatalf("歌曲映射不符: %+v", m.Song)
	}
	if m.Song.AudioID == nil || *m.Song.AudioID != 9001 {
		t.Fatalf("AudioID 未映射: %v", m.Song.AudioID)
	}
	if m.Song.CoverURL != "https://img.example/240/c.jpg" {
		t.Fatalf("封面未替换: %q", m.Song.CoverURL)
	}
	if m.Confidence == nil || math.Abs(*m.Confidence-0.95) > 1e-9 {
		t.Fatalf("置信度不符: %v", m.Confidence)
	}
	// 端点装配：网关指纹路径、Body 是原始 PCM。
	if len(c.endpoints) != 1 {
		t.Fatalf("应发 1 次请求，实际 %d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Path != "/fingerprint.service/v1/music_trackid_mulit" {
		t.Fatalf("路径不符: %s", ep.Path)
	}
	if !bytes.Equal(ep.Body, []byte{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Fatalf("Body 应为原始 PCM: %v", ep.Body)
	}
}

func TestAudioMatchEmptyResultIsSuccess(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[]}`)}}
	svc := NewAudioMatch(st, c)
	svc.decodeFile = func(string) ([]byte, error) { return []byte{9, 9, 9, 9}, nil }
	res, err := svc.RecognizeFile(context.Background(), "x.wav")
	if err != nil {
		t.Fatalf("空结果应为成功: %v", err)
	}
	if res == nil || len(res.Matches) != 0 {
		t.Fatalf("空结果应有空 Matches: %+v", res)
	}
}

func TestAudioMatchCaptureUnavailable(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{}
	svc := NewAudioMatch(st, c)
	svc.captureOK = func() bool { return false }
	_, err := svc.Listen(context.Background())
	if err != ErrCaptureUnavailable {
		t.Fatalf("应为 ErrCaptureUnavailable，实际 %v", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("采集不可用时不应发请求")
	}
}

func TestAudioMatchListenUsesRecorder(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(audioMatchJSON)}}
	svc := NewAudioMatch(st, c)
	svc.captureOK = func() bool { return true }
	svc.recordPCM = func(context.Context, int) ([]byte, error) { return []byte{0x10, 0x20}, nil }
	res, err := svc.Listen(context.Background())
	if err != nil {
		t.Fatalf("Listen 失败: %v", err)
	}
	if len(res.Matches) != 1 {
		t.Fatalf("应有 1 条结果: %+v", res)
	}
	if !bytes.Equal(c.endpoints[0].Body, []byte{0x10, 0x20}) {
		t.Fatalf("Body 应为采集到的 PCM: %v", c.endpoints[0].Body)
	}
}

func TestNormalizePCM(t *testing.T) {
	// 超长截断到上限；奇数长度去掉最后一字节。
	long := make([]byte, maxPCMBytes+10)
	if got := normalizePCM(long); len(got) != maxPCMBytes {
		t.Fatalf("超长未截断: %d", len(got))
	}
	if got := normalizePCM([]byte{1, 2, 3}); len(got) != 2 {
		t.Fatalf("奇数长度未去尾: %d", len(got))
	}
	if got := normalizePCM(nil); len(got) != 0 {
		t.Fatalf("空输入应保持空: %d", len(got))
	}
}

func TestResampleMonoHalvesAndQuantize(t *testing.T) {
	// 16000Hz → 8000Hz：样本数约减半。
	in := make([]float32, 1600)
	for i := range in {
		in[i] = 0.5
	}
	out := resampleMono(in, 16000, 8000)
	if len(out) != 800 {
		t.Fatalf("重采样样本数不符: %d", len(out))
	}
	pcm := floatToInt16LE(out)
	if len(pcm) != 800*2 {
		t.Fatalf("PCM 字节数不符: %d", len(pcm))
	}
	first := int16(binary.LittleEndian.Uint16(pcm))
	if first < 16380 || first > 16384 {
		t.Fatalf("0.5 应量化到约 16383，实际 %d", first)
	}
	// 超范围应被钳制。
	clamped := floatToInt16LE([]float32{2.0, -2.0})
	if int16(binary.LittleEndian.Uint16(clamped)) != 32767 ||
		int16(binary.LittleEndian.Uint16(clamped[2:])) != -32767 {
		t.Fatalf("钳制失败: %v", clamped)
	}
}

func TestDecodeAudioFilePCMWAV(t *testing.T) {
	// 造一个 16kHz 单声道 16bit WAV，含 1600 个 0.5 幅度样本。
	samples := make([]int16, 1600)
	for i := range samples {
		samples[i] = 16383
	}
	wav := buildWAV(samples, 16000)
	path := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(path, wav, 0o600); err != nil {
		t.Fatal(err)
	}
	pcm, err := decodeAudioFilePCM(path)
	if err != nil {
		t.Fatalf("WAV 解码失败: %v", err)
	}
	// 16000→8000 约减半 → 800 样本 = 1600 字节。
	if len(pcm) < 1500 || len(pcm) > 1700 {
		t.Fatalf("解码长度异常: %d", len(pcm))
	}
	if len(pcm)%2 != 0 {
		t.Fatalf("PCM 长度应为偶数: %d", len(pcm))
	}
}

func TestDecodeAudioFilePCMUnsupported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.bin")
	if err := os.WriteFile(path, []byte("not audio at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeAudioFilePCM(path); err == nil {
		t.Fatal("非音频应报错")
	}
}

// buildWAV 造一个最小 PCM WAV（mono, 16-bit）。
func buildWAV(samples []int16, rate int) []byte {
	dataBytes := len(samples) * 2
	var b bytes.Buffer
	writeStr := func(s string) { b.WriteString(s) }
	writeU32 := func(v uint32) { _ = binary.Write(&b, binary.LittleEndian, v) }
	writeU16 := func(v uint16) { _ = binary.Write(&b, binary.LittleEndian, v) }
	writeStr("RIFF")
	writeU32(uint32(36 + dataBytes))
	writeStr("WAVE")
	writeStr("fmt ")
	writeU32(16)
	writeU16(1)                // PCM
	writeU16(1)                // mono
	writeU32(uint32(rate))     // sample rate
	writeU32(uint32(rate * 2)) // byte rate = rate * block align(2)
	writeU16(2)                // block align
	writeU16(16)               // bits per sample
	writeStr("data")
	writeU32(uint32(dataBytes))
	for _, s := range samples {
		writeU16(uint16(s))
	}
	return b.Bytes()
}

// ---- ready / 能力 / 校验分支 ----

func TestAudioMatchReadyBranches(t *testing.T) {
	st := openStore(t)
	if err := (&AudioMatchService{}).ready(); err == nil {
		t.Fatal("nil st 应报错")
	}
	if err := (&AudioMatchService{st: st}).ready(); err == nil {
		t.Fatal("nil client 应报错")
	}
	if err := (&AudioMatchService{st: st, client: &fakeClient{}}).ready(); err != nil {
		t.Fatalf("完整依赖不应报错: %v", err)
	}
}

func TestAudioMatchCaptureAvailableBranches(t *testing.T) {
	var nilSvc *AudioMatchService
	if nilSvc.CaptureAvailable() {
		t.Fatal("nil service 应不可用")
	}
	if (&AudioMatchService{}).CaptureAvailable() {
		t.Fatal("captureOK 为 nil 应不可用")
	}
	if !(&AudioMatchService{captureOK: func() bool { return true }}).CaptureAvailable() {
		t.Fatal("captureOK=true 应可用")
	}
}

func TestRecognizeFileValidation(t *testing.T) {
	st := openStore(t)
	svc := NewAudioMatch(st, &fakeClient{})
	if _, err := svc.RecognizeFile(context.Background(), ""); err == nil {
		t.Fatal("空路径应报错")
	}
	noDecode := &AudioMatchService{st: st, client: &fakeClient{}}
	if _, err := noDecode.RecognizeFile(context.Background(), "x"); err == nil {
		t.Fatal("decodeFile 为 nil 应报错")
	}
}

func TestRecognizeEmptyPCM(t *testing.T) {
	st := openStore(t)
	svc := NewAudioMatch(st, &fakeClient{})
	if _, err := svc.recognize(context.Background(), nil); err == nil {
		t.Fatal("空 PCM 应报错")
	}
	if _, err := svc.recognize(context.Background(), []byte{1}); err == nil {
		t.Fatal("奇数字节归一为空后应报错")
	}
}

func TestListenRecordErrorPropagates(t *testing.T) {
	st := openStore(t)
	svc := NewAudioMatch(st, &fakeClient{})
	svc.captureOK = func() bool { return true }
	svc.recordPCM = func(context.Context, int) ([]byte, error) { return nil, errors.New("boom") }
	if _, err := svc.Listen(context.Background()); err == nil {
		t.Fatal("录音失败应向上传播")
	}
}

// ---- 录音工具挑选与读取（用可注入 exec 接缝，不碰真实设备）----

func TestCandidateRecordersAndPick(t *testing.T) {
	tools := candidateRecorders()
	if len(tools) == 0 {
		t.Fatal("Linux 上候选录音工具不应为空")
	}
	for _, tool := range tools {
		if tool.name == "" || len(tool.args(8)) == 0 {
			t.Fatalf("工具参数不完整: %+v", tool)
		}
	}
	oldLook := lookPath
	defer func() { lookPath = oldLook }()
	lookPath = func(name string) (string, error) {
		if name == "arecord" {
			return "/usr/bin/arecord", nil
		}
		return "", os.ErrNotExist
	}
	if got := pickRecorder(); got == nil || got.name != "arecord" {
		t.Fatalf("应挑到 arecord: %+v", got)
	}
	lookPath = func(string) (string, error) { return "", os.ErrNotExist }
	if pickRecorder() != nil {
		t.Fatal("无工具时应返回 nil")
	}
	if systemCaptureAvailable() {
		t.Fatal("无工具时应报告不可用")
	}
}

func TestRecordSystemPCMReadsBytes(t *testing.T) {
	// 造一个固定内容的临时文件作为「录音输出」。
	payload := bytes.Repeat([]byte{0xAB}, 1000)
	src := filepath.Join(t.TempDir(), "pcm.raw")
	if err := os.WriteFile(src, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	oldLook, oldCmd := lookPath, commandCtx
	defer func() { lookPath, commandCtx = oldLook, oldCmd }()
	lookPath = func(string) (string, error) { return "/fake/rec", nil }
	commandCtx = func(context.Context, string, ...string) *exec.Cmd {
		return exec.Command("cat", src)
	}
	got, err := recordSystemPCM(context.Background(), 1)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("应读回全部字节: got %d want %d", len(got), len(payload))
	}
}

func TestRecordSystemPCMUnavailable(t *testing.T) {
	oldLook := lookPath
	defer func() { lookPath = oldLook }()
	lookPath = func(string) (string, error) { return "", os.ErrNotExist }
	if _, err := recordSystemPCM(context.Background(), 1); err != ErrCaptureUnavailable {
		t.Fatalf("应为 ErrCaptureUnavailable: %v", err)
	}
}

func TestRecordSystemPCMEmptyOutput(t *testing.T) {
	oldLook, oldCmd := lookPath, commandCtx
	defer func() { lookPath, commandCtx = oldLook, oldCmd }()
	lookPath = func(string) (string, error) { return "/fake/rec", nil }
	commandCtx = func(context.Context, string, ...string) *exec.Cmd { return exec.Command("true") }
	if _, err := recordSystemPCM(context.Background(), 1); err == nil {
		t.Fatal("无输出应报错")
	}
}

// ---- 重采样 / 解码错误分支 ----

func TestResampleMonoEdges(t *testing.T) {
	if got := resampleMono(nil, 44100, 8000); len(got) != 0 {
		t.Fatalf("空输入应为空: %d", len(got))
	}
	same := []float32{1, 2, 3}
	if got := resampleMono(same, 8000, 8000); len(got) != 3 {
		t.Fatalf("同采样率应原样返回: %d", len(got))
	}
	if got := resampleMono([]float32{1}, 1_000_000, 1); len(got) != 0 {
		t.Fatalf("低于一帧应返回 nil: %d", len(got))
	}
}

func TestDecodeAudioFilePCMReadError(t *testing.T) {
	if _, err := decodeAudioFilePCM(filepath.Join(t.TempDir(), "missing.wav")); err == nil {
		t.Fatal("不存在的文件应报错")
	}
}

type errDecoder struct{}

func (errDecoder) Read([]float32) (int, error) { return 0, errors.New("decode fail") }
func (errDecoder) Channels() int               { return 1 }

type stallDecoder struct{}

func (stallDecoder) Read([]float32) (int, error) { return 0, nil }
func (stallDecoder) Channels() int               { return 1 }

func TestDecodeToMonoErrors(t *testing.T) {
	if _, err := decodeToMono(errDecoder{}, 1); err == nil {
		t.Fatal("解码错误应向上传播")
	}
	if _, err := decodeToMono(stallDecoder{}, 1); err == nil {
		t.Fatal("无进展应报错")
	}
}

func TestRecognizeFileDecodeErrorBranch(t *testing.T) {
	st := openStore(t)
	svc := NewAudioMatch(st, &fakeClient{})
	svc.decodeFile = func(string) ([]byte, error) { return nil, errors.New("decode") }
	if _, err := svc.RecognizeFile(context.Background(), "x.wav"); err == nil {
		t.Fatal("解码失败应传播")
	}
}

func TestRecognizeExecuteErrorBranch(t *testing.T) {
	st := openStore(t)
	svc := NewAudioMatch(st, &fakeClient{err: errors.New("net")})
	svc.decodeFile = func(string) ([]byte, error) { return []byte{1, 2}, nil }
	if _, err := svc.RecognizeFile(context.Background(), "x.wav"); err == nil {
		t.Fatal("端点失败应传播")
	}
}

func TestListenRecognizeErrorBranch(t *testing.T) {
	st := openStore(t)
	svc := NewAudioMatch(st, &fakeClient{err: errors.New("net")})
	svc.captureOK = func() bool { return true }
	svc.recordPCM = func(context.Context, int) ([]byte, error) { return []byte{1, 2}, nil }
	if _, err := svc.Listen(context.Background()); err == nil {
		t.Fatal("识别失败应传播")
	}
}
