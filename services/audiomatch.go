package services

// 听歌识曲编排（audio_match）：把原始 PCM 指纹上传网关换取候选歌曲。
//
// 输入形态（对齐上游 module/audio_match.rs:276-282）：base64 的**单声道 16 位
// PCM**，长度 ≤160000 字节（≈10 秒 @8kHz）。因此本服务负责把「能拿到的音频」
// 统一成 8kHz 单声道 s16le，再交给 api/audio_match。
//
// 采集能力（关键限制，务必如实对外报告）：
//   - MyGo v0.11.1 的 audio 包只有播放（PulseAudio/ALSA 输出），**没有**录音/
//     麦克风/回环采集 API，也没有 plugins/audiocapture 插件。故系统级采集无法
//     通过 MyGo 完成。
//   - 本服务退而用系统自带的录音命令行工具（pw-record / parecord / arecord /
//     ffmpeg）按 8kHz 单声道 s16le 直接录到 stdout，作为「当前环境可用的采集
//     后端」；工具缺失时 CaptureAvailable=false，界面改走「选音频文件识别」。
//     Linux 上用默认输入源（麦克风）；要识别系统正在播放的声音，需把默认
//     输入指到对应 monitor 源，这属操作系统路由，非应用可强制。
//   - 文件识别用 MyGo 内置解码器（WAV 内核自带；mp3/flac/aac/mp4/vorbis 由下方
//     空导入注册）解成 float32，再降混单声道 + 线性重采样到 8kHz。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"runtime"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"

	// 触发 MyGo 内置解码器注册（与 player/player.go 同一套，零新增解码库）。
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/mp4"
	_ "github.com/egoist/mygo/audio/vorbis"

	"probe/api/audio_match"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

const (
	audioMatchSampleRate = 8000
	audioMatchSeconds    = 8
	// maxPCMBytes 与 api/audio_match 保持一致：160000 字节 = 80000 样本 @8k。
	maxPCMBytes = 160000
)

// ErrCaptureUnavailable 表示当前环境没有可用的系统音频采集后端。
var ErrCaptureUnavailable = apierr.New(apierr.KindUnsupported, "当前环境不支持系统音频采集")

// lookPath / commandCtx 是 exec 的可注入接缝：测试替换后可在不启动真实录音
// 设备的前提下覆盖采集读取逻辑（生产默认即 exec.LookPath / exec.CommandContext）。
var (
	lookPath   = exec.LookPath
	commandCtx = exec.CommandContext
)

// AudioMatchMatch 是一条识别候选。Song 已映射成可播放的 domain.SearchSong。
type AudioMatchMatch struct {
	Song       domain.SearchSong
	Distance   *float64
	Confidence *float64
	TimeOffset *int64
}

// AudioMatchResult 是一次识别结果（可能是空列表：识别成功但没匹配到）。
type AudioMatchResult struct {
	Matches []AudioMatchMatch
}

// AudioMatchService 是听歌识曲编排入口。零值不可用，用 NewAudioMatch 构造。
// 采集/解码函数以字段形式存在，测试可注入假实现，不碰真实设备与网络。
type AudioMatchService struct {
	st     *store.Store
	client EndpointCaller

	recordPCM  func(ctx context.Context, seconds int) ([]byte, error)
	captureOK  func() bool
	decodeFile func(path string) ([]byte, error)
}

// NewAudioMatch 构造听歌识曲服务。st 用于合成设备身份，client 是端点传输。
func NewAudioMatch(st *store.Store, client EndpointCaller) *AudioMatchService {
	return &AudioMatchService{
		st:         st,
		client:     client,
		recordPCM:  recordSystemPCM,
		captureOK:  systemCaptureAvailable,
		decodeFile: decodeAudioFilePCM,
	}
}

