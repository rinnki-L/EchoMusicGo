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

// 假 client：按顺序返回响应，记录每次调用。
type fakeClient struct {
	responses [][]byte
	errs      []error
	calls     []call
	idx       int
}

type call struct {
	id   apiutil.Identity
	ep   apiutil.Endpoint
	ctxE error
}

func (f *fakeClient) RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c := call{id: id, ep: ep, ctxE: ctx.Err()}
	i := f.idx
	f.idx++
	f.calls = append(f.calls, c)
	if i < len(f.errs) && f.errs[i] != nil {
		return nil, f.errs[i]
	}
	if i < len(f.responses) {
		return f.responses[i], nil
	}
	return nil, nil
}

func identity() apiutil.Identity {
	return apiutil.Identity{UserID: 123, Token: "token", MID: "fixture-device", DFID: "dfid"}
}

const validHash = "105A2705BEEE36A8BED029A8E1A6311D"

func baseQuery() Query {
	return Query{
		Hash: validHash, AlbumID: 960399, SongID: 32042818,
		Quality: QualityFlac, OriginPage: "356753938",
	}
}

func userVerifyOK() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"valid":1,"auth":"fixture-user-auth"}}`)
}

func songAuthOK() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"auth":"fixture-song-auth","open_time":1700000000}}`)
}

