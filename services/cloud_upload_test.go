package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"probe/api/user_cloud_match"
	"probe/api/user_cloud_upload"
	"probe/apierr"
	"probe/apiutil"
)

// TestCloudUploadStagesUnsupported 保证没有 BSS 传输的替身不会假装支持。
func TestCloudUploadStagesUnsupported(t *testing.T) {
	st := loginStore(t)
	c := &modeFake{}
	svc := NewCloudUpload(st, c)
	if _, err := svc.Auth(context.Background(), "0123456789abcdef0123456789abcdef"); err == nil || err.(*apierr.ApiError).Kind != apierr.KindUnsupported {
		t.Fatalf("auth should be unsupported, got %v", err)
	}
	if svc.CloudUploadSupported() {
		t.Fatal("BSS transport absent: supported must be false")
	}
}

func TestCloudUploadAddViaMcloud(t *testing.T) {
	st := loginStore(t)
	c := &modeFake{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{"list":[{"kv_id":5,"hash":"h","size":123}],"list_count":1}}`)}}
	svc := NewCloudUpload(st, c)
	add, err := svc.Add(context.Background(), user_cloud_upload.CloudFile{
		Name: "x", Ext: "mp3", Hash: "0123456789abcdef0123456789abcdef", Size: 123,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(add.List) != 1 || add.List[0].KVid == nil || *add.List[0].KVid != 5 {
		t.Fatalf("add=%+v", add)
	}
}

type cloudUploadCall struct {
	rawURL, method string
	params         map[string]string
	authorization  string
	body           []byte
}

type fakeCloudUploadClient struct {
	uploadResponses [][]byte
	uploadCalls     []cloudUploadCall
	modeResponses   [][]byte
	modeCalls       []apiutil.Endpoint
}

func (c *fakeCloudUploadClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, _ apiutil.RequestMode) ([]byte, error) {
	c.modeCalls = append(c.modeCalls, ep)
	index := len(c.modeCalls) - 1
	if index >= len(c.modeResponses) {
		return nil, apierr.New(apierr.KindInternal, "unexpected extra mode call")
	}
	return c.modeResponses[index], nil
}

func (c *fakeCloudUploadClient) RequestCloudUpload(_ context.Context, rawURL, method string, params map[string]string, authorization string, body []byte) ([]byte, error) {
	c.uploadCalls = append(c.uploadCalls, cloudUploadCall{rawURL, method, params, authorization, body})
	index := len(c.uploadCalls) - 1
	if index >= len(c.uploadResponses) {
		return nil, apierr.New(apierr.KindInternal, "unexpected extra upload call")
	}
	return c.uploadResponses[index], nil
}

func bssEnvelope(data string) []byte {
	return []byte(`{"status":1,"error_code":0,"data":` + data + `}`)
}

func assertUploadSignature(t *testing.T, call cloudUploadCall) {
	t.Helper()
	signature := call.params["signature"]
	if signature == "" {
		t.Fatalf("missing signature on %s", call.rawURL)
	}
	copyParams := make(map[string]string, len(call.params))
	for k, v := range call.params {
		if k != "signature" {
			copyParams[k] = v
		}
	}
	if want := apiutil.SignatureAndroid(copyParams, nil); signature != want {
		t.Fatalf("signature mismatch on %s", call.rawURL)
	}
}

type blockingHashReader struct {
	started chan struct{}
	release chan struct{}
	first   bool
}

func (r *blockingHashReader) Read(p []byte) (int, error) {
	if !r.first {
		r.first = true
		return len(p), nil
	}
	close(r.started)
	<-r.release
	return 0, io.EOF
}

func TestCloudUploadHashCancelledMidway(t *testing.T) {
	reader := &blockingHashReader{started: make(chan struct{}), release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan *apierr.ApiError, 1)
	go func() {
		_, err := md5Reader(ctx, reader, 2<<20)
		errCh <- err
	}()
	<-reader.started
	cancel()
	close(reader.release)
	if err := <-errCh; err == nil || err.Kind != apierr.KindCancelled {
		t.Fatalf("大文件哈希中途取消应返回 cancelled: %v", err)
	}
}

func TestCloudUploadCancelledDuringHash(t *testing.T) {
	st := loginStore(t)
	path := filepath.Join(t.TempDir(), "cancel.mp3")
	if err := os.WriteFile(path, []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &fakeCloudUploadClient{}
	svc := NewCloudUpload(st, c)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := svc.Upload(ctx, CloudUploadRequest{Path: path}, nil)
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindCancelled {
		t.Fatalf("哈希阶段取消应返回 cancelled: %v", err)
	}
	if len(c.uploadCalls) != 0 || len(c.modeCalls) != 0 {
		t.Fatal("取消后不应发上传/匹配请求")
	}
}

func TestCloudUploadFiveStages(t *testing.T) {
	st := loginStore(t)
	payload := make([]byte, CloudUploadPartBytes+1234)
	for i := range payload {
		payload[i] = byte(i)
	}
	path := filepath.Join(t.TempDir(), "Artist - Song.mp3")
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	c := &fakeCloudUploadClient{
		uploadResponses: [][]byte{
			bssEnvelope(`{"authorization":"AUTH","upload_id":"","external_host":""}`),
			bssEnvelope(`{"upload_id":"UPLOAD","external_host":"bss.kugou.com"}`),
			bssEnvelope(`{"partnumber":1,"total_length":1048576}`),
			bssEnvelope(`{"partnumber":2,"total_length":1059810}`),
			bssEnvelope(`{"x-bss-filename":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`),
		},
		modeResponses: [][]byte{
			[]byte(`{"status":1,"error_code":0,"data":{}}`),
			[]byte(`{"status":1,"error_code":0,"data":{"list":[{"kv_id":9,"hash":"h","size":1059810}],"list_count":1}}`),
		},
	}
	svc := NewCloudUpload(st, c)
	if !svc.CloudUploadSupported() {
		t.Fatal("带 BSS 传输的客户端应报告 supported")
	}
	var progress []CloudUploadProgress
	result, err := svc.Upload(context.Background(), CloudUploadRequest{
		Path: path, AuthorName: "Artist", DurationMS: 6000, AudioID: 11, AlbumAudioID: 22,
	}, func(p CloudUploadProgress) { progress = append(progress, p) })
	if err != nil {
		t.Fatal(err)
	}
	if result.Instant || result.StoredHash != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("result=%+v", result)
	}
	if len(c.uploadCalls) != 5 {
		t.Fatalf("upload calls=%d want 5", len(c.uploadCalls))
	}
	wantURLs := []string{
		"https://gateway.kugou.com/bsstrackercdngz/v1/upload/auth",
		"https://bssulbig.kugou.com/v2/multipart/initiate/music",
		"https://bss.kugou.com/v3/multipart/upload",
		"https://bss.kugou.com/v3/multipart/upload",
		"https://bss.kugou.com/v3/multipart/complete",
	}
	for i, want := range wantURLs {
		if c.uploadCalls[i].rawURL != want {
			t.Fatalf("call %d url=%q want %q", i, c.uploadCalls[i].rawURL, want)
		}
		assertUploadSignature(t, c.uploadCalls[i])
	}
	first := c.uploadCalls[2].body
	if len(first) != CloudUploadPartBytes {
		t.Fatalf("part1 len=%d", len(first))
	}
	second := c.uploadCalls[3].body
	if len(second) != 1234 {
		t.Fatalf("part2 len=%d", len(second))
	}
	if c.uploadCalls[2].params["partnumber"] != "1" || c.uploadCalls[3].params["partnumber"] != "2" ||
		c.uploadCalls[4].params["partnumber"] != "2" || c.uploadCalls[4].params["md5"] == "" {
		t.Fatalf("part/complete params: %+v %+v %+v", c.uploadCalls[2].params, c.uploadCalls[3].params, c.uploadCalls[4].params)
	}
	if len(c.modeCalls) != 2 || c.modeCalls[0].Path != "/v2/album_audio/audio" || c.modeCalls[1].Path != "/v1/add_files" {
		t.Fatalf("mode calls=%+v", c.modeCalls)
	}
	if len(progress) == 0 || progress[0].Stage != CloudUploadStageMatch || progress[len(progress)-1].Stage != user_cloud_upload.StageAdd {
		t.Fatalf("progress=%+v", progress)
	}
}

func TestCloudUploadMatchMetadataReachesAdd(t *testing.T) {
	st := loginStore(t)
	path := filepath.Join(t.TempDir(), "Artist - Song.mp3")
	if err := os.WriteFile(path, []byte("small"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &fakeCloudUploadClient{
		uploadResponses: [][]byte{
			bssEnvelope(`{"authorization":"AUTH"}`),
			bssEnvelope(`{"upload_id":"","x-bss-hash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","x-bss-filename":"cccccccccccccccccccccccccccccccc"}`),
		},
		modeResponses: [][]byte{
			[]byte(`{"status":1,"error_code":0,"data":[[{"audio_id":978806,"album_audio_id":38232532,"author_name":"Matched Artist","audio_info":{"hash":"ABCDEF0123456789ABCDEF0123456789"}}]]}`),
			[]byte(`{"status":1,"error_code":0}`),
		},
	}
	svc := NewCloudUpload(st, c)
	var captured user_cloud_upload.CloudFile
	svc.addFile = func(_ context.Context, file user_cloud_upload.CloudFile) (*user_cloud_upload.AddData, error) {
		captured = file
		return &user_cloud_upload.AddData{}, nil
	}
	if _, err := svc.Upload(context.Background(), CloudUploadRequest{Path: path, DurationMS: 6000}, nil); err != nil {
		t.Fatal(err)
	}
	if len(c.modeCalls) != 1 || c.modeCalls[0].Path != "/v2/album_audio/audio" {
		t.Fatalf("mode calls=%+v", c.modeCalls)
	}
	if captured.Hash != "cccccccccccccccccccccccccccccccc" ||
		captured.HashStd != "abcdef0123456789abcdef0123456789" ||
		captured.AudioID != 978806 || captured.AlbumAudioID != 38232532 ||
		captured.AuthorName != "Matched Artist" || captured.Size != 5 || captured.Timelen != 6000 {
		t.Fatalf("add file=%+v", captured)
	}
	if captured.Name != "Artist - Song.mp3" || captured.Ext != "mp3" {
		t.Fatalf("add name/ext=%+v", captured)
	}
}

func TestCloudUploadMatchCacheReusesResult(t *testing.T) {
	st := loginStore(t)
	c := &modeFake{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[[{"audio_id":1}]]}`)}}
	svc := NewCloudUpload(st, c)
	hash := "0123456789abcdef0123456789abcdef"
	first, err := svc.Match(context.Background(), hash)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Match(context.Background(), hash)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("lookup calls=%d want 1 (cache)", len(c.endpoints))
	}
	if first != second {
		t.Fatal("cached result should be the same value")
	}
}

