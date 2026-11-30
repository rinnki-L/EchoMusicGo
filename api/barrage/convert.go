package barrage

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"

	"probe/api/comment"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 对齐 util/comment.rs:343-373（弹幕复用评论 Page 结构）。
func Convert(raw []byte) (*Page, error) { return comment.Convert(raw) }

// ConvertAck 对齐 util/comment_write.rs:37-65：只确认"已受理"，
// 平台审核结果不推断，也绝不合成 created ID。
func ConvertAck(raw []byte) (*Acknowledgement, error) {
	var wire struct {
		Status  *uint32 `json:"status"`
		ErrCode *int64  `json:"err_code"`
		Message string  `json:"message"`
		Msg     string  `json:"msg"`
	}
	if err := jsonutil.Decode(raw, &wire); err != nil {
		return nil, apierr.Decode()
	}
	if wire.Status == nil || *wire.Status != 1 || (wire.ErrCode != nil && *wire.ErrCode != 0) {
		code := int64(0)
		if wire.ErrCode != nil {
			code = *wire.ErrCode
		}
		failure := apierr.Business(code)
		if wire.Message != "" {
			failure.Message = wire.Message
		} else if wire.Msg != "" {
			failure.Message = wire.Msg
		}
		return nil, failure
	}
	return &Acknowledgement{Accepted: true}, nil
}

// submitBody 对齐 util/comment_write.rs:72-82 的 mode=0 body：
// {"data":{"content":...,"images":[]}}（album_audio_id 缺省不出现）。
func submitBody(content string) ([]byte, error) {
	type data struct {
		Content      string  `json:"content"`
		AlbumAudioID *uint64 `json:"album_audio_id,omitempty"`
		Images       []any   `json:"images"`
	}
	type payload struct {
		Data data `json:"data"`
	}
	encoded, err := json.Marshal(payload{Data: data{Content: content, Images: []any{}}})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return encoded, nil
}

// timestampSecret 对齐 util/comment_write.rs:66-71 的 `3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440`
// 占位符（与 apiutil.TimestampKey 同一协议常量）。原样保留，不猜、不展开。
const timestampSecret = "3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440"

// proof 对齐 util/comment_write.rs:66-71：md5(secret + time + mid + body原文)。
// 注意此公式与 apiutil.TimestampKey 不同，不能互替。
func proof(unix, mid, body string) string {
	digest := md5.Sum([]byte(timestampSecret + unix + mid + body))
	return hex.EncodeToString(digest[:])
}
