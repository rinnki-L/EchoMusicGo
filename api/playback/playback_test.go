package playback

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

// fakeClient 按 path 返回预置响应，并记录每次请求。
type fakeClient struct {
	endpoints []apiutil.Endpoint
	byPath    map[string][]byte
	errs      map[string]error
	// fallback 在 path 未命中 byPath 时使用。
	fallback []byte
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	if err, ok := f.errs[ep.Path]; ok {
		return nil, err
	}
	if raw, ok := f.byPath[ep.Path]; ok {
		return raw, nil
	}
	return f.fallback, nil
}

const (
	fixtureHash  = "0A1B2C3D4E5F60718293A4B5C6D7E8F9"
	userVerifyOK = `{"status":1,"error_code":0,"data":{"auth":"USER-AUTH","valid":1}}`
	songAuthOK   = `{"status":1,"error_code":0,"data":{"auth":"SONG-AUTH","open_time":1700000000}}`
	trackerOK    = `{"status":1,"error_code":0,"data":{"hash":"h","url":["https://cdn.example/1.mp3"],"backupUrl":["https://backup.example/1.mp3"],"fileSize":100,"bitRate":320,"timeLength":269,"extName":"mp3","fileName":"晴天.mp3","fileHead":1,"volume":-6.5,"volume_peak":0.9,"volume_gain":1.2}}`
)

func fullClient() *fakeClient {
	return &fakeClient{byPath: map[string][]byte{
		"/v1/user_verify":   []byte(userVerifyOK),
		"/v1/authorization": []byte(songAuthOK),
		"/tracker/v5/url":   []byte(trackerOK),
	}}
}

func TestResolveThreeStageChain(t *testing.T) {
	c := fullClient()
	id := apiutil.Identity{UserID: 42, Token: "T", MID: "mid-1", DFID: "dfid-1"}
	source, err := Resolve(context.Background(), c, id, Query{Hash: fixtureHash, SongID: 32100650, AlbumID: 1234})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("请求次数=%d，期望 user_verify → song_auth → tracker 三次", len(c.endpoints))
	}
	// 1) user_verify：gateway + tracker router，只带 module_id。
	verify := c.endpoints[0]
	if verify.Origin != apiutil.OriginGateway || verify.Path != "/v1/user_verify" || verify.Router != trackerRouter {
		t.Fatalf("user_verify endpoint=%+v", verify)
	}
	if verify.Params["module_id"] != "51" || len(verify.Params) != 1 {
		t.Fatalf("user_verify params=%v", verify.Params)
	}
	// 2) song_auth：hash 小写，album_audio_id = song_id。
	auth := c.endpoints[1]
	if auth.Path != "/v1/authorization" || auth.Router != trackerRouter {
		t.Fatalf("song_auth endpoint=%+v", auth)
	}
	wantAuth := map[string]string{
		"authorization":  "USER-AUTH",
		"module_id":      "51",
		"album_audio_id": "32100650",
		"clientver":      "11561",
		"hash":           strings.ToLower(fixtureHash),
	}
	if len(auth.Params) != len(wantAuth) {
		t.Fatalf("song_auth params=%v", auth.Params)
	}
	for key, value := range wantAuth {
		if auth.Params[key] != value {
			t.Errorf("song_auth 参数 %s=%q want %q", key, auth.Params[key], value)
		}
	}
	// 3) tracker：无 router，auth/open_time 来自 song_auth，key 由 tracker salt 生成。
	tracker := c.endpoints[2]
	if tracker.Path != "/tracker/v5/url" || tracker.Router != "" {
		t.Fatalf("tracker endpoint=%+v", tracker)
	}
	wantTracker := map[string]string{
		"album_id":       "1234",
		"area_code":      "1",
		"module":         "",
		"hash":           strings.ToLower(fixtureHash),
		"need_m":         "0",
		"ssa_flag":       "is_fromtrack",
		"version":        "11430",
		"open_time":      "1700000000",
		"ptype":          "0",
		"need_ogg":       "1",
		"page_id":        "967177915",
		"auth":           "SONG-AUTH",
		"mtype":          "0",
		"quality":        "128",
		"album_audio_id": "32100650",
		"behavior":       "play",
		"pid":            "411",
		"module_id":      "51",
		"cmd":            "26",
		"ppage_id":       domain.DefaultOriginPage,
		"clientver":      "11561",
		"pidversion":     "3001",
		"cdnBackup":      "1",
		"key":            apiutil.TrackerKey(strings.ToLower(fixtureHash), "mid-1", 42),
	}
	if len(tracker.Params) != len(wantTracker) {
		t.Fatalf("tracker params=%v", tracker.Params)
	}
	for key, value := range wantTracker {
		if tracker.Params[key] != value {
			t.Errorf("tracker 参数 %s=%q want %q", key, tracker.Params[key], value)
		}
	}
	// DTO 字段映射。
	if source.Hash != "h" || len(source.URLs) != 1 || len(source.BackupURLs) != 1 {
		t.Fatalf("source=%+v", source)
	}
	if source.DurationMS == nil || *source.DurationMS != 269000 {
		t.Fatalf("duration_ms=%v（秒→毫秒）", source.DurationMS)
	}
	if source.StandardDurationMS != nil {
		t.Fatalf("std_hash_time 缺失应为 nil: %v", source.StandardDurationMS)
	}
	if source.Loudness == nil || *source.Loudness != -6.5 || source.Peak == nil || *source.Peak != 0.9 || source.Gain == nil || *source.Gain != 1.2 {
		t.Fatalf("响度字段=%+v", source)
	}
	if source.Extension != "mp3" || source.FileName != "晴天.mp3" {
		t.Fatalf("文件字段=%+v", source)
	}
}