func trackerOK() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{
		"hash":"105a2705beee36a8bed029a8e1a6311d",
		"url":["https://a/1","https://a/2"],"backupUrl":["https://b/1"],
		"fileSize":3091245,"bitRate":0,"timeLength":271,
		"std_hash_time":271151,"extName":"mp3","fileName":"song.mp3","fileHead":0,
		"volume":-7.5,"volume_peak":0.1,"volume_gain":2.2}}`)
}

// hash 校验（长度/非 hex）。
func TestResolveHashValidation(t *testing.T) {
	for _, hash := range []string{
		"", "abc", strings.Repeat("g", 32), validHash + "0",
		"105A2705BEEE36A8BED029A8E1A6311G", // 非 hex 字符
	} {
		fake := &fakeClient{responses: [][]byte{userVerifyOK(), songAuthOK(), trackerOK()}}
		_, err := Resolve(context.Background(), fake, identity(), Query{Hash: hash})
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindInput || apiErr.Message != "歌曲 hash 无效" {
			t.Fatalf("hash=%q: got %T %v", hash, err, err)
		}
		if fake.idx != 0 {
			t.Fatal("must not send request on invalid hash")
		}
	}
}

// 三步调用顺序 + 每步参数/header 逐字段断言。
func TestResolveChainAndEndpointAssembly(t *testing.T) {
	q := baseQuery()
	fake := &fakeClient{responses: [][]byte{userVerifyOK(), songAuthOK(), trackerOK()}}
	source, err := Resolve(context.Background(), fake, identity(), q)
	if err != nil {
		t.Fatal(err)
	}
	if fake.idx != 3 {
		t.Fatalf("calls = %d, want 3", fake.idx)
	}
	if source.DurationMS == nil || *source.DurationMS != 271000 {
		t.Fatalf("duration_ms = %v", source.DurationMS)
	}
	if source.StandardDurationMS == nil || *source.StandardDurationMS != 271151 {
		t.Fatalf("standard_duration_ms = %v", source.StandardDurationMS)
	}
	if source.BitRateBPS == nil || *source.BitRateBPS != 0 {
		t.Fatalf("bit_rate_bps = %v", source.BitRateBPS)
	}
	if source.FileSizeBytes == nil || *source.FileSizeBytes != 3091245 {
		t.Fatalf("file_size_bytes = %v", source.FileSizeBytes)
	}
	if len(source.URLs) != 2 || len(source.BackupURLs) != 1 {
		t.Fatalf("urls = %v backup = %v", source.URLs, source.BackupURLs)
	}
	if source.Loudness == nil || *source.Loudness != -7.5 {
		t.Fatalf("loudness = %v", source.Loudness)
	}
	if source.Peak == nil || *source.Peak != 0.1 || source.Gain == nil || *source.Gain != 2.2 {
		t.Fatalf("peak/gain = %v/%v", source.Peak, source.Gain)
	}

	// 第 1 步：/v1/user_verify，router=tracker，module_id=51
	first := fake.calls[0]
	if first.ep.Origin != apiutil.OriginGateway || first.ep.Path != "/v1/user_verify" ||
		first.ep.Router != trackerRouter || first.ep.Method != httpGet {
		t.Fatalf("step1 endpoint = %+v", first.ep)
	}
	assertParams(t, first.ep, map[string]string{"module_id": "51"}, false)

	// 第 2 步：/v1/authorization，router=tracker，全部参数逐字段
	second := fake.calls[1]
	if second.ep.Path != "/v1/authorization" || second.ep.Router != trackerRouter || second.ep.Method != httpGet {
		t.Fatalf("step2 endpoint = %+v", second.ep)
	}
	assertParams(t, second.ep, map[string]string{
		"authorization":  "fixture-user-auth",
		"module_id":      "51",
		"album_audio_id": "32042818",
		"clientver":      "11561",
		"hash":           strings.ToLower(validHash),
	}, false)

	// 第 3 步：/tracker/v5/url，无 router，全部参数逐字段
	third := fake.calls[2]
	if third.ep.Path != "/tracker/v5/url" || third.ep.Router != "" || third.ep.Method != httpGet {
		t.Fatalf("step3 endpoint = %+v", third.ep)
	}
	want := map[string]string{
		"album_id": "960399", "area_code": "1", "module": "",
		"hash": strings.ToLower(validHash), "need_m": "0",
		"ssa_flag": "is_fromtrack", "version": "11430",
		"open_time": "1700000000", "ptype": "0", "need_ogg": "1",
		"page_id": "967177915", "auth": "fixture-song-auth", "mtype": "0",
		"quality": "flac", "album_audio_id": "32042818", "behavior": "play",
		"pid": "411", "module_id": "51", "cmd": "26",
		"ppage_id": "356753938", "clientver": "11561", "pidversion": "3001",
		"cdnBackup": "1",
		"key": apiutil.TrackerKey(strings.ToLower(validHash), "fixture-device", 123),
	}
	assertParams(t, third.ep, want, false)
}

const httpGet = "GET"

func assertParams(t *testing.T, ep apiutil.Endpoint, want map[string]string, exact bool) {
	t.Helper()
	for key, value := range want {
		if got := ep.Params[key]; got != value {
			t.Errorf("%s param %s = %q, want %q", ep.Path, key, got, value)
		}
	}
	if exact && len(ep.Params) != len(want) {
		t.Errorf("%s params count = %d, want %d: %v", ep.Path, len(ep.Params), len(want), ep.Params)
	}
}

// 复用传入 authorization 时只发两步，且第一步不再调用 user_verify。
func TestResolveReusesAuthorization(t *testing.T) {
	q := baseQuery()
	auth := "caller-provided-auth"
	q.Authorization = &auth
	fake := &fakeClient{responses: [][]byte{songAuthOK(), trackerOK()}}
	if _, err := Resolve(context.Background(), fake, identity(), q); err != nil {
		t.Fatal(err)
	}
	if fake.idx != 2 {
		t.Fatalf("calls = %d, want 2", fake.idx)
	}
	if fake.calls[0].ep.Path != "/v1/authorization" {
		t.Fatalf("first call = %s", fake.calls[0].ep.Path)
	}
	if got := fake.calls[0].ep.Params["authorization"]; got != auth {
		t.Fatalf("authorization = %q", got)
	}
}

// 空 authorization 指针回退到 user_verify。
func TestResolveEmptyAuthorizationFallsBack(t *testing.T) {
	q := baseQuery()
	empty := ""
	q.Authorization = &empty
	fake := &fakeClient{responses: [][]byte{userVerifyOK(), songAuthOK(), trackerOK()}}
	if _, err := Resolve(context.Background(), fake, identity(), q); err != nil {
		t.Fatal(err)
	}
	if fake.idx != 3 || fake.calls[0].ep.Path != "/v1/user_verify" {
		t.Fatalf("unexpected chain: %d %+v", fake.idx, fake.calls)
	}
}

// quality/effect 全量映射向量（protocol.rs:24-35, 69-94）。
func TestTrackerQualityMapping(t *testing.T) {
	for _, tt := range []struct {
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
		{QualityAutomatic, EffectNone, "128"},
		{QualityFlac, EffectPiano, "magic_piano"},
		{QualityFlac, EffectVocal, "magic_acappella"},
		{QualityFlac, EffectAccompaniment, "magic_acappella"},
		{QualityFlac, EffectSubwoofer, "magic_subwoofer"},
		{QualityFlac, EffectAncient, "magic_ancient"},
		{QualityFlac, EffectSurnay, "magic_surnay"},
		{QualityFlac, EffectDj, "magic_dj"},
	} {
		got := trackerQuality(Query{Quality: tt.quality, Effect: tt.effect})
		if got != tt.want {
			t.Errorf("quality=%d effect=%d → %q, want %q", tt.quality, tt.effect, got, tt.want)
		}
	}
}

// TrackerKey 固定向量（protocol.rs:116-141）。
func TestTrackerKeyVector(t *testing.T) {
	got := apiutil.TrackerKey("0123456789abcdef0123456789abcdef", "fixture-device", 123)
	if want := "8f19054f7ee833dcf695433c4c6815c9"; got != want {
		t.Fatalf("TrackerKey = %q, want %q", got, want)
	}
}

// tracker 失败：business code=20010、phase=tracker_response、service_status=2，
// 错误文本不含 msg/auth/URL（protocol.rs:3-23）。
func TestTrackerFailureIsSafe(t *testing.T) {
	q := baseQuery()
	fake := &fakeClient{responses: [][]byte{
		userVerifyOK(), songAuthOK(),
		[]byte(`{"status":2,"error_code":"20010","msg":"private upstream text","data":{"auth":"secret","url":"http://secret"}}`),
	}}
	_, err := Resolve(context.Background(), fake, identity(), q)
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness {
		t.Fatalf("got %T %v", err, err)
	}
	if apiErr.Code == nil || *apiErr.Code != 20010 {
		t.Fatalf("code = %v", apiErr.Code)
	}
	if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != "tracker_response" ||
		apiErr.Diagnostics.ServiceStatus == nil || *apiErr.Diagnostics.ServiceStatus != 2 {
		t.Fatalf("diagnostics = %+v", apiErr.Diagnostics)
	}
	if apiErr.Diagnostics.Quality == nil || *apiErr.Diagnostics.Quality != "flac" {
		t.Fatalf("quality diagnostic = %v", apiErr.Diagnostics.Quality)
	}
	encoded, _ := json.Marshal(apiErr)
	for _, secret := range []string{"private upstream text", "secret", "http://secret"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("error leaked %q: %s", secret, encoded)
		}
	}
	// status=0 且无 error_code → code nil。
	_, err = convertTracker([]byte(`{"status":0}`))
	if e := err.(*apierr.ApiError); e.Code != nil {
		t.Fatalf("no-code failure code = %v", *e.Code)
	}
}

// flac 解码断言（contracts.rs:860-863）。
func TestTrackerFlacDecode(t *testing.T) {
	source, apiErr := convertTracker([]byte(`{"status":1,"data":{
		"hash":"h","url":["u"],"fileSize":34000137,"bitRate":1003000,
		"timeLength":271,"std_hash_time":271151,"fileHead":100}}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if source.FileSizeBytes == nil || *source.FileSizeBytes != 34000137 {
		t.Fatalf("file_size = %v", source.FileSizeBytes)
	}
	if source.BitRateBPS == nil || *source.BitRateBPS != 1003000 {
		t.Fatalf("bit_rate = %v", source.BitRateBPS)
	}
	if source.FileHead == nil || *source.FileHead != 100 {
		t.Fatalf("file_head = %v", source.FileHead)
	}
}