func (s *AudioMatchService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// CaptureAvailable 报告当前环境是否能做系统级音频采集（有可用录音工具）。
func (s *AudioMatchService) CaptureAvailable() bool {
	if s == nil || s.captureOK == nil {
		return false
	}
	return s.captureOK()
}

// Listen 采集一段音频并识别。采集后端不可用时返回 ErrCaptureUnavailable。
func (s *AudioMatchService) Listen(ctx context.Context) (*AudioMatchResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if !s.CaptureAvailable() || s.recordPCM == nil {
		return nil, ErrCaptureUnavailable
	}
	pcm, err := s.recordPCM(ctx, audioMatchSeconds)
	if err != nil {
		return nil, err
	}
	return s.recognize(ctx, pcm)
}

// RecognizeFile 识别磁盘上的一个音频文件（降采样到 8kHz 单声道后上传）。
func (s *AudioMatchService) RecognizeFile(ctx context.Context, path string) (*AudioMatchResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, apierr.New(apierr.KindInput, "未选择音频文件")
	}
	if s.decodeFile == nil {
		return nil, apierr.New(apierr.KindUnsupported, "当前环境不支持音频文件识别")
	}
	pcm, err := s.decodeFile(path)
	if err != nil {
		return nil, err
	}
	return s.recognize(ctx, pcm)
}

// recognize 把 PCM 归一后调用端点并映射结果。
func (s *AudioMatchService) recognize(ctx context.Context, pcm []byte) (*AudioMatchResult, error) {
	pcm = normalizePCM(pcm)
	if len(pcm) == 0 {
		return nil, apierr.New(apierr.KindInput, "没有采集到可识别的音频")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	matches, err := audio_match.Execute(ctx, s.client, id, audio_match.Query{
		PCMBase64: base64.StdEncoding.EncodeToString(pcm),
	})
	if err != nil {
		return nil, err
	}
	result := &AudioMatchResult{Matches: make([]AudioMatchMatch, 0, len(matches))}
	for _, m := range matches {
		summary := m.Song.SongSummary
		summary.HasAccompaniment = m.Song.Metadata.HasAccompaniment
		result.Matches = append(result.Matches, AudioMatchMatch{
			Song: domain.SearchSong{
				SongSummary: summary,
				AudioID:     m.Song.Metadata.AudioID,
			},
			Distance:   m.Distance,
			Confidence: m.Confidence,
			TimeOffset: m.TimeOffset,
		})
	}
	return result, nil
}

// normalizePCM 收敛到 ≤160000 字节且长度为偶数（16 位样本）。
func normalizePCM(pcm []byte) []byte {
	if len(pcm) > maxPCMBytes {
		pcm = pcm[:maxPCMBytes]
	}
	if len(pcm)%2 != 0 {
		pcm = pcm[:len(pcm)-1]
	}
	return pcm
}

// ---- 系统采集（命令行录音工具）----

type recorderTool struct {
	name string
	args func(seconds int) []string
}

// candidateRecorders 按平台给出可尝试的录音工具（按优先级）。
func candidateRecorders() []recorderTool {
	switch runtime.GOOS {
	case "linux":
		return []recorderTool{
			{"pw-record", func(int) []string {
				return []string{"--rate", "8000", "--channels", "1", "--format", "s16", "-"}
			}},
			{"parecord", func(int) []string {
				return []string{"--raw", "--format=s16le", "--rate=8000", "--channels=1"}
			}},
			{"arecord", func(int) []string {
				return []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", "8000", "-c", "1", "-"}
			}},
			{"ffmpeg", func(seconds int) []string {
				return []string{"-hide_banner", "-loglevel", "error",
					"-f", "pulse", "-i", "default",
					"-f", "s16le", "-ac", "1", "-ar", "8000", "-t", fmt.Sprintf("%d", seconds), "pipe:1"}
			}},
		}
	case "darwin":
		return []recorderTool{
			{"ffmpeg", func(seconds int) []string {
				return []string{"-hide_banner", "-loglevel", "error",
					"-f", "avfoundation", "-i", ":0",
					"-f", "s16le", "-ac", "1", "-ar", "8000", "-t", fmt.Sprintf("%d", seconds), "pipe:1"}
			}},
		}
	default:
		return nil
	}
}

// pickRecorder 返回第一个在 PATH 中存在的录音工具。
func pickRecorder() *recorderTool {
	for _, tool := range candidateRecorders() {
		if _, err := lookPath(tool.name); err == nil {
			selected := tool
			return &selected
		}
	}
	return nil
}

// systemCaptureAvailable 报告是否有可用录音工具。
func systemCaptureAvailable() bool { return pickRecorder() != nil }

// recordSystemPCM 用可用录音工具录 seconds 秒 8kHz 单声道 s16le 到内存。
// 读到足够字节后主动结束进程；工具缺失或无输出时返回错误（不含原始命令/凭证）。
func recordSystemPCM(ctx context.Context, seconds int) ([]byte, error) {
	if seconds <= 0 {
		seconds = audioMatchSeconds
	}
	tool := pickRecorder()
	if tool == nil {
		return nil, ErrCaptureUnavailable
	}
	want := seconds * audioMatchSampleRate * 2
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(seconds+4)*time.Second)
	defer cancel()
	cmd := commandCtx(runCtx, tool.name, tool.args(seconds)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, apierr.New(apierr.KindInternal, "无法启动录音进程")
	}
	cmd.Stderr = io.Discard // 绝不把工具原始 stderr 写日志/错误（可能含设备路径）
	if err := cmd.Start(); err != nil {
		return nil, ErrCaptureUnavailable
	}
	buf := make([]byte, 0, want)
	chunk := make([]byte, 32*1024)
	for len(buf) < want {
		n, readErr := stdout.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
		}
		if readErr != nil {
			break
		}
		if runCtx.Err() != nil {
			break
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if len(buf) == 0 {
		return nil, apierr.New(apierr.KindUnsupported, "系统音频采集没有返回数据")
	}
	return normalizePCM(buf), nil
}

// decodeAudioFilePCM 用 MyGo 内置解码器把音频文件解成 8kHz 单声道 s16le。
// 只依赖已注册解码格式（WAV 内核自带；mp3/flac/aac/mp4/vorbis 见文件头空导入）。
func decodeAudioFilePCM(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无法读取音频文件")
	}
	decoder, _, err := mygoaudio.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, apierr.New(apierr.KindUnsupported, "不支持的音频格式")
	}
	channels := decoder.Channels()
	rate := decoder.SampleRate()
	if channels < 1 || rate <= 0 {
		return nil, apierr.New(apierr.KindUnsupported, "音频参数无效")
	}
	mono, err := decodeToMono(decoder, channels)
	if err != nil {
		return nil, err
	}
	resampled := resampleMono(mono, rate, audioMatchSampleRate)
	// 限制在 10 秒（80000 样本 = 160000 字节）以内。
	maxSamples := maxPCMBytes / 2
	if len(resampled) > maxSamples {
		resampled = resampled[:maxSamples]
	}
	return floatToInt16LE(resampled), nil
}

