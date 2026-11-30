package services

import (
	"context"
	"errors"
	"testing"

	"probe/api/user_cloud"
	"probe/api/user_cloud_del"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

// fakeCloudClient 同时满足两条通道：明文 GET（取址）与模式化 POST（列表/删除）。
// 取址走真实 user_cloud_url.Execute，所以这里只需给出明文响应；模式化通道在
// 服务层用执行缝替身验证，不会走到这个 fake。
type fakeCloudClient struct {
	raw       []byte
	err       error
	calls     int
	lastEP    apiutil.Endpoint
	modeCalls int
}

func (c *fakeCloudClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.calls++
	c.lastEP = ep
	return c.raw, c.err
}

func (c *fakeCloudClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, _ apiutil.RequestMode) ([]byte, error) {
	c.modeCalls++
	return nil, errors.New("模式化通道不应在取址测试中被调用")
}

func ptrU64(v uint64) *uint64 { return &v }

// sampleCloudPage 造一页带两条文件 + 配额计数的列表响应。
func sampleCloudPage() *user_cloud.CloudFilesPage {
	one, two := uint64(101), uint64(102)
	audio1, audio2 := uint64(9001), uint64(9002)
	return &user_cloud.CloudFilesPage{
		Page: domain.Page[user_cloud.CloudFileTrack]{
			Total: ptrU64(120),
			Items: []user_cloud.CloudFileTrack{
				{
					Song:           domain.SongSummary{ID: "38232532", Hash: "FC4BE23B4E972707F36B8A828A93BA8A", Title: "第一首"},
					SourceFileName: "第一首.mp3", FileID: &one, AudioID: &audio1,
					Extension: "mp3", SizeBytes: ptrU64(4_200_000), HashStd: "STD1",
				},
				{
					Song:           domain.SongSummary{ID: "38232533", Hash: "", Title: "第二首"},
					SourceFileName: "第二首.flac", FileID: &two, AudioID: &audio2,
					Extension: "flac", SizeBytes: ptrU64(40_000_000), HashStd: "STD2",
				},
			},
		},
		Counters: user_cloud.CloudCounters{
			ListCount: ptrU64(120), UsedBytes: ptrU64(1_000_000_000),
			AvailableBytes: ptrU64(9_000_000_000), MaxBytes: ptrU64(10_000_000_000),
		},
	}
}

func TestCloudListMapsAndNormalizes(t *testing.T) {
	st := loggedInStore(t)
	s := NewCloud(st, &fakeCloudClient{})
	var gotQuery user_cloud.Query
	s.listExec = func(_ context.Context, _ user_cloud.Client, _ apiutil.Identity, q user_cloud.Query) (*user_cloud.CloudFilesPage, error) {
		gotQuery = q
		return sampleCloudPage(), nil
	}

	// page=0、pageSize=0 → 归一化为 1/30。
	page, err := s.List(context.Background(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotQuery.Page != 1 || gotQuery.PageSize != 30 {
		t.Fatalf("分页未归一化: %+v", gotQuery)
	}
	if page.Page != 1 || page.PageSize != 30 {
		t.Fatalf("返回分页不符: page=%d size=%d", page.Page, page.PageSize)
	}
	if len(page.Files) != 2 {
		t.Fatalf("文件数 = %d", len(page.Files))
	}
	f0 := page.Files[0]
	if f0.Song.ID != "38232532" || f0.FileID != 101 || f0.AlbumAudioID != 38232532 || f0.AudioID != 9001 {
		t.Fatalf("文件映射不符: %+v", f0)
	}
	if f0.Hash != "FC4BE23B4E972707F36B8A828A93BA8A" || f0.SizeBytes == nil || *f0.SizeBytes != 4_200_000 {
		t.Fatalf("hash/size 不符: %+v", f0)
	}
	// 第二条 Song.Hash 为空 → 退回 hash_std。
	if page.Files[1].Hash != "STD2" {
		t.Fatalf("空 hash 应退回 hash_std，实际 %q", page.Files[1].Hash)
	}
	if page.Total == nil || *page.Total != 120 {
		t.Fatalf("total 不符: %v", page.Total)
	}
	if page.Quota.UsedBytes != 1_000_000_000 || page.Quota.TotalBytes != 10_000_000_000 ||
		page.Quota.AvailableBytes != 9_000_000_000 || page.Quota.FileCount != 120 {
		t.Fatalf("配额映射不符: %+v", page.Quota)
	}

	// pageSize 超上限 → 夹到 100。
	if _, err := s.List(context.Background(), 3, 500); err != nil {
		t.Fatal(err)
	}
	if gotQuery.Page != 3 || gotQuery.PageSize != 100 {
		t.Fatalf("超上限未夹到 100: %+v", gotQuery)
	}
}

func TestCloudListEmpty(t *testing.T) {
	st := loggedInStore(t)
	s := NewCloud(st, &fakeCloudClient{})
	s.listExec = func(_ context.Context, _ user_cloud.Client, _ apiutil.Identity, _ user_cloud.Query) (*user_cloud.CloudFilesPage, error) {
		return &user_cloud.CloudFilesPage{
			Page: domain.Page[user_cloud.CloudFileTrack]{Items: []user_cloud.CloudFileTrack{}},
		}, nil
	}
	page, err := s.List(context.Background(), 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if page.Files == nil || len(page.Files) != 0 {
		t.Fatalf("空列表应为非 nil 空切片，实际 %+v", page.Files)
	}
}

func TestCloudListErrorPassesThrough(t *testing.T) {
	st := loggedInStore(t)
	sentinel := errors.New("transport failed")
	s := NewCloud(st, &fakeCloudClient{})
	s.listExec = func(_ context.Context, _ user_cloud.Client, _ apiutil.Identity, _ user_cloud.Query) (*user_cloud.CloudFilesPage, error) {
		return nil, sentinel
	}
	if _, err := s.List(context.Background(), 1, 30); !errors.Is(err, sentinel) {
		t.Fatalf("列表错误应透传，实际 %v", err)
	}
}

func TestCloudListAnonymousIsRejectedByEndpoint(t *testing.T) {
	// 未登录：走真实 user_cloud.Execute 的账号校验（用匿名 store），应返回
	// authentication，而不是发请求。这里把执行缝恢复成真实 Execute。
	st := openStore(t) // 无凭证 → 匿名
	s := NewCloud(st, &fakeCloudClient{})
	if _, err := s.List(context.Background(), 1, 30); err == nil {
		t.Fatal("匿名应被端点拒绝")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindAuthentication {
		t.Fatalf("匿名应返回 authentication，实际 %v", err)
	}
}

func TestCloudResolvePlainGET(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeCloudClient{raw: []byte(`{"status":1,"error_code":0,"data":{"url":"http://cdn/x.mp3","backup_url":["http://cdn/y.mp3"],"fileSize":42,"extName":"mp3","hash":"low"}}`)}
	s := NewCloud(st, c)

	src, err := s.Resolve(context.Background(), CloudTrack{
		Hash: "FC4BE23B4E972707F36B8A828A93BA8A", AlbumAudioID: 38232532, AudioID: 9001, Name: "歌.mp3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if src.URL != "http://cdn/x.mp3" || len(src.Backup) != 1 || src.Backup[0] != "http://cdn/y.mp3" {
		t.Fatalf("source 映射不符: %+v", src)
	}
	if c.modeCalls != 0 {
		t.Fatalf("取址不应走模式化通道，实际 %d 次", c.modeCalls)
	}
	// 端点参数不应自带凭证（由传输层注入）。
	for _, excluded := range []string{"token", "userid", "signature"} {
		if _, ok := c.lastEP.Params[excluded]; ok {
			t.Fatalf("取址 params 不应带 %s: %v", excluded, c.lastEP.Params)
		}
	}
}

func TestCloudResolveRejectsEmptyHashNoRequest(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeCloudClient{raw: []byte(`{"status":1,"error_code":0,"data":{"url":"http://cdn/x.mp3"}}`)}
	s := NewCloud(st, c)
	if _, err := s.Resolve(context.Background(), CloudTrack{Hash: "   "}); err == nil {
		t.Fatal("空 hash 应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindInput {
		t.Fatalf("空 hash 应 input，实际 %v", err)
	}
	if c.calls != 0 {
		t.Fatalf("校验失败不应发请求，实际 %d 次", c.calls)
	}
}

func TestCloudResolveEmptyURLsFails(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeCloudClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	s := NewCloud(st, c)
	if _, err := s.Resolve(context.Background(), CloudTrack{Hash: "FC4BE23B4E972707F36B8A828A93BA8A"}); err == nil {
		t.Fatal("无可用 URL 应报错")
	}
}

func TestCloudDeleteMapsTarget(t *testing.T) {
	st := loggedInStore(t)
	s := NewCloud(st, &fakeCloudClient{})
	var gotQuery user_cloud_del.Query
	s.delExec = func(_ context.Context, _ user_cloud_del.Client, _ apiutil.Identity, q user_cloud_del.Query) (*user_cloud_del.CloudDeleteResult, error) {
		gotQuery = q
		return &user_cloud_del.CloudDeleteResult{}, nil
	}
	if err := s.Delete(context.Background(), 555, 38232532); err != nil {
		t.Fatal(err)
	}
	if len(gotQuery.Files) != 1 {
		t.Fatalf("删除目标数 = %d", len(gotQuery.Files))
	}
	f := gotQuery.Files[0]
	if f.KVid != 555 || f.AlbumAudioID == nil || *f.AlbumAudioID != 38232532 {
		t.Fatalf("删除目标不符: %+v", f)
	}
}

func TestCloudDeleteInvalidIDNoCall(t *testing.T) {
	st := loggedInStore(t)
	s := NewCloud(st, &fakeCloudClient{})
	calls := 0
	s.delExec = func(_ context.Context, _ user_cloud_del.Client, _ apiutil.Identity, _ user_cloud_del.Query) (*user_cloud_del.CloudDeleteResult, error) {
		calls++
		return &user_cloud_del.CloudDeleteResult{}, nil
	}
	if err := s.Delete(context.Background(), 0, 0); err == nil {
		t.Fatal("fileID=0 应报错")
	}
	if calls != 0 {
		t.Fatalf("非法 ID 不应调用端点，实际 %d 次", calls)
	}
}

func TestCloudDeleteErrorPassesThrough(t *testing.T) {
	st := loggedInStore(t)
	sentinel := errors.New("delete failed")
	s := NewCloud(st, &fakeCloudClient{})
	s.delExec = func(_ context.Context, _ user_cloud_del.Client, _ apiutil.Identity, _ user_cloud_del.Query) (*user_cloud_del.CloudDeleteResult, error) {
		return nil, sentinel
	}
	if err := s.Delete(context.Background(), 1, 0); !errors.Is(err, sentinel) {
		t.Fatalf("删除错误应透传，实际 %v", err)
	}
}

func TestCloudReady(t *testing.T) {
	c := &fakeCloudClient{}
	if _, err := NewCloud(nil, c).List(context.Background(), 1, 30); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := loggedInStore(t)
	if _, err := NewCloud(st, nil).List(context.Background(), 1, 30); err == nil {
		t.Fatal("缺客户端应报错")
	}
	if _, err := NewCloud(st, nil).Resolve(context.Background(), CloudTrack{Hash: "FC4BE23B4E972707F36B8A828A93BA8A"}); err == nil {
		t.Fatal("缺客户端时取址应报错")
	}
	if err := NewCloud(st, nil).Delete(context.Background(), 1, 0); err == nil {
		t.Fatal("缺客户端时删除应报错")
	}
}