// user_verify 错误码分支（contracts.rs:885-912, protocol.rs:36-68）。
func TestUserVerifyBranches(t *testing.T) {
	for _, tt := range []struct {
		name    string
		body    string
		kind    string
		code    *int64
		message string
		phase   string
	}{
		{"anonymous 35002", `{"status":0,"error_code":35002}`, apierr.KindBusiness, int64Ptr(35002), "获取歌曲播放授权失败", "user_authorization_response"},
		{"invalid token 35005", `{"status":0,"error_code":35005,"data":""}`, apierr.KindAuthentication, int64Ptr(35005), "", "user_authorization_response"},
		{"empty auth", `{"status":1,"error_code":0,"data":{"valid":1,"auth":"  "}}`, apierr.KindAuthentication, nil, "播放授权无效", "user_authorization_response"},
		{"numeric auth", `{"status":1,"error_code":0,"data":{"valid":1,"auth":123}}`, apierr.KindAuthentication, nil, "播放授权无效", "user_authorization_response"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := convertUserVerify([]byte(tt.body))
			apiErr, ok := err.(*apierr.ApiError)
			if !ok || apiErr.Kind != tt.kind {
				t.Fatalf("got %T %v", err, err)
			}
			if tt.code != nil && (apiErr.Code == nil || *apiErr.Code != *tt.code) {
				t.Fatalf("code = %v want %v", apiErr.Code, *tt.code)
			}
			if tt.message != "" && apiErr.Message != tt.message {
				t.Fatalf("message = %q want %q", apiErr.Message, tt.message)
			}
			if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != tt.phase {
				t.Fatalf("diagnostics = %+v", apiErr.Diagnostics)
			}
		})
	}
	// 成功：valid=0 仍返回 auth（valid 不是额外准入闸）。
	auth, err := convertUserVerify([]byte(`{"status":1,"error_code":0,"data":{"auth":"only-auth","valid":0}}`))
	if err != nil || auth != "only-auth" {
		t.Fatalf("auth = %q err=%v", auth, err)
	}
}

