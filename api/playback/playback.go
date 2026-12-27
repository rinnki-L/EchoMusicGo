// Package playback 实现播放取址链：user_verify → song_auth → tracker URL。
// 逐行对齐 EchoMusicNext crates/echo-api/src/module/ 的
// song_url_auth_merge.rs / user_verify.rs / song_auth.rs / song_url_auth.rs。
package playback

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Client 是 RequestEndpoint 的最小接口，apiutil.Client 天然满足；
// 测试可注入假实现（记录每次请求、返回固定响应）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

type (
	Query          = domain.Query
	Quality        = domain.Quality
	SoundEffect    = domain.SoundEffect
	PlaybackSource = domain.PlaybackSource
)

const (
	QualityStandard   = domain.QualityStandard
	QualityHigher     = domain.QualityHigher
	QualityFlac       = domain.QualityFlac
	QualityHiRes      = domain.QualityHiRes
	QualityViperTape  = domain.QualityViperTape
	QualityViperClear = domain.QualityViperClear
	QualityViperAtmos = domain.QualityViperAtmos
	QualityAutomatic  = domain.QualityAutomatic

	EffectNone          = domain.EffectNone
	EffectPiano         = domain.EffectPiano
	EffectVocal         = domain.EffectVocal
	EffectAccompaniment = domain.EffectAccompaniment
	EffectSubwoofer     = domain.EffectSubwoofer
	EffectAncient       = domain.EffectAncient
	EffectSurnay        = domain.EffectSurnay
	EffectDj            = domain.EffectDj
)

const trackerRouter = "trackercdngz.kugou.com"

// user_verify.rs:24 的真实认证失败码。
const codeAuthenticationFailed int64 = 35005

// Resolve 对齐 song_url_auth_merge.rs:53-71：
// hash 校验 → user auth（可复用）→ song auth → tracker URL；无回退循环。
// ctx 取消会沿 RequestEndpoint 传递到整条链，不留后台请求。
func Resolve(ctx context.Context, client Client, identity apiutil.Identity, query Query) (*PlaybackSource, error) {
	if err := ctx.Err(); err != nil {
		return nil, apierr.New(apierr.KindCancelled, "操作已取消")
	}
	if len(query.Hash) != 32 || !isASCIIHex(query.Hash) {
		return nil, apierr.New(apierr.KindInput, "歌曲 hash 无效")
	}
	if query.OriginPage == "" {
		query.OriginPage = domain.DefaultOriginPage
	}

	var userAuth string
	if query.Authorization != nil && *query.Authorization != "" {
		userAuth = *query.Authorization
	} else {
		authorization, err := userAuthorization(ctx, client, identity)
		if err != nil {
			return nil, err
		}
		userAuth = authorization
	}
	if err := ctx.Err(); err != nil {
		return nil, apierr.New(apierr.KindCancelled, "操作已取消")
	}

	songAuth, err := songAuthorize(ctx, client, identity, query.Hash, query.SongID, userAuth)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, apierr.New(apierr.KindCancelled, "操作已取消")
	}
	return resolveTracker(ctx, client, identity, query, songAuth)
}

func isASCIIHex(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// ---------------- 第 1 步 user_verify ----------------

// userAuthorization 对齐 user_verify.rs:55-74 + 21-54：
// 取 /v1/user_verify，解析出 authorization。
func userAuthorization(ctx context.Context, client Client, identity apiutil.Identity) (string, error) {
	bytes, err := client.RequestEndpoint(ctx, identity, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/user_verify",
		Router: trackerRouter,
		Method: http.MethodGet,
		Params: map[string]string{"module_id": "51"},
	})
	if err != nil {
		return "", err
	}
	auth, err := convertUserVerify(bytes)
	if err != nil {
		return "", err
	}
	return auth, nil
}

// wireEnvelope 对齐 response.rs Envelope<Value>：status/error_code 严格，
// data 缺失/null → nil。
type wireEnvelope struct {
	Status    uint32 `json:"status"`
	ErrorCode int64  `json:"error_code"`
	Data      any    `json:"data"`
}

func decodeEnvelope(bytes []byte) (wireEnvelope, *apierr.ApiError) {
	root, err := jsonutil.Parse(bytes)
	if err != nil {
		return wireEnvelope{}, apierr.Decode()
	}
	var envelope wireEnvelope
	if err := decodeFrom(root, &envelope); err != nil {
		return wireEnvelope{}, apierr.Decode()
	}
	return envelope, nil
}

