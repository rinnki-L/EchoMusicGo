package user_grade_info

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"probe/apierr"
	"probe/apiutil"
)

// Progress 对齐上游 Progress（user_grade_info.rs:64-69）：上报听歌时长。
type Progress struct {
	BaselineSeconds  uint64
	IncrementSeconds uint64
}

// Client 需要 request_grade 式传输（cloud + clear_defaults）。
// 上游 request_grade = send_endpoint(identity, endpoint, true, true)。
type Client interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// nowSeconds 是可替换的秒级时钟（对齐 request::unix_seconds）。
var nowSeconds = func() uint64 { return uint64(time.Now().Unix()) }

// thash 对齐 user_grade_info.rs:131-135：4 字节真随机取低 28 位，7 位小写 hex。
func thash() (string, error) {
	var entropy [4]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", apierr.New(apierr.KindInternal, "无法生成协议随机数")
	}
	value := uint32(entropy[0])<<24 | uint32(entropy[1])<<16 | uint32(entropy[2])<<8 | uint32(entropy[3])
	return fmt.Sprintf("%07x", value&0x0fff_ffff), nil
}

// Send 对齐 user_grade_info.rs:93-160 的 execute_mode 共享传输段。
// portraitPlain 由调用方构造（查询 = clienttime/userid；上报 = token/md5），
// progress 非 nil 时带 d_sec/diff_sec/y_type/m_type 四个上报字段。
func Send(ctx context.Context, client Client, id apiutil.Identity, userID uint64, portraitPlain []byte, progress *Progress, now uint64) ([]byte, error) {
	p, err := apiutil.UserPortrait(portraitPlain)
	if err != nil {
		return nil, err
	}
	key := apiutil.GradeKey(now)
	body := map[string]any{
		"mid":        id.MID,
		"type":       1,
		"uuid":       id.UUID,
		"userid":     userID,
		"p":          p,
		"appid":      "3116",
		"clientver":  "10597",
		"clienttime": now,
		"key":        key,
	}
	if progress != nil {
		body["d_sec"] = progress.BaselineSeconds
		body["diff_sec"] = progress.IncrementSeconds
		body["y_type"] = 0
		body["m_type"] = 0
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Encoding()
	}
	nonce, err := thash()
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/get_grade_info",
		Router: "userinfo.user.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{"dfid": id.DFID},
		Body:   encoded,
		Headers: map[string]string{
			"Content-Type": "text/plain; charset=ISO-8859-1",
			"User-Agent":   "Android15-1070-10597-201-0-get_user_grade_info-wifi",
			"KG-Rec":       "1",
			"KG-RC":        "1",
			"KG-THash":     nonce,
		},
	}
	return client.RequestEndpointMode(ctx, id, ep, apiutil.ModeDiscovery)
}
