package audio_match

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

// TestExecuteAssemblesEndpoint 断言 Origin/Path/Method/Params/Body/Headers 逐项对齐
// 上游 audio_match.rs:287-312（原始 PCM body + octet-stream + kg-* 头）。
func TestExecuteAssemblesEndpoint(t *testing.T) {
	pcm := []byte{0x01, 0x02, 0x03, 0x04}
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	id := apiutil.Identity{UserID: 42, Token: "tok", MID: "mid", DFID: "dfid"}
	got, err := Execute(context.Background(), c, id, Query{PCMBase64: base64.StdEncoding.EncodeToString(pcm)})
	if err != nil {
		t.Fatalf("Execute 失败: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("空结果期望 0 条: %+v", got)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("应发起 1 次请求，实际 %d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway {
		t.Fatalf("Origin 错误: %q", ep.Origin)
	}
	if ep.Path != "/fingerprint.service/v1/music_trackid_mulit" {
		t.Fatalf("Path 错误: %q", ep.Path)
	}
	if ep.Method != http.MethodPost {
		t.Fatalf("Method 错误: %q", ep.Method)
	}
	for key, want := range map[string]string{
		"area_code":         "1",
		"include_unpublish": "1",
		"useid":             "42",
		"multi_result":      "1",
	} {
		if ep.Params[key] != want {
			t.Fatalf("Param %s 错误: %q want %q", key, ep.Params[key], want)
		}
	}
	if _, err := strconv.ParseInt(ep.Params["fpid"], 10, 64); err != nil {
		t.Fatalf("fpid 应为毫秒数字串: %q", ep.Params["fpid"])
	}
	if string(ep.Body) != string(pcm) {
		t.Fatalf("Body 应为原始 PCM: %v", ep.Body)
	}
	wantHeaders := map[string]string{
		"content-type": "application/octet-stream",
		"user-agent":   "KuGou/11490 (Android)",
		"kg-rc":        "1",
		"kg-thash":     "5d816a0",
		"kg-rec":       "1",
		"kg-rf":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
	}
	for key, want := range wantHeaders {
		if ep.Headers[key] != want {
			t.Fatalf("Header %s 错误: %q want %q", key, ep.Headers[key], want)
		}
	}
}

// TestExecuteInputValidation 覆盖非法 base64 / 空 / 奇数长度 / 超长，均不发请求。
func TestExecuteInputValidation(t *testing.T) {
	cases := []struct {
		name  string
		query Query
	}{
		{"badbase64", Query{PCMBase64: "!!!not-base64!!!"}},
		{"empty", Query{PCMBase64: base64.StdEncoding.EncodeToString(nil)}},
		{"emptybytes", Query{PCMBase64: base64.StdEncoding.EncodeToString([]byte{})}},
		{"oddlength", Query{PCMBase64: base64.StdEncoding.EncodeToString([]byte{1, 2, 3})}},
		{"toolong", Query{PCMBase64: base64.StdEncoding.EncodeToString(make([]byte, maxPCMBytes+2))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &fakeClient{}
			_, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, tc.query)
			if err == nil {
				t.Fatal("非法输入应报错")
			}
			if len(c.endpoints) != 0 {
				t.Fatal("非法输入不应发请求")
			}
			if strings.Contains(err.Error(), "token") || strings.Contains(err.Error(), "http") {
				t.Fatalf("错误泄露: %q", err.Error())
			}
		})
	}
}

// TestExecuteAcceptsMaxBytes 恰好 160000 字节（10 秒 @8k 单声道）合法。
func TestExecuteAcceptsMaxBytes(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	_, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"},
		Query{PCMBase64: base64.StdEncoding.EncodeToString(make([]byte, maxPCMBytes))})
	if err != nil {
		t.Fatalf("上限长度应合法: %v", err)
	}
	if len(c.endpoints) != 1 {
		t.Fatal("应发起请求")
	}
}
