package lyric

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// DownloadedLyrics 对齐 lyric.rs:25-30 的 DownloadedLyrics。
// 端点独有 DTO，按纪律放在 api/lyric/ 包内，不污染 domain/。
type DownloadedLyrics struct {
	Format   string `json:"format"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

// maxContentBytes 对齐 lyric.rs:44 的 4 * 1024 * 1024。
const maxContentBytes = 4 * 1024 * 1024

// Convert 是纯函数：原始响应字节 → 稳定 DTO。对齐 lyric.rs:31-52；
// 只透传 base64 文档，不解析 KRC/LRC。解码统一走 jsonutil，不写本地 decodeFrom。
func Convert(raw []byte) (*DownloadedLyrics, error) {
	// lyric.rs:32：decode_envelope(bytes, "error_code")——Wire 是扁平信封，
	// status/error_code/contenttype 严格标量，content 宽容文本。
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}

	// lyric.rs:33-37：歌词端点的特例是 status==200（不是 1），且 error_code==0；
	// 失败一律 business(error_code)，文案覆盖为「歌词获取失败」。
	if w.Status != 200 || w.ErrorCode != 0 {
		failure := apierr.Business(w.ErrorCode)
		failure.Message = "歌词获取失败"
		return nil, failure
	}

	// lyric.rs:38-43：contenttype → format，其他值 unsupported。
	var format string
	switch w.ContentType {
	case 0:
		format = "krc"
	case 1:
		format = "lrc"
	case 2:
		format = "text"
	default:
		return nil, apierr.New(apierr.KindUnsupported, "暂不支持此歌词编码")
	}

	// lyric.rs:44-46：UTF-8 字节数超过 4 MiB 拒绝（Go len 同为字节数）。
	if len(w.Content) > maxContentBytes {
		return nil, apierr.ResourceLimit()
	}

	// lyric.rs:47-51：只透传，不解析。
	return &DownloadedLyrics{
		Format:   format,
		Encoding: "base64",
		Content:  w.Content,
	}, nil
}
