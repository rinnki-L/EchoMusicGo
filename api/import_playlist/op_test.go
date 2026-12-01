package import_playlist

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type recordedImportClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *recordedImportClient) RequestClearDefaults(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func account() apiutil.Identity {
	return apiutil.Identity{UserID: 900001, Token: "secret-token", MID: "mid-1", DFID: "dfid-1"}
}

func assertImportParams(t *testing.T, ep apiutil.Endpoint) {
	t.Helper()
	if ep.Origin != apiutil.OriginGateway || ep.Method != "POST" || len(ep.Router) != 0 {
		t.Fatalf("Endpoint 基础字段不符: %+v", ep)
	}
	want := map[string]string{"appid": "3116", "clientver": "11440", "mid": "mid-1", "dfid": "dfid-1", "uuid": "-"}
	for k, v := range want {
		if ep.Params[k] != v {
			t.Fatalf("param %s=%q want %q", k, ep.Params[k], v)
		}
	}
	if _, err := strconv.ParseInt(ep.Params["clienttime"], 10, 64); err != nil {
		t.Fatalf("clienttime 应为 unix 秒: %q", ep.Params["clienttime"])
	}
}

func decodeBody(t *testing.T, ep apiutil.Endpoint) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatalf("body 解码失败: %v", err)
	}
	return body
}

func TestExecuteLink(t *testing.T) {
	c := &recordedImportClient{raw: []byte(`{"status":1,"errcode":0,"data":{"userid":900001,"id":42,"listid":7,"source":3,"task_type":0,"status":1}}`)}
	got, err := Execute(context.Background(), c, account(), Query{Action: ActionLink, URL: "https://music.kugou.com/playlist/1"})
	if err != nil {
		t.Fatal(err)
	}
	task, ok := got.(*ImportTask)
	if !ok || task.TaskID == nil || *task.TaskID != 42 {
		t.Fatalf("结果类型/字段不符: %#v", got)
	}
	if c.ep.Path != "/assetservice/import/v1/add_task" {
		t.Fatalf("path=%q", c.ep.Path)
	}
	assertImportParams(t, c.ep)
	body := decodeBody(t, c.ep)
	if body["userid"] != "900001" || body["token"] != "secret-token" ||
		body["url"] != "https://music.kugou.com/playlist/1" ||
		body["source"] != float64(3) || body["task_type"] != float64(0) {
		t.Fatalf("body=%v", body)
	}
}