// decodeToMono 解码全部帧并降混为单声道 float32。
func decodeToMono(decoder interface {
	Read([]float32) (int, error)
	Channels() int
}, channels int) ([]float32, error) {
	var mono []float32
	buf := make([]float32, 4096/channels*channels)
	for {
		n, readErr := decoder.Read(buf)
		n -= n % channels
		for i := 0; i < n; i += channels {
			var sum float32
			for c := 0; c < channels; c++ {
				sum += buf[i+c]
			}
			mono = append(mono, sum/float32(channels))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, apierr.New(apierr.KindDecode, "音频解码失败")
		}
		if n == 0 {
			return nil, apierr.New(apierr.KindDecode, "音频解码无进展")
		}
	}
	return mono, nil
}

// resampleMono 线性插值重采样单声道。指纹识别容忍轻微混叠；采集路径本身直接
// 输出 8k，无需重采样，这里只服务「文件识别」回退路径。
func resampleMono(in []float32, fromRate, toRate int) []float32 {
	if len(in) == 0 || fromRate <= 0 || toRate <= 0 || fromRate == toRate {
		return in
	}
	ratio := float64(fromRate) / float64(toRate)
	outLen := int(float64(len(in)) / ratio)
	if outLen <= 0 {
		return nil
	}
	out := make([]float32, outLen)
	for i := 0; i < outLen; i++ {
		pos := float64(i) * ratio
		idx := int(pos)
		frac := pos - float64(idx)
		if idx+1 < len(in) {
			out[i] = float32(float64(in[idx])*(1-frac) + float64(in[idx+1])*frac)
		} else if idx < len(in) {
			out[i] = in[idx]
		}
	}
	return out
}

// floatToInt16LE 把 [-1,1] 的 float32 转成小端 int16 PCM。
func floatToInt16LE(samples []float32) []byte {
	out := make([]byte, len(samples)*2)
	for i, v := range samples {
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		sample := int16(math.Round(float64(v) * 32767))
		binary.LittleEndian.PutUint16(out[i*2:], uint16(sample))
	}
	return out
}
