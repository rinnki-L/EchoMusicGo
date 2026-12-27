package services

import (
	"context"
	"os"
	"testing"

	"probe/apiutil"
)

// effectsFakeClient 记录请求并返回预设响应，同时满足普通与 clear_defaults 传输。
type effectsFakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
	usedClear []bool
}

func (f *effectsFakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	f.usedClear = append(f.usedClear, false)
	return f.raw, nil
}

func (f *effectsFakeClient) RequestClearDefaults(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	f.usedClear = append(f.usedClear, true)
	return f.raw, nil
}

func TestEffectsCatalogDelegation(t *testing.T) {
	st := openStore(t)

	artist := `{"status":1,"errcode":0,"total":1,"data":[{"id":9,"name":"a","sound":"https://a/x.wav"}]}`
	c := &effectsFakeClient{raw: []byte(artist)}
	page, err := NewEffects(st, c, nil).Artist(context.Background(), 1, 20)
	if err != nil || len(page.Items) != 1 || page.Items[0].Source != "artist" {
		t.Fatalf("artist: %+v %v", page, err)
	}
	if !c.usedClear[0] || c.endpoints[0].Origin != apiutil.OriginEffectsCatalog || c.endpoints[0].Path != "/api/v3/sound/list" {
		t.Fatalf("artist request: %+v clear=%v", c.endpoints[0], c.usedClear[0])
	}

	brand := `{"status":1,"errcode":0,"data":{"total":1,"list":[{"brand_id":77,"brand":"Sony"}]}}`
	c = &effectsFakeClient{raw: []byte(brand)}
	bp, err := NewEffects(st, c, nil).Brand(context.Background(), 1, 20)
	if err != nil || len(bp.Items) != 1 || bp.Items[0].ID != 77 {
		t.Fatalf("brand: %+v %v", bp, err)
	}
	if c.endpoints[0].Path != "/api/v5/earphone/get_brand" {
		t.Fatalf("brand path: %+v", c.endpoints[0])
	}

	models := `{"status":1,"errcode":0,"data":{"total":1,"list":[{"model":"M","is_unlocked":1,"sound":{"id":5753}}]}}`
	c = &effectsFakeClient{raw: []byte(models)}
	mp, err := NewEffects(st, c, nil).BrandModels(context.Background(), 77, 1, 20)
	if err != nil || len(mp.Items) != 1 || mp.Items[0].ID != 5753 || mp.Items[0].Source != "headphone" {
		t.Fatalf("models: %+v %v", mp, err)
	}
	if c.endpoints[0].Path != "/api/v5/earphone/get_model" || c.endpoints[0].Params["brand_id"] != "77" {
		t.Fatalf("models request: %+v", c.endpoints[0])
	}

	match := `{"status":1,"errcode":0,"data":{"common":{"model":"Buds","is_unlocked":1,"sound":{"id":77}}}}`
	c = &effectsFakeClient{raw: []byte(match)}
	me, err := NewEffects(st, c, nil).Match(context.Background())
	if err != nil || me == nil || me.ID != 77 {
		t.Fatalf("match: %+v %v", me, err)
	}
	if c.endpoints[0].Path != "/api/v5/earphone/match" {
		t.Fatalf("match path: %+v", c.endpoints[0])
	}

	market := `{"status":1,"errcode":0,"total":1,"data":[{"id":3,"name":"m"}]}`
	c = &effectsFakeClient{raw: []byte(market)}
	gp, err := NewEffects(st, c, nil).Market(context.Background(), 1, 30, 3)
	if err != nil || len(gp.Items) != 1 || gp.Items[0].Source != "market" {
		t.Fatalf("market: %+v %v", gp, err)
	}
	if c.usedClear[0] || c.endpoints[0].Origin != apiutil.OriginGateway || c.endpoints[0].Path != "/ocean/v6/sound/list" || c.endpoints[0].Params["sort"] != "3" {
		t.Fatalf("market request: %+v clear=%v", c.endpoints[0], c.usedClear[0])
	}
}

func TestEffectsDownloadAndManage(t *testing.T) {
	st := openStore(t)
	payloads := map[string][]byte{
		"https://cddn.test/ir.wav":  {1, 2, 3},
		"https://cddn.test/eff.vpf": {4, 5, 6, 7},
	}
	fetch := func(_ context.Context, u string) ([]byte, error) { return payloads[u], nil }
	svc := NewEffects(st, &effectsFakeClient{}, fetch)

	rec, err := svc.Download(context.Background(), EffectDownloadRequest{
		ID: 42, Name: "Live Room", Source: "artist", Author: "creator",
		SoundURLs: []string{"https://cddn.test/ir.wav"},
		VPFURLs:   []string{"https://cddn.test/eff.vpf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec.SoundPath == "" || rec.VPFPath == "" || rec.SizeBytes != 7 {
		t.Fatalf("record: %+v", rec)
	}
	if b, err := os.ReadFile(rec.SoundPath); err != nil || len(b) != 3 {
		t.Fatalf("sound file: %v %v", b, err)
	}
	if b, err := os.ReadFile(rec.VPFPath); err != nil || len(b) != 4 {
		t.Fatalf("vpf file: %v %v", b, err)
	}

	list, err := svc.Downloaded()
	if err != nil || len(list) != 1 || list[0].ID != 42 {
		t.Fatalf("downloaded: %+v %v", list, err)
	}

	// 重复下载同 ID 覆盖，不产生两条记录。
	if _, err := svc.Download(context.Background(), EffectDownloadRequest{ID: 42, Name: "Live Room", SoundURLs: []string{"https://cddn.test/ir.wav"}}); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.Downloaded()
	if len(list) != 1 || list[0].VPFPath != "" {
		t.Fatalf("overwrite should replace, got %+v", list)
	}

	if err := svc.Delete(42); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.Downloaded()
	if len(list) != 0 {
		t.Fatalf("after delete: %+v", list)
	}
}

func TestEffectsDownloadRejectsBadInput(t *testing.T) {
	st := openStore(t)
	svc := NewEffects(st, &effectsFakeClient{}, func(context.Context, string) ([]byte, error) { return nil, nil })
	if _, err := svc.Download(context.Background(), EffectDownloadRequest{ID: 0}); err == nil {
		t.Fatal("id=0 should fail")
	}
	if _, err := svc.Download(context.Background(), EffectDownloadRequest{ID: 1}); err == nil {
		t.Fatal("no urls should fail")
	}
	// fetch=nil → unsupported.
	svc2 := NewEffects(st, &effectsFakeClient{}, nil)
	if _, err := svc2.Download(context.Background(), EffectDownloadRequest{ID: 1, SoundURLs: []string{"https://x/y.wav"}}); err == nil {
		t.Fatal("nil fetcher should fail")
	}
}

func TestEffectFileStemSanitizes(t *testing.T) {
	got := effectFileStem(7, "../../etc/passwd")
	if got != "7-passwd" && got != "7-etc_passwd" {
		t.Fatalf("stem=%q", got)
	}
	if effectFileStem(8, "") != "8-effect" {
		t.Fatalf("empty name stem=%q", effectFileStem(8, ""))
	}
}