func TestExecuteScreenshotAndSubmitImage(t *testing.T) {
	c := &recordedImportClient{raw: []byte(`{"status":1,"errcode":0,"data":{"userid":900001,"id":9,"listid":5,"source":3,"task_type":1,"status":1}}`)}
	got, err := Execute(context.Background(), c, account(), Query{Action: ActionScreenshot, TaskSN: "sn-1", CloudListID: 5, Title: "目标歌单"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.(*ImportTask); !ok {
		t.Fatalf("Screenshot 应返回 *ImportTask: %#v", got)
	}
	if c.ep.Path != "/assetservice/import/v1/add_task" {
		t.Fatalf("path=%q", c.ep.Path)
	}
	body := decodeBody(t, c.ep)
	if body["task_sn"] != "sn-1" || body["listid"] != float64(5) || body["list_name"] != "目标歌单" ||
		body["task_type"] != float64(1) {
		t.Fatalf("body=%v", body)
	}

	c2 := &recordedImportClient{raw: []byte(`{"status":1,"errcode":0,"data":"ok"}`)}
	got2, err := Execute(context.Background(), c2, account(), Query{Action: ActionSubmitImage, TaskSN: "sn-2", ImageBase64: "aGVsbG8="})
	if err != nil {
		t.Fatal(err)
	}
	if up, ok := got2.(*ImportUpload); !ok || !up.Uploaded {
		t.Fatalf("SubmitImage 应返回 uploaded=true: %#v", got2)
	}
	if c2.ep.Path != "/assetservice/import/v1/submit_img" {
		t.Fatalf("path=%q", c2.ep.Path)
	}
	if decodeBody(t, c2.ep)["img_base64"] != "aGVsbG8=" {
		t.Fatalf("body=%v", decodeBody(t, c2.ep))
	}
}

func TestExecuteStatusResultCount(t *testing.T) {
	statusRaw := []byte(`{"status":1,"errcode":0,"data":[{"userid":1,"id":2,"listid":3,"status":2,"name":"x","songs_num":10,"imported_num":7,"type":0}]}`)
	c := &recordedImportClient{raw: statusRaw}
	got, err := Execute(context.Background(), c, account(), Query{Action: ActionStatus, TaskIDs: []uint64{2, 3}})
	if err != nil {
		t.Fatal(err)
	}
	tasks, ok := got.([]ImportTask)
	if !ok || len(tasks) != 1 || tasks[0].TaskID == nil || *tasks[0].TaskID != 2 {
		t.Fatalf("状态结果不符: %#v", got)
	}
	if c.ep.Path != "/assetservice/import/v1/query_task_status" {
		t.Fatalf("path=%q", c.ep.Path)
	}
	ids, _ := decodeBody(t, c.ep)["ids"].([]any)
	if len(ids) != 2 || ids[0] != float64(2) || ids[1] != float64(3) {
		t.Fatalf("ids=%v", decodeBody(t, c.ep)["ids"])
	}

	resultRaw := []byte(`{"status":1,"error_code":0,"data":{"userid":1,"listid":3,"id":2,"status":2,"name":"r","songs_num":5,"imported_num":4,"missed_num":1,"missed":[{"audio_name":"歌","author_name":"歌手","album_name":"专","reason":"未找到"}]}}`)
	c2 := &recordedImportClient{raw: resultRaw}
	got2, err := Execute(context.Background(), c2, account(), Query{Action: ActionResult, CloudListID: 3, Page: 2, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	res, ok := got2.(*ImportResult)
	if !ok || res.Page != 2 || res.PageSize != 20 || len(res.MissedTracks) != 1 {
		t.Fatalf("结果不符: %#v", got2)
	}
	if c2.ep.Path != "/pubsongs/v1/query_task" {
		t.Fatalf("path=%q", c2.ep.Path)
	}
	rbody := decodeBody(t, c2.ep)
	if rbody["listid"] != "3" || rbody["page"] != float64(2) || rbody["pagesize"] != float64(20) || rbody["show_missed"] != float64(1) {
		t.Fatalf("result body=%v", rbody)
	}

	c3 := &recordedImportClient{raw: []byte(`{"status":1,"errcode":0,"data":{"userid":1,"count":3,"fail_count":1}}`)}
	got3, err := Execute(context.Background(), c3, account(), Query{Action: ActionCount})
	if err != nil {
		t.Fatal(err)
	}
	cnt, ok := got3.(*ImportCount)
	if !ok || cnt.Count == nil || *cnt.Count != 3 {
		t.Fatalf("count=%#v", got3)
	}
	if c3.ep.Path != "/assetservice/import/v1/task_count" || decodeBody(t, c3.ep)["classify"] != float64(1) {
		t.Fatalf("count 装配不符: path=%q body=%v", c3.ep.Path, decodeBody(t, c3.ep))
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := account()
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{Action: ActionLink, URL: "https://x"}, apierr.KindAuthentication},
		{"bad-url", id, Query{Action: ActionLink, URL: "http://x"}, apierr.KindInput},
		{"url-too-long", id, Query{Action: ActionLink, URL: "https://" + strings.Repeat("a", 8200)}, apierr.KindInput},
		{"empty-image", id, Query{Action: ActionSubmitImage, TaskSN: "s"}, apierr.KindInput},
		{"screenshot-no-list", id, Query{Action: ActionScreenshot, TaskSN: "s", Title: "t"}, apierr.KindInput},
		{"screenshot-empty-title", id, Query{Action: ActionScreenshot, TaskSN: "s", CloudListID: 1, Title: "  "}, apierr.KindInput},
		{"status-empty", id, Query{Action: ActionStatus}, apierr.KindInput},
		{"status-zero", id, Query{Action: ActionStatus, TaskIDs: []uint64{1, 0}}, apierr.KindInput},
		{"result-page-zero", id, Query{Action: ActionResult, CloudListID: 1, Page: 0, PageSize: 10}, apierr.KindInput},
		{"result-bad-page-size", id, Query{Action: ActionResult, CloudListID: 1, Page: 1, PageSize: 101}, apierr.KindInput},
		{"unknown-action", id, Query{Action: "bogus"}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedImportClient{}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
			if err == nil {
				t.Fatal("期望校验失败")
			}
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != tc.kind {
				t.Fatalf("kind 不符: %v", err)
			}
			if c.call != 0 {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}

func TestExecuteErrorTextNoCredentials(t *testing.T) {
	c := &recordedImportClient{err: apierr.New(apierr.KindTransport, "网络请求失败")}
	_, err := Execute(context.Background(), c, account(), Query{Action: ActionCount})
	if err == nil {
		t.Fatal("应透传传输错误")
	}
	for _, bad := range []string{"secret-token", "http://", "https://", "signature"} {
		if strings.Contains(err.Error(), bad) {
			t.Fatalf("错误文本泄露 %q: %q", bad, err.Error())
		}
	}
}