// convertUserVerify 对齐 user_verify.rs:21-54。
func convertUserVerify(bytes []byte) (string, error) {
	wire, apiErr := decodeEnvelope(bytes)
	if apiErr != nil {
		return "", apiErr
	}
	// status==0 && error_code==35005 是真实认证失败，不是业务错误（user_verify.rs:24-32）。
	if wire.Status == 0 && wire.ErrorCode == codeAuthenticationFailed {
		failure := apierr.Authentication(wire.ErrorCode)
		failure.AtServiceResponse("user_authorization_response", wire.Status, len(bytes))
		return "", failure
	}
	if failure := apierr.Success(wire.Status, wire.ErrorCode); failure != nil {
		failure.Message = "获取歌曲播放授权失败"
		failure.AtServiceResponse("user_authorization_response", wire.Status, len(bytes))
		return "", failure
	}
	obj, ok := wire.Data.(map[string]any)
	if !ok {
		failure := apierr.New(apierr.KindAuthentication, "播放授权无效")
		failure.AtServiceResponse("user_authorization_response", wire.Status, len(bytes))
		return "", failure
	}
	// auth 必须是非空字符串（trim 后非空）；valid 只是报告，不是额外准入闸。
	authValue, ok := obj["auth"].(string)
	if !ok || strings.TrimSpace(authValue) == "" {
		failure := apierr.New(apierr.KindAuthentication, "播放授权无效")
		failure.AtServiceResponse("user_authorization_response", wire.Status, len(bytes))
		return "", failure
	}
	return authValue, nil
}

// ---------------- 第 2 步 song_auth ----------------

type songAuthorization struct {
	Authorization string
	OpensAt       uint64
}

// songAuthorize 对齐 song_auth.rs:42-70：GET /v1/authorization，router=tracker。
func songAuthorize(ctx context.Context, client Client, identity apiutil.Identity, hash string, songID uint64, userAuth string) (songAuthorization, error) {
	bytes, err := client.RequestEndpoint(ctx, identity, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/authorization",
		Router: trackerRouter,
		Method: http.MethodGet,
		Params: map[string]string{
			"authorization":  userAuth,
			"module_id":      "51",
			"album_audio_id": uintStr(songID),
			"clientver":      "11561",
			"hash":           strings.ToLower(hash),
		},
	})
	if err != nil {
		return songAuthorization{}, err
	}
	return convertSongAuth(bytes)
}

// convertSongAuth 对齐 song_auth.rs:21-41。
func convertSongAuth(bytes []byte) (songAuthorization, error) {
	wire, apiErr := decodeEnvelope(bytes)
	if apiErr != nil {
		return songAuthorization{}, apiErr
	}
	if failure := apierr.Success(wire.Status, wire.ErrorCode); failure != nil {
		failure.AtServiceResponse("song_authorization_response", wire.Status, len(bytes))
		return songAuthorization{}, failure
	}
	obj, ok := wire.Data.(map[string]any)
	if !ok {
		failure := apierr.New(apierr.KindAuthentication, "无法取得歌曲授权")
		failure.AtServiceResponse("song_authorization_response", wire.Status, len(bytes))
		return songAuthorization{}, failure
	}
	auth, _ := jsonutil.Text(obj["auth"])
	opensAt, ok := jsonutil.Unsigned(obj["open_time"])
	if !ok {
		failure := apierr.Decode()
		failure.AtServiceResponse("song_authorization_response", wire.Status, len(bytes))
		return songAuthorization{}, failure
	}
	if auth == "" {
		failure := apierr.New(apierr.KindAuthentication, "无法取得歌曲授权")
		failure.AtServiceResponse("song_authorization_response", wire.Status, len(bytes))
		return songAuthorization{}, failure
	}
	return songAuthorization{
		// 对齐 song_auth.rs:38：上游就是 `authorization: data.auth`，与这里
		// 从响应的 data.auth 取值完全一致，不存在占位符，也不存在与上游不一致。
		// （旧注释曾误记为「上游占位符」，实际是终端输出把 data.auth 遮蔽成了
		//   {{SECRET_…}} 形式；依上游 song_auth.rs:38 的 od -c 原始字节修正。）
		Authorization: auth,
		OpensAt:       opensAt,
	}, nil
}

// ---------------- 第 3 步 tracker URL ----------------

// trackerQuality 对齐 song_url_auth.rs:104-126。
func trackerQuality(query Query) string {
	var quality string
	switch query.Quality {
	case QualityStandard:
		quality = "128"
	case QualityHigher:
		quality = "320"
	case QualityFlac:
		quality = "flac"
	case QualityHiRes:
		quality = "high"
	case QualityViperTape:
		quality = "viper_tape"
	case QualityViperClear:
		quality = "viper_clear"
	case QualityViperAtmos:
		quality = "viper_atmos"
	case QualityAutomatic:
		// song_url_auth.js: quality || 128，自动档归一为 128。
		quality = "128"
	default:
		quality = "128"
	}
	switch query.Effect {
	case EffectNone:
		return quality
	case EffectPiano:
		return "magic_piano"
	case EffectVocal, EffectAccompaniment:
		return "magic_acappella"
	case EffectSubwoofer:
		return "magic_subwoofer"
	case EffectAncient:
		return "magic_ancient"
	case EffectSurnay:
		return "magic_surnay"
	case EffectDj:
		return "magic_dj"
	default:
		return quality
	}
}

