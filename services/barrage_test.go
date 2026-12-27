package services

import (
	"context"
	"errors"
	"testing"

	"probe/apiutil"
)

type fakeBarrageClient struct {
	responses [][]byte
	calls     []apiutil.Endpoint
	err       error
}

func (f *fakeBarrageClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls = append(f.calls, ep)
	if f.err != nil {
		return nil, f.err
	}
	i := len(f.calls) - 1
	if i >= len(f.responses) {
		return nil, errors.New("unexpected extra call")
	}
	return f.responses[i], nil
}

func (f *fakeBarrageClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	return f.RequestEndpoint(context.Background(), apiutil.Identity{}, ep)
}

func TestBarrageReady(t *testing.T) {
	if _, err := NewBarrage(nil, &fakeBarrageClient{}).Song(context.Background(), "h"); err == nil {
		t.Fatal("缺存储应报错")
	}
	if _, err := NewBarrage(loggedInStore(t), nil).Song(context.Background(), "h"); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

func TestBarrageSongMapsAndFilters(t *testing.T) {
	raw := []byte(`{"status":1,"err_code":0,"childrenid":"154262","current_page":1,"count":2767,"list":[
		{"id":"c1","user_id":"900001","content":"  我的弹幕  "},
		{"id":"c2","user_id":"42","content":"别人的"},
		{"id":"c3","user_id":"42","content":"   "}]}`)
	c := &fakeBarrageClient{responses: [][]byte{raw}}
	page, err := NewBarrage(loggedInStore(t), c).Song(context.Background(), "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if page.ResourceID != "154262" || page.Total != 2767 {
		t.Fatalf("page=%+v", page)
	}
	if len(page.Comments) != 2 {
		t.Fatalf("空文本应被过滤，实际 %d 条：%+v", len(page.Comments), page.Comments)
	}
	if page.Comments[0].Content != "我的弹幕" || !page.Comments[0].Mine {
		t.Fatalf("首条=%+v", page.Comments[0])
	}
	if page.Comments[1].Mine {
		t.Fatalf("非本人弹幕被标 Mine：%+v", page.Comments[1])
	}
	ep := c.calls[0]
	if ep.Path != "/index.php" || ep.Params["pagesize"] != "100" || ep.Params["p"] != "1" {
		t.Fatalf("endpoint=%+v params=%v", ep, ep.Params)
	}
}

func TestBarrageVideoUsesVideoPool(t *testing.T) {
	raw := []byte(`{"status":1,"err_code":0,"childrenid":"777","total":2,"list":[{"id":"c1","user_id":"42","content":"MV 弹幕"}]}`)
	c := &fakeBarrageClient{responses: [][]byte{raw}}
	page, err := NewBarrage(loggedInStore(t), c).Video(context.Background(), "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if page.ResourceID != "777" || len(page.Comments) != 1 {
		t.Fatalf("page=%+v", page)
	}
	if got := c.calls[0].Params["code"]; got != "db3664c219a6e350b00ab08d7f723a79" {
		t.Fatalf("video code=%q", got)
	}
}

func TestBarrageSendDelegates(t *testing.T) {
	c := &fakeBarrageClient{responses: [][]byte{
		[]byte(`{"status":1,"err_code":0,"childrenid":"1","list":[]}`),
		[]byte(`{"status":1,"err_code":0}`),
		[]byte(`{"status":1,"err_code":0,"childrenid":"2","list":[]}`),
		[]byte(`{"status":1,"err_code":0}`),
	}}
	svc := NewBarrage(loggedInStore(t), c)
	if ack, err := svc.SendSong(context.Background(), "0123456789abcdef0123456789abcdef", "歌名", "hi"); err != nil || ack == nil || !ack.Accepted {
		t.Fatalf("SendSong ack=%+v err=%v", ack, err)
	}
	if ack, err := svc.SendVideo(context.Background(), "0123456789abcdef0123456789abcdef", "MV", "hi"); err != nil || ack == nil || !ack.Accepted {
		t.Fatalf("SendVideo ack=%+v err=%v", ack, err)
	}
	if len(c.calls) != 4 {
		t.Fatalf("调用次数=%d，期望 4", len(c.calls))
	}
	if c.calls[1].Params["code"] != "articulossong" || c.calls[1].Params["r"] != "commentsv3/add" {
		t.Fatalf("song send=%+v", c.calls[1])
	}
	if c.calls[3].Params["r"] != "comments/addcomment" {
		t.Fatalf("video send=%+v", c.calls[3])
	}
}

func TestBarrageTransportError(t *testing.T) {
	c := &fakeBarrageClient{err: errors.New("boom")}
	if _, err := NewBarrage(loggedInStore(t), c).Song(context.Background(), "0123456789abcdef0123456789abcdef"); err == nil {
		t.Fatal("传输错误应上抛")
	}
}