func TestCloudUploadInstant(t *testing.T) {
	st := loginStore(t)
	path := filepath.Join(t.TempDir(), "instant.mp3")
	if err := os.WriteFile(path, []byte("small"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &fakeCloudUploadClient{
		uploadResponses: [][]byte{
			bssEnvelope(`{"authorization":"AUTH"}`),
			bssEnvelope(`{"upload_id":"","x-bss-hash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","x-bss-filename":"cccccccccccccccccccccccccccccccc"}`),
		},
		modeResponses: [][]byte{
			[]byte(`{"status":1,"error_code":0,"data":{}}`),
			[]byte(`{"status":1,"error_code":0}`),
		},
	}
	svc := NewCloudUpload(st, c)
	result, err := svc.Upload(context.Background(), CloudUploadRequest{Path: path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Instant || result.StoredHash != "cccccccccccccccccccccccccccccccc" {
		t.Fatalf("result=%+v", result)
	}
	if len(c.uploadCalls) != 2 {
		t.Fatalf("calls=%d want 2 (auth+initiate)", len(c.uploadCalls))
	}
	if len(c.modeCalls) != 2 || c.modeCalls[0].Path != "/v2/album_audio/audio" || c.modeCalls[1].Path != "/v1/add_files" {
		t.Fatalf("mode calls=%+v", c.modeCalls)
	}
}

func TestCloudUploadValidationAndSessionErrors(t *testing.T) {
	st := loginStore(t)
	svc := NewCloudUpload(st, &fakeCloudUploadClient{})
	if _, err := svc.Upload(context.Background(), CloudUploadRequest{}, nil); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("empty path should be input: %v", err)
	}
	path := filepath.Join(t.TempDir(), "x.mp3")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badExt := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(badExt, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(context.Background(), CloudUploadRequest{Path: badExt}, nil); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("bad ext should be input: %v", err)
	}

	c := &fakeCloudUploadClient{
		uploadResponses: [][]byte{
			bssEnvelope(`{"authorization":"AUTH"}`),
			bssEnvelope(`{"upload_id":""}`),
		},
		modeResponses: [][]byte{
			[]byte(`{"status":1,"error_code":0,"data":{}}`),
		},
	}
	svc = NewCloudUpload(st, c)
	if _, err := svc.Upload(context.Background(), CloudUploadRequest{Path: path}, nil); err == nil || err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("missing session should be business: %v", err)
	}
}

func TestCloudUploadTransportErrorPropagates(t *testing.T) {
	st := loginStore(t)
	path := filepath.Join(t.TempDir(), "x.mp3")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &fakeCloudUploadClient{
		uploadResponses: [][]byte{[]byte(`not json`)},
		modeResponses:   [][]byte{[]byte(`{"status":1,"error_code":0,"data":{}}`)},
	}
	svc := NewCloudUpload(st, c)
	if _, err := svc.Upload(context.Background(), CloudUploadRequest{Path: path}, nil); err == nil {
		t.Fatal("decode failure should propagate")
	}
}

func TestCloudUploadMatchOutcomes(t *testing.T) {
	st := loginStore(t)
	cases := []struct {
		name    string
		raw     []byte
		matches int
		kind    string
	}{
		{
			name:    "matched",
			raw:     []byte(`{"status":1,"error_code":0,"data":[[{"audio_id":978806,"album_audio_id":38232532,"author_name":"Singer","audio_info":{"hash":"ABCDEF0123456789ABCDEF0123456789"}}]]}`),
			matches: 1,
		},
		{name: "unknown", raw: []byte(`{"status":1,"error_code":0,"data":{}}`)},
		{name: "auth", raw: []byte(`{"status":0,"error_code":20017}`), kind: apierr.KindAuthentication},
		{name: "expired", raw: []byte(`{"status":0,"error_code":20018}`), kind: apierr.KindAuthentication},
		{name: "decode", raw: []byte(`not json`), kind: apierr.KindDecode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &modeFake{responses: [][]byte{tc.raw}}
			svc := NewCloudUpload(st, c)
			got, err := svc.Match(context.Background(), "0123456789abcdef0123456789abcdef")
			if tc.kind != "" {
				if err == nil || err.(*apierr.ApiError).Kind != tc.kind {
					t.Fatalf("err=%v want kind=%s", err, tc.kind)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Matches) != tc.matches {
				t.Fatalf("matches=%d want %d", len(got.Matches), tc.matches)
			}
			if len(c.endpoints) != 1 || c.endpoints[0].Path != "/v2/album_audio/audio" {
				t.Fatalf("endpoints=%+v", c.endpoints)
			}
			if c.modes[0] != (apiutil.RequestMode{Cloud: true, ClearDefaults: true}) {
				t.Fatalf("mode=%+v", c.modes[0])
			}
		})
	}
}

func TestCloudUploadMatchFailureAbortsBeforeBSS(t *testing.T) {
	st := loginStore(t)
	path := filepath.Join(t.TempDir(), "x.mp3")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &fakeCloudUploadClient{
		modeResponses: [][]byte{[]byte(`{"status":0,"error_code":20017}`)},
	}
	svc := NewCloudUpload(st, c)
	_, err := svc.Upload(context.Background(), CloudUploadRequest{Path: path}, nil)
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindAuthentication {
		t.Fatalf("match auth failure should abort: %v", err)
	}
	if len(c.uploadCalls) != 0 {
		t.Fatalf("BSS calls after match failure: %d", len(c.uploadCalls))
	}
}

func TestMergeCloudUploadMatch(t *testing.T) {
	fileHash := "ffffffffffffffffffffffffffffffff"
	audioID := uint64(978806)
	albumID := uint64(38232532)

	meta := mergeCloudUploadMatch(CloudUploadRequest{}, fileHash, nil)
	if meta.StandardHash != fileHash || meta.AuthorName != "" || meta.AudioID != 0 || meta.AlbumAudioID != 0 {
		t.Fatalf("no match: %+v", meta)
	}

	meta = mergeCloudUploadMatch(CloudUploadRequest{}, fileHash, []user_cloud_match.Match{
		{},
		{AudioID: &audioID, AlbumAudioID: &albumID, AuthorName: "Singer", AudioInfo: &user_cloud_match.Audio{Hash: "AABBCCDDEEFF00112233445566778899"}},
	})
	if meta.StandardHash != "aabbccddeeff00112233445566778899" || meta.AuthorName != "Singer" ||
		meta.AudioID != audioID || meta.AlbumAudioID != albumID {
		t.Fatalf("matched: %+v", meta)
	}

	meta = mergeCloudUploadMatch(CloudUploadRequest{
		AuthorName: "Own", AudioID: 7, AlbumAudioID: 8, HashStd: "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
	}, fileHash, []user_cloud_match.Match{
		{AudioID: &audioID, AlbumAudioID: &albumID, AuthorName: "Singer", AudioInfo: &user_cloud_match.Audio{Hash: "AABBCCDDEEFF00112233445566778899"}},
	})
	if meta.AuthorName != "Own" || meta.AudioID != 7 || meta.AlbumAudioID != 8 ||
		meta.StandardHash != "aabbccddeeff00112233445566778899" {
		t.Fatalf("matched hash must override explicit hash, other existing values win: %+v", meta)
	}

	meta = mergeCloudUploadMatch(CloudUploadRequest{HashStd: "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"}, fileHash, []user_cloud_match.Match{
		{AudioID: &audioID, AlbumAudioID: &albumID},
	})
	if meta.StandardHash != fileHash {
		t.Fatalf("match without audio_info.hash must keep file hash: %+v", meta)
	}

	meta = mergeCloudUploadMatch(CloudUploadRequest{}, fileHash, []user_cloud_match.Match{
		{AudioInfo: &user_cloud_match.Audio{Hash: "DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"}},
	})
	if meta.StandardHash != "dddddddddddddddddddddddddddddddd" {
		t.Fatalf("hash-only match: %+v", meta)
	}
}