// resolveTracker 对齐 song_url_auth.rs:127-180：GET /tracker/v5/url，无 router。
func resolveTracker(ctx context.Context, client Client, identity apiutil.Identity, query Query, auth songAuthorization) (*PlaybackSource, error) {
	quality := trackerQuality(query)
	hash := strings.ToLower(query.Hash)
	params := map[string]string{
		"album_id":       uintStr(query.AlbumID),
		"area_code":      "1",
		"module":         "",
		"hash":           hash,
		"need_m":         "0",
		"ssa_flag":       "is_fromtrack",
		"version":        "11430",
		"open_time":      uintStr(auth.OpensAt),
		"ptype":          "0",
		"page_id":        "967177915",
		"auth":           auth.Authorization,
		"mtype":          "0",
		"quality":        quality,
		"album_audio_id": uintStr(query.SongID),
		"behavior":       "play",
		"pid":            "411",
		"module_id":      "51",
		"cmd":            "26",
		"ppage_id":       query.OriginPage,
		"clientver":      "11561",
		"pidversion":     "3001",
		"cdnBackup":      "1",
		"key":            apiutil.TrackerKey(hash, identity.MID, identity.UserID),
	}
	// song_url_auth.rs:163-165：omit_ogg 时才不发 need_ogg=1。
	if !query.OmitOgg {
		params["need_ogg"] = "1"
	}
	bytes, err := client.RequestEndpoint(ctx, identity, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/tracker/v5/url",
		Method: http.MethodGet,
		Params: params,
	})
	if err != nil {
		return nil, err
	}
	source, apiErr := convertTracker(bytes)
	if apiErr != nil {
		// song_url_auth.rs:174-179：错误诊断挂 quality。
		if apiErr.Diagnostics != nil {
			q := quality
			apiErr.Diagnostics.Quality = &q
		}
		return nil, apiErr
	}
	return source, nil
}

// trackerStatus 对齐 song_url_auth.rs:16-22：status 严格，error_code 可选。
type trackerStatus struct {
	Status    uint32 `json:"status"`
	ErrorCode *int64 `json:"error_code"`
}

// wireTracker 对齐 song_url_auth.rs:23-59。
type wireTracker struct {
	Hash             string   `json:"hash"`
	URL              []string `json:"url"`
	BackupURL        []string `json:"backupUrl"`
	FileSize         *uint64  `json:"fileSize"`
	BitRate          *uint64  `json:"bitRate"`
	TimeLength       *uint64  `json:"timeLength"`
	StandardDuration *uint64  `json:"std_hash_time"`
	Extension        string   `json:"extName"`
	FileName         string   `json:"fileName"`
	FileHead         *uint64  `json:"fileHead"`
	Volume           *float64 `json:"volume"`
	VolumePeak       *float64 `json:"volume_peak"`
	VolumeGain       *float64 `json:"volume_gain"`
}

// convertTracker 对齐 song_url_auth.rs:76-101。
func convertTracker(bytes []byte) (*PlaybackSource, *apierr.ApiError) {
	root, err := jsonutil.Parse(bytes)
	if err != nil {
		return nil, apierr.Decode()
	}
	var status trackerStatus
	if err := decodeFrom(root, &status); err != nil {
		return nil, apierr.Decode()
	}
	if status.Status != 1 {
		failure := apierr.New(apierr.KindBusiness, "音乐服务未返回播放地址")
		failure.Code = status.ErrorCode
		failure.AtServiceResponse("tracker_response", status.Status, len(bytes))
		return nil, failure
	}
	data := root
	if obj, ok := root.(map[string]any); ok {
		if inner, present := obj["data"]; present && inner != nil {
			data = inner
		}
	}
	var wire wireTracker
	if err := decodeFrom(data, &wire); err != nil {
		return nil, apierr.Decode()
	}
	var durationMS *uint64
	if wire.TimeLength != nil {
		if value, ok := multiplyChecked(*wire.TimeLength, 1000); ok {
			durationMS = &value
		}
	}
	return &PlaybackSource{
		Hash:               wire.Hash,
		URLs:               wire.URL,
		BackupURLs:         wire.BackupURL,
		FileSizeBytes:      wire.FileSize,
		BitRateBPS:         wire.BitRate,
		DurationMS:         durationMS,
		StandardDurationMS: wire.StandardDuration, // 已是毫秒，不乘
		Extension:          wire.Extension,
		FileName:           wire.FileName,
		FileHead:           wire.FileHead,
		Loudness:           wire.Volume,
		Peak:               wire.VolumePeak,
		Gain:               wire.VolumeGain,
	}, nil
}

func multiplyChecked(value, factor uint64) (uint64, bool) {
	if value != 0 && value > ^uint64(0)/factor {
		return 0, false
	}
	return value * factor, true
}

func uintStr(value uint64) string {
	return strconv.FormatUint(value, 10)
}
