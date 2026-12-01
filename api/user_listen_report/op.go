// Package user_listen_report 对应上游 module/user_listen_report.rs：CSCC 听歌事件上报
// （start/end）。握手与上报都走 d.kugou.com（无网关签名），事件体经 zlib+AES-256-CBC 加密、
// 带 md5 签名。会话（cookie/clienttime/serverstr）进程内缓存、有界、30 分钟过期。
//
// 凭证纪律：device/token/userid 只进请求，绝不写日志/错误；错误文本只给固定文案。
package user_listen_report

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserListenReport,
		SnakeName:  "user_listen_report",
		Upstream:   "module/user_listen_report.rs",
		OriginHint: "d.kugou.com /v3/qrydid,/v2/gen,/v2/post (CSCC)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_listen_report 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_listen_report 缺少 CSCC 传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// APPKEY 对齐 user_listen_report.rs:20（CSCC 签名盐，随源码落库的协议常量）。
const appKey = "LnT6xpN3khm36zse0QzvmgTZ3waWdRSA"

// headerZeros 对齐 user_listen_report.rs:206 的 36 个零占位。
const headerZeros = "000000000000000000000000000000000000"

// Event 对齐 user_listen_report.rs:21-26。
type Event string

const (
	EventStart Event = "start"
	EventEnd   Event = "end"
)

// Query 对齐 user_listen_report.rs:27-35（deny_unknown_fields）。
type Query struct {
	Event      Event
	MixSongID  uint64
	DurationMS *uint64
	Completed  bool
}

// Client 需要 CSCC 上报传输（*apiutil.Client 天然满足）。
type Client interface {
	RequestCSCC(ctx context.Context, path, method string, params map[string]string, body []byte) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// Execute 对齐 user_listen_report.rs:215-305。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Acceptance, error) {
	rawUUID := id.UUID
	if rawUUID == "-" || rawUUID == "" {
		rawUUID = id.GUID
	}
	uuid := strings.ReplaceAll(rawUUID, "-", "")
	if id.UserID == 0 || id.Token == "" || len(uuid) != 32 || !isAlnum(uuid) || id.MID == "" ||
		q.MixSongID == 0 || (q.Event == EventEnd && q.DurationMS == nil) {
		return nil, apierr.New(apierr.KindInput, "听歌上报身份或事件不完整")
	}
	if q.Event != EventStart && q.Event != EventEnd {
		return nil, apierr.New(apierr.KindInput, "听歌上报事件无效")
	}
	if id.DeviceName == "" || utf8.RuneCountInString(id.DeviceName) > 128 ||
		hasControlOrAmp(id.DeviceName) || hasControlOrAmp(id.MID) {
		return nil, apierr.New(apierr.KindInput, "听歌上报设备资料无效")
	}

	key := sessionKey(id, uuid)
	sess, ok := listenSessions.get(key)
	if !ok {
		created, apiErr := doSession(ctx, client, id, uuid)
		if apiErr != nil {
			return nil, apiErr
		}
		listenSessions.put(key, created)
		sess = created
	}

	plain, buildErr := eventBody(id, uuid, q)
	if buildErr != nil {
		return nil, buildErr
	}
	cipherKey := md5HexStr(uuid + strconv.FormatUint(sess.data.Clienttime, 10) + sess.seed + sess.data.Serverstr)
	packed, packErr := pack(plain)
	if packErr != nil {
		return nil, apierr.Encoding()
	}
	encrypted, aesErr := apiutil.Aes256Encrypt(packed, []byte(cipherKey), []byte(uuid[:16]))
	if aesErr != nil {
		return nil, apierr.Encoding()
	}
	params := map[string]string{
		"cookie": sess.data.Cookie,
		"length": strconv.Itoa(len(plain)),
		"appid":  "3116",
		"_t":     strconv.FormatInt(time.Now().Unix(), 10),
	}
	joined := joinSortedKV(params)
	sign := md5Hex(append([]byte(joined+appKey), encrypted...))
	params["sign"] = sign

	raw, reqErr := client.RequestCSCC(ctx, "/v2/post", "POST", params, encrypted)
	if reqErr != nil {
		listenSessions.remove(key)
		return nil, asApiError(reqErr)
	}
	acc, apiErr := Convert(raw)
	if apiErr != nil {
		listenSessions.remove(key)
		return nil, apiErr
	}
	return acc, nil
}

// eventBody 对齐 user_listen_report.rs:181-214：header(两行) + zlib(fields)。
func eventBody(id apiutil.Identity, uuid string, q Query) ([]byte, error) {
	song := strconv.FormatUint(q.MixSongID, 10)
	var fields string
	switch q.Event {
	case EventStart:
		fields = "type_id=20431&action=play&fo3=3878,4320,4326,5747,5749,7229,7289,7863&spt=0&sty=手动&mixsongid=" + song + "&source=46&ivar1=1&fo=/专辑播放页"
	case EventEnd:
		dur := uint64(0)
		if q.DurationMS != nil {
			dur = *q.DurationMS
		}
		state := "中断播放"
		if q.Completed {
			state = "完整播放"
		}
		fields = fmt.Sprintf("type_id=4&action=play&fo3=3878,4320,4326,5747,5749,7229,7289,7863&duration=%d&svar3=0&svar2=0&fo=我的音乐/主态/自建歌单/RU&sty=手动&state=%s&mixsongid=%s&source=46&ivar3=0&type=1&fs=1.0&ivar1=1", dur, state, song)
	default:
		return nil, apierr.New(apierr.KindInput, "听歌上报事件无效")
	}
	fields += fmt.Sprintf("&mid=%s&uuid=%s&ss1=1&ss2=1&sys=9&mod=%s&channelid=18&ip=0.0.0.0&net=1&ver=10597&gitversion=7aa8a76&time=%d&userid=%d&ss3=%s",
		id.MID, uuid, id.DeviceName, time.Now().UnixMilli(), id.UserID, md5HexStr(randomHex()))
	packedFields, err := pack([]byte(fields))
	if err != nil {
		return nil, apierr.Encoding()
	}
	header := fmt.Sprintf("4\t1\t%s\t0\t3116\t10597\t18\t9\t%s\t%s\t%s\t0\t%s\r\n%d\t10048\t0\t%d\t1\t%d\t0\t0\r\n",
		uuid, id.DeviceName, uuid, id.MID, headerZeros, len(fields), time.Now().Unix(), id.UserID)
	return append([]byte(header), packedFields...), nil
}

func joinSortedKV(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(params[k])
	}
	return b.String()
}

func isAlnum(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9') {
			return false
		}
	}
	return true
}

func hasControlOrAmp(s string) bool {
	for _, r := range s {
		if r == '&' || (r < 0x20) || r == 0x7f {
			return true
		}
	}
	return false
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
