package apiutil

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"testing"
)

func testIdentity() Identity {
	return Identity{
		UserID: 42, Token: "TOKEN-SECRET",
		MID: "mid-1", DFID: "dfid-1", GUID: "guid-1", MAC: "02:00:00:00:00:00", DeviceName: "dev-1",
	}
}

func assembleForTest(t *testing.T, id Identity, ep Endpoint, mode RequestMode) *HttpRequest {
	t.Helper()
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	req, apiErr := c.assembleEndpoint(id, ep, mode.Cloud, mode.ClearDefaults)
	if apiErr != nil {
		t.Fatalf("assemble: %v", apiErr)
	}
	return req
}

func errorKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func TestModeDefaultSignsAndInjectsIdentity(t *testing.T) {
	req := assembleForTest(t, testIdentity(), Endpoint{
		Origin: OriginGateway, Path: "/x", Method: http.MethodPost,
		Params: map[string]string{"k": "v"}, Body: []byte(`{}`),
	}, RequestMode{})
	if req.Parameters["signature"] == "" {
		t.Fatal("默认模式应带 signature")
	}
	for _, key := range []string{"appid", "clientver", "clienttime", "dfid", "mid", "uuid", "token", "userid"} {
		if req.Parameters[key] == "" {
			t.Errorf("默认模式缺参数 %s", key)
		}
	}
	if req.Headers.Get("dfid") != "dfid-1" || req.Headers.Get("mid") != "mid-1" {
		t.Errorf("默认模式缺身份头: %v", req.Headers)
	}
}

func TestModeCloudDropsSignatureAndCredentials(t *testing.T) {
	req := assembleForTest(t, testIdentity(), Endpoint{
		Origin: OriginGateway, Path: "/x",
		Params: map[string]string{"p": "PORTRAIT", "key": "KEY"},
		Body:   []byte(`ciphertext`),
	}, ModeCloud)
	if _, ok := req.Parameters["signature"]; ok {
		t.Fatal("cloud 模式不应注入 signature（签名由端点/信封负责）")
	}
	for _, key := range []string{"token", "userid", "uuid"} {
		if _, ok := req.Parameters[key]; ok {
			t.Errorf("cloud 模式不应出现 %s", key)
		}
	}
	if req.Parameters["p"] != "PORTRAIT" || req.Parameters["key"] != "KEY" {
		t.Errorf("cloud 模式丢了端点参数: %v", req.Parameters)
	}
	// 身份头仍保留（上游 cloud 请求也带 mid/dfid 头）。
	if req.Headers.Get("dfid") != "dfid-1" {
		t.Error("cloud 模式应保留身份头")
	}
}

func TestModeClearDefaultsKeepsSignatureOnly(t *testing.T) {
	req := assembleForTest(t, testIdentity(), Endpoint{
		Origin: OriginArtistImages, Path: "/v2/author_image/audio",
		Params: map[string]string{"appid": "3116", "data": "[]", "count": "5"},
	}, ModeClearDefaults)
	if req.Parameters["signature"] == "" {
		t.Fatal("clear_defaults 但 cloud=false 时仍要 Android 签名")
	}
	want := []string{"appid", "count", "data", "signature"}
	if got := errorKeys(req.Parameters); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("参数集合=%v，期望 %v", got, want)
	}
	if req.Host != "https://expendablekmr.kugou.com" {
		t.Fatalf("host=%s", req.Host)
	}
}

func TestModeCloudClearDefaultsDropsEverything(t *testing.T) {
	req := assembleForTest(t, testIdentity(), Endpoint{
		Origin: OriginGateway, Path: "/card/v1/pxy/youth_recommend",
		Params: map[string]string{"signature": "FIXED", "timestamp": "1"},
		Body:   []byte(`{}`),
	}, ModeDiscovery)
	want := []string{"signature", "timestamp"}
	if got := errorKeys(req.Parameters); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("参数集合=%v，期望 %v", got, want)
	}
	if req.Parameters["signature"] != "FIXED" {
		t.Fatal("端点自带的固定签名被改写")
	}
}

func TestVideoCollectKeepsCredentialsWithoutSignature(t *testing.T) {
	req := assembleForTest(t, testIdentity(), Endpoint{
		Origin: OriginVideoCollect, Path: "/x",
	}, ModeCloud)
	if req.Parameters["signature"] != "" {
		t.Fatal("cloud 模式不应签名")
	}
	if req.Parameters["token"] != "TOKEN-SECRET" || req.Parameters["userid"] != "42" {
		t.Fatalf("VideoCollect 例外应保留 token/userid: %v", req.Parameters)
	}
}

func TestAlbumCoverOrigin(t *testing.T) {
	req := assembleForTest(t, testIdentity(), Endpoint{
		Origin: OriginAlbumCover, Path: "/v2/album/audio",
		Params: map[string]string{"data": "[]"},
		Headers: map[string]string{
			"dfid": "-", "mid": "undefined", "clienttime": "1700000000",
		},
	}, ModeDiscovery)
	if req.Host != "https://kmrcdn.service.kugou.com" {
		t.Fatalf("host=%s", req.Host)
	}
	if req.Headers.Get("dfid") != "-" || req.Headers.Get("mid") != "undefined" {
		t.Fatalf("端点级身份头未生效: dfid=%q mid=%q",
			req.Headers.Get("dfid"), req.Headers.Get("mid"))
	}
}

func TestRegistrationQueryOrderUnchanged(t *testing.T) {
	// 注册端点发送前已清空账号字段（register_dev.Execute 的匿名快照）。
	anonymous := testIdentity()
	anonymous.UserID, anonymous.Token = 0, ""
	req := assembleForTest(t, anonymous, Endpoint{
		Origin: OriginRegistration, Path: "/risk/v3/r_register_dev",
		Params: map[string]string{"part": "1", "platid": "1", "p": "P"},
	}, RequestMode{})
	order := orderedParameterKeys(req.Parameters, OriginRegistration)
	want := []string{"dfid", "mid", "uuid", "appid", "clientver", "clienttime", "part", "platid", "p", "signature"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("order=%v，期望 %v", order, want)
	}
}

func TestModeRejectsIncompleteIdentity(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	_, apiErr := c.assembleEndpoint(Identity{}, Endpoint{Origin: OriginGateway, Path: "/x"}, false, true)
	if apiErr == nil || apiErr.Kind != "input" {
		t.Fatalf("空身份应报 input 错误，得到 %v", apiErr)
	}
}

// 防止误用：模式请求也必须带 ctx 取消能力（receive 里用 ctx 包超时）。
func TestRequestModePropagatesContext(t *testing.T) {
	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.RequestEndpointMode(ctx, testIdentity(), Endpoint{
		Origin: OriginGateway, Path: "/x",
	}, ModeCloud); err == nil {
		t.Fatal("已取消的 ctx 应返回错误")
	}
}