func TestResolveReusesProvidedAuthorization(t *testing.T) {
	// Query.Authorization 非空时跳过 user_verify（song_url_auth_merge.rs:62-68）。
	c := fullClient()
	auth := "PRESET-AUTH"
	if _, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{
		Hash: fixtureHash, Authorization: &auth,
	}); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("请求次数=%d，应跳过 user_verify", len(c.endpoints))
	}
	if c.endpoints[0].Path != "/v1/authorization" {
		t.Fatalf("首个请求=%q", c.endpoints[0].Path)
	}
	if c.endpoints[0].Params["authorization"] != auth {
		t.Fatalf("预置 authorization 未使用: %v", c.endpoints[0].Params)
	}
}

func TestResolveEmptyAuthorizationFallsBackToUserVerify(t *testing.T) {
	// Some(value) 但空串 → 仍走 user_verify（上游 `Some(value) if !value.is_empty()`）。
	c := fullClient()
	empty := ""
	if _, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{
		Hash: fixtureHash, Authorization: &empty,
	}); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 3 || c.endpoints[0].Path != "/v1/user_verify" {
		t.Fatalf("endpoints=%d first=%q", len(c.endpoints), c.endpoints[0].Path)
	}
}

func TestResolveHashValidation(t *testing.T) {
	cases := []struct {
		name string
		hash string
	}{
		{"空", ""},
		{"太短", "abc"},
		{"太长", fixtureHash + "0"},
		{"非 hex", "ZZ1B2C3D4E5F60718293A4B5C6D7E8F9"},
		{"含分隔符", "0A1B2C3D-4E5F-6071-8293-A4B5C6D7E8F9"},
	}
	for _, c := range cases {
		client := fullClient()
		_, err := Resolve(context.Background(), client, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{Hash: c.hash})
		if err == nil {
			t.Fatalf("%s: 期望 input 错误", c.name)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%s: err=%v，期望 input", c.name, err)
		}
		if len(client.endpoints) != 0 {
			t.Fatalf("%s: hash 校验失败不应发请求", c.name)
		}
	}
}

func TestResolveAcceptsUppercaseHash(t *testing.T) {
	c := fullClient()
	if _, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{
		Hash: strings.ToUpper(fixtureHash),
	}); err != nil {
		t.Fatal(err)
	}
	if c.endpoints[0].Path != "/v1/user_verify" {
		t.Fatalf("first=%q", c.endpoints[0].Path)
	}
}

func TestResolveCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := fullClient()
	_, err := Resolve(ctx, c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{Hash: fixtureHash})
	if err == nil {
		t.Fatal("已取消 ctx 应失败")
	}
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindCancelled {
		t.Fatalf("err=%v，期望 cancelled", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("取消后不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestResolveStopsWhenUserVerifyFails(t *testing.T) {
	boom := apierr.Transport(apierr.ClassConnect, "连接失败")
	c := &fakeClient{errs: map[string]error{"/v1/user_verify": boom}}
	_, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{Hash: fixtureHash})
	if err != boom {
		t.Fatalf("user_verify 失败应原样返回，得到 %v", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("失败后不应继续，实际请求 %d 次", len(c.endpoints))
	}
}

func TestResolveStopsWhenSongAuthFails(t *testing.T) {
	c := fullClient()
	c.byPath["/v1/authorization"] = []byte(`{"status":0,"error_code":20018,"data":null}`)
	_, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{Hash: fixtureHash})
	if err == nil {
		t.Fatal("song_auth 失败应中止")
	}
	apiErr := err.(*apierr.ApiError)
	if apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20018 {
		t.Fatalf("err=%+v", apiErr)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("tracker 不应被请求，实际 %d 次", len(c.endpoints))
	}
	if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != "song_authorization_response" {
		t.Fatalf("诊断=%+v", apiErr.Diagnostics)
	}
}

func TestResolveTrackerFailureCarriesQuality(t *testing.T) {
	c := fullClient()
	c.byPath["/tracker/v5/url"] = []byte(`{"status":0,"error_code":35002,"url":["https://cdn.example/secret.mp3?signature=deadbeef"]}`)
	_, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{
		Hash: fixtureHash, Quality: QualityFlac,
	})
	if err == nil {
		t.Fatal("tracker 失败应中止")
	}
	apiErr := err.(*apierr.ApiError)
	if apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 35002 {
		t.Fatalf("err=%+v", apiErr)
	}
	if apiErr.Diagnostics == nil || apiErr.Diagnostics.Quality == nil || *apiErr.Diagnostics.Quality != "flac" {
		t.Fatalf("诊断应挂 quality=flac: %+v", apiErr.Diagnostics)
	}
	// 硬约束：即使响应体含 URL/签名，错误文本也不得带出。
	text := err.Error()
	for _, bad := range []string{"https://", "cdn.example", "signature", "deadbeef"} {
		if strings.Contains(text, bad) {
			t.Fatalf("错误文本泄露 %q: %s", bad, text)
		}
	}
}

func TestConvertUserVerifyBranches(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantAuth string
		wantKind string
		wantCode *int64
		phase    string
	}{
		{
			name: "成功", raw: `{"status":1,"error_code":0,"data":{"auth":"A","valid":1}}`,
			wantAuth: "A",
		},
		{
			name: "valid=0 仍通过", raw: `{"status":1,"error_code":0,"data":{"auth":"A","valid":0}}`,
			wantAuth: "A",
		},
		{
			name: "auth 前后空白但非空", raw: `{"status":1,"error_code":0,"data":{"auth":"  A  "}}`,
			wantAuth: "  A  ",
		},
		{
			name: "35005 认证失败", raw: `{"status":0,"error_code":35005,"data":"错误字符串"}`,
			wantKind: apierr.KindAuthentication, wantCode: i64(35005), phase: "user_authorization_response",
		},
		{
			name: "其它业务码", raw: `{"status":0,"error_code":35002,"data":{}}`,
			wantKind: apierr.KindBusiness, wantCode: i64(35002), phase: "user_authorization_response",
		},
		{
			name: "auth 空白", raw: `{"status":1,"error_code":0,"data":{"auth":"   "}}`,
			wantKind: apierr.KindAuthentication, phase: "user_authorization_response",
		},
		{
			name: "auth 非字符串", raw: `{"status":1,"error_code":0,"data":{"auth":123}}`,
			wantKind: apierr.KindAuthentication, phase: "user_authorization_response",
		},
		// 差异：上游先 `from_value::<Data>(wire.data)`，data 非对象/缺失时
		// 直接 decode 失败（user_verify.rs:38-39）；当前实现把它们归成
		// authentication「播放授权无效」。钉住现状，已写入任务报告。
		{
			name: "data 非对象（当前归 authentication）", raw: `{"status":1,"error_code":0,"data":"str"}`,
			wantKind: apierr.KindAuthentication, phase: "user_authorization_response",
		},
		{
			name: "data 缺失（当前归 authentication）", raw: `{"status":1,"error_code":0}`,
			wantKind: apierr.KindAuthentication, phase: "user_authorization_response",
		},
	}
	for _, c := range cases {
		auth, err := convertUserVerify([]byte(c.raw))
		if c.wantAuth != "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
				continue
			}
			if auth != c.wantAuth {
				t.Errorf("%s: auth=%q want %q", c.name, auth, c.wantAuth)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: 期望失败", c.name)
			continue
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok {
			t.Errorf("%s: 错误类型=%T", c.name, err)
			continue
		}
		if apiErr.Kind != c.wantKind {
			t.Errorf("%s: kind=%q want %q", c.name, apiErr.Kind, c.wantKind)
		}
		if c.wantCode != nil && (apiErr.Code == nil || *apiErr.Code != *c.wantCode) {
			t.Errorf("%s: code=%v want %d", c.name, apiErr.Code, *c.wantCode)
		}
		if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != c.phase {
			t.Errorf("%s: diagnostics=%+v", c.name, apiErr.Diagnostics)
		}
	}
}