// song_auth 空 auth → authentication + diagnostics（song_auth.rs:29-35）。
func TestSongAuthEmptyAuth(t *testing.T) {
	_, err := convertSongAuth([]byte(`{"status":1,"error_code":0,"data":{"auth":"","open_time":1}}`))
	apiErr := err.(*apierr.ApiError)
	if apiErr.Kind != apierr.KindAuthentication || apiErr.Message != "无法取得歌曲授权" {
		t.Fatalf("err = %+v", apiErr)
	}
	if apiErr.Diagnostics == nil || apiErr.Diagnostics.Phase != "song_authorization_response" {
		t.Fatalf("diagnostics = %+v", apiErr.Diagnostics)
	}
}

// 取消上下文：整条链立即终止，不留后台请求。
func TestResolveCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fake := &fakeClient{responses: [][]byte{userVerifyOK(), songAuthOK(), trackerOK()}}
	_, err := Resolve(ctx, fake, identity(), baseQuery())
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindCancelled {
		t.Fatalf("got %T %v", err, err)
	}
	if fake.idx != 0 {
		t.Fatalf("cancelled chain still sent %d requests", fake.idx)
	}
}

// 默认 OriginPage（song_url_auth_merge.rs:50-52）。
func TestDefaultOriginPage(t *testing.T) {
	q := baseQuery()
	q.OriginPage = ""
	fake := &fakeClient{responses: [][]byte{userVerifyOK(), songAuthOK(), trackerOK()}}
	if _, err := Resolve(context.Background(), fake, identity(), q); err != nil {
		t.Fatal(err)
	}
	if got := fake.calls[2].ep.Params["ppage_id"]; got != domain.DefaultOriginPage {
		t.Fatalf("ppage_id = %q, want %q", got, domain.DefaultOriginPage)
	}
}

func int64Ptr(n int64) *int64 { return &n }