func TestConvertUserVerifyMalformed(t *testing.T) {
	for _, raw := range []string{``, `not json`, `[]`, `{"status":"x","error_code":0}`} {
		_, err := convertUserVerify([]byte(raw))
		if err == nil {
			t.Fatalf("raw=%q 期望失败", raw)
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("raw=%q err=%v，期望 decode", raw, err)
		}
	}
}

func TestConvertSongAuthBranches(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantAuth string
		wantOpen uint64
		wantKind string
	}{
		{
			name: "成功", raw: `{"status":1,"error_code":0,"data":{"auth":"SA","open_time":123}}`,
			wantAuth: "SA", wantOpen: 123,
		},
		{
			name: "open_time 字符串", raw: `{"status":1,"error_code":0,"data":{"auth":"SA","open_time":"456"}}`,
			wantAuth: "SA", wantOpen: 456,
		},
		{
			name: "业务失败", raw: `{"status":0,"error_code":20018,"data":null}`,
			wantKind: apierr.KindBusiness,
		},
		{
			name: "auth 空", raw: `{"status":1,"error_code":0,"data":{"auth":"","open_time":1}}`,
			wantKind: apierr.KindAuthentication,
		},
		// 差异：上游 data 缺失时 from_value::<Data>(Null) → decode；
		// 当前实现归成 authentication「无法取得歌曲授权」。已报差异。
		{
			name: "data 缺失（当前归 authentication）", raw: `{"status":1,"error_code":0}`,
			wantKind: apierr.KindAuthentication,
		},
		{
			name: "open_time 缺失", raw: `{"status":1,"error_code":0,"data":{"auth":"SA"}}`,
			wantKind: apierr.KindDecode,
		},
	}
	for _, c := range cases {
		got, err := convertSongAuth([]byte(c.raw))
		if c.wantKind != "" {
			if err == nil {
				t.Errorf("%s: 期望失败", c.name)
				continue
			}
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != c.wantKind {
				t.Errorf("%s: err=%v want kind %q", c.name, err, c.wantKind)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got.Authorization != c.wantAuth || got.OpensAt != c.wantOpen {
			t.Errorf("%s: got=%+v", c.name, got)
		}
	}
}

func TestTrackerQualityMatrix(t *testing.T) {
	cases := []struct {
		quality Quality
		effect  SoundEffect
		want    string
	}{
		{QualityStandard, EffectNone, "128"},
		{QualityHigher, EffectNone, "320"},
		{QualityFlac, EffectNone, "flac"},
		{QualityHiRes, EffectNone, "high"},
		{QualityViperTape, EffectNone, "viper_tape"},
		{QualityViperClear, EffectNone, "viper_clear"},
		{QualityViperAtmos, EffectNone, "viper_atmos"},
		{QualityAutomatic, EffectNone, "128"}, // 原始 hash 回退归一为 128
		{Quality(99), EffectNone, "128"},      // 未知质量回退 128
		{QualityHigher, EffectPiano, "magic_piano"},
		{QualityHigher, EffectVocal, "magic_acappella"},
		{QualityHigher, EffectAccompaniment, "magic_acappella"},
		{QualityHigher, EffectSubwoofer, "magic_subwoofer"},
		{QualityHigher, EffectAncient, "magic_ancient"},
		{QualityHigher, EffectSurnay, "magic_surnay"},
		{QualityHigher, EffectDj, "magic_dj"},
		{QualityHigher, SoundEffect(99), "320"}, // 未知音效回退质量
	}
	for _, c := range cases {
		if got := trackerQuality(Query{Quality: c.quality, Effect: c.effect}); got != c.want {
			t.Errorf("quality=%v effect=%v: got=%q want %q", c.quality, c.effect, got, c.want)
		}
	}
}

func TestConvertTrackerURLListShapes(t *testing.T) {
	cases := []struct {
		name     string
		data     string
		wantURLs int
		wantBack int
		// nilSlice 记录当前实现与上游的差异：上游 `#[serde(default)] Vec`
		// 对缺失键给空 Vec，当前 Go 实现保持 nil slice（长度同为 0，
		// 序列化时一个是 [] 一个是 null）。差异已写入任务报告，未改生产代码。
		nilSlice bool
	}{
		{"单条", `{"url":["https://a/1.mp3"],"backupUrl":["https://b/1.mp3"]}`, 1, 1, false},
		{"多条", `{"url":["https://a/1.mp3","https://a/2.mp3"],"backupUrl":["https://b/1.mp3","https://b/2.mp3"]}`, 2, 2, false},
		{"空数组", `{"url":[],"backupUrl":[]}`, 0, 0, false},
		{"null", `{"url":null,"backupUrl":null}`, 0, 0, false},
		{"缺失", `{}`, 0, 0, true},
		{"空对象形式", `{"url":{},"backupUrl":{}}`, 0, 0, false},
	}
	for _, c := range cases {
		raw := []byte(`{"status":1,"error_code":0,"data":` + c.data + `}`)
		source, err := convertTracker(raw)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(source.URLs) != c.wantURLs || len(source.BackupURLs) != c.wantBack {
			t.Errorf("%s: urls=%d backups=%d", c.name, len(source.URLs), len(source.BackupURLs))
		}
		if c.nilSlice {
			if source.URLs != nil || source.BackupURLs != nil {
				t.Errorf("%s: 当前实现对缺失键保持 nil（差异记录），实际 %v/%v",
					c.name, source.URLs, source.BackupURLs)
			}
			continue
		}
		if source.URLs == nil || source.BackupURLs == nil {
			t.Errorf("%s: 列表应为空 slice 而非 nil", c.name)
		}
	}
}

// 差异：上游 song_url_auth.rs:85 直接 `request::decode::<Wire>(bytes)`，
// 字段必须在根；当前实现发现非空 `data` 会改从 data 里读，比上游宽松。
// 钉住现状，差异已写入任务报告。
func TestConvertTrackerUnwrapsDataDocumentsDeviation(t *testing.T) {
	source, err := convertTracker([]byte(`{"status":1,"error_code":0,"data":{"hash":"H","url":["u"],"timeLength":10,"std_hash_time":10000,"bitRate":128}}`))
	if err != nil {
		t.Fatalf("当前实现会解包 data，不应报错: %v", err)
	}
	if source.Hash != "H" || len(source.URLs) != 1 || source.URLs[0] != "u" {
		t.Fatalf("source=%+v", source)
	}
	if source.DurationMS == nil || *source.DurationMS != 10000 {
		t.Fatalf("duration_ms=%v", source.DurationMS)
	}
	// std_hash_time 已是毫秒，不乘 1000（song_url_auth.rs:60-75）。
	if source.StandardDurationMS == nil || *source.StandardDurationMS != 10000 {
		t.Fatalf("standard_duration_ms=%v", source.StandardDurationMS)
	}
}

func TestConvertTrackerFlatResponse(t *testing.T) {
	// 无 data 包裹时直接从根读取（当前实现回退 root）。
	source, err := convertTracker([]byte(`{"status":1,"url":["u"],"timeLength":5}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(source.URLs) != 1 || source.URLs[0] != "u" {
		t.Fatalf("source=%+v", source)
	}
}

func TestConvertTrackerStatusErrors(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantKind string
		wantCode *int64
	}{
		{"status=0 带码", `{"status":0,"error_code":35002,"data":{}}`, apierr.KindBusiness, i64(35002)},
		{"status=0 无码", `{"status":0,"data":{}}`, apierr.KindBusiness, nil},
		{"status=2", `{"status":2,"error_code":1,"data":{}}`, apierr.KindBusiness, i64(1)},
		{"status 缺失", `{"data":{}}`, apierr.KindBusiness, nil},
	}
	for _, c := range cases {
		_, err := convertTracker([]byte(c.raw))
		if err == nil {
			t.Fatalf("%s: 期望失败", c.name)
		}
		apiErr := err
		if apiErr.Kind != c.wantKind {
			t.Errorf("%s: kind=%q", c.name, apiErr.Kind)
		}
		switch {
		case c.wantCode == nil && apiErr.Code != nil:
			t.Errorf("%s: 不应带 code，得到 %d", c.name, *apiErr.Code)
		case c.wantCode != nil && (apiErr.Code == nil || *apiErr.Code != *c.wantCode):
			t.Errorf("%s: code=%v want %d", c.name, apiErr.Code, *c.wantCode)
		}
		if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != "tracker_response" {
			t.Errorf("%s: diagnostics=%+v", c.name, apiErr.Diagnostics)
		}
	}
}

// 同 search：上游 Envelope/Status 的 status 走 scalar 且无 default，缺键即
// decode 失败；当前 Go 版普通结构体缺键保持 0，落到 business。已报差异。
func TestConvertTrackerMissingStatusDocumentsDeviation(t *testing.T) {
	_, err := convertTracker([]byte(`{"url":["u"]}`))
	if err == nil {
		t.Fatal("缺 status 应失败")
	}
	if err.Kind != apierr.KindBusiness {
		t.Fatalf("当前实现缺 status → business，得到 %q（上游应为 decode）", err.Kind)
	}
}

func TestConvertTrackerMalformed(t *testing.T) {
	for _, raw := range []string{``, `not json`, `[]`, `{"status":"x"}`} {
		_, err := convertTracker([]byte(raw))
		if err == nil {
			t.Fatalf("raw=%q 期望失败", raw)
		}
		if err.Kind != apierr.KindDecode {
			t.Fatalf("raw=%q err=%v，期望 decode", raw, err)
		}
	}
}

func TestConvertTrackerDurationOverflow(t *testing.T) {
	source, err := convertTracker([]byte(`{"status":1,"timeLength":18446744073709552}`))
	if err != nil {
		t.Fatal(err)
	}
	if source.DurationMS != nil {
		t.Fatalf("溢出应得到 nil，得到 %d", *source.DurationMS)
	}
}

func TestResolveOriginPageDefault(t *testing.T) {
	c := fullClient()
	if _, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{Hash: fixtureHash}); err != nil {
		t.Fatal(err)
	}
	tracker := c.endpoints[2]
	if tracker.Params["ppage_id"] != domain.DefaultOriginPage {
		t.Fatalf("默认 origin_page=%q", tracker.Params["ppage_id"])
	}
	// 显式值不被默认覆盖。
	c = fullClient()
	if _, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{
		Hash: fixtureHash, OriginPage: "1,2,3",
	}); err != nil {
		t.Fatal(err)
	}
	if got := c.endpoints[2].Params["ppage_id"]; got != "1,2,3" {
		t.Fatalf("显式 origin_page 被改写为 %q", got)
	}
}

func TestResolveResultEncodesAsDomainShape(t *testing.T) {
	// Resolve 返回 DTO；注册表 Handler 直接把它交给调用方序列化，
	// 这里锁住 PlaybackSource 的 JSON 形状（urls/backup_urls/duration_ms）。
	c := fullClient()
	source, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"}, Query{Hash: fixtureHash})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("序列化结果不是 JSON: %s", raw)
	}
	for _, key := range []string{"hash", "urls", "backup_urls", "duration_ms", "extension"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("缺键 %s: %s", key, raw)
		}
	}
	if decoded["duration_ms"] != float64(269000) {
		t.Errorf("duration_ms=%v", decoded["duration_ms"])
	}
}

func i64(v int64) *int64 { return &v }
