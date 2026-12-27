package audioeffect

import (
	"testing"

	"probe/apierr"
)

func TestURLsNormalizesDedupsAndRejectsCredentials(t *testing.T) {
	got := urls(
		[]string{
			"http://a.test/x.wav",
			"https://a.test/x.wav", // dup after scheme upgrade
			"https://user:{{PASSWORD_test}}@b.test/y.wav",
			"ftp://c.test/z.wav",
			"",
			"not a url",
		},
		"https://d.test/primary.wav",
	)
	want := []string{"https://a.test/x.wav", "https://d.test/primary.wav"}
	if len(got) != len(want) {
		t.Fatalf("urls=%v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("urls[%d]=%q want %q (all=%v)", i, got[i], want[i], got)
		}
	}
}

func TestURLsAlwaysNonNil(t *testing.T) {
	if got := urls(nil, ""); got == nil || len(got) != 0 {
		t.Fatalf("urls(nil,\"\")=%v want empty non-nil", got)
	}
}

func TestCatalogAppliesOptionalAuthorizationOnlyWhenPresent(t *testing.T) {
	row := CatalogRow{ID: 17, Name: "n", Sound: "https://e.test/a.wav"}
	e := Catalog(row, "market")
	if e.UnavailableReason != nil {
		t.Fatalf("plain row should be available: %v", *e.UnavailableReason)
	}
	if e.ID != 17 || e.Source != "market" {
		t.Fatalf("base fields: %+v", e)
	}
	if len(e.SoundURLs) != 1 || e.SoundURLs[0] != "https://e.test/a.wav" {
		t.Fatalf("sound urls: %v", e.SoundURLs)
	}
	if e.Labels == nil {
		t.Fatal("labels must be non-nil")
	}

	for _, field := range []string{"privilege", "singer_privilege"} {
		p := uint32(1)
		r := CatalogRow{ID: 17, Name: "n"}
		if field == "privilege" {
			r.Privilege = &p
		} else {
			r.SingerPrivilege = &p
		}
		if Catalog(r, "market").UnavailableReason == nil {
			t.Fatalf("%s=1 should be unavailable", field)
		}
	}
}

func TestHeadphoneEffectUnlockSemantics(t *testing.T) {
	cases := []struct {
		name     string
		unlocked *uint32
		want     bool // want unavailable
	}{
		{"absent", nil, false},
		{"one", u32(1), false},
		{"zero", u32(0), true},
		{"two", u32(2), true},
	}
	for _, c := range cases {
		e := HeadphoneEffect(Headphone{Model: "M", ModelIcon: "https://i.test/{size}/x.png", IsUnlocked: c.unlocked, Sound: Sound{ID: 5753}})
		if (e.UnavailableReason != nil) != c.want {
			t.Fatalf("%s: unavailable=%v want %v", c.name, e.UnavailableReason != nil, c.want)
		}
		if e.Name != "M" {
			t.Fatalf("%s: name=%q", c.name, e.Name)
		}
		if c.unlocked == nil || *c.unlocked == 1 {
			if e.IconURL != "https://i.test/240/x.png" {
				t.Fatalf("%s: icon=%q", c.name, e.IconURL)
			}
		}
	}
}

func TestCatalogPageDecodesAndValidates(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"total":2,"data":[
		{"id":"5753","name":"live","sound":"https://a/x.wav","sound_bk":["http://b/y.wav"],"label":["流行"]},
		{"id":12,"name":"studio","privilege":1}
	]}`)
	page, err := CatalogPage(raw, 1, 20, "artist")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != 5753 || page.Items[0].Source != "artist" {
		t.Fatalf("items=%+v", page.Items)
	}
	if page.Total == nil || *page.Total != 2 {
		t.Fatalf("total=%v", page.Total)
	}
	if page.Items[1].UnavailableReason == nil {
		t.Fatal("privilege row should be unavailable")
	}
	if page.Page == nil || *page.Page != 1 || page.PageSize == nil || *page.PageSize != 20 {
		t.Fatalf("page meta: %+v", page)
	}
}

func TestCatalogPageBusinessError(t *testing.T) {
	raw := []byte(`{"status":2,"errcode":20001,"data":[]}`)
	_, err := CatalogPage(raw, 1, 20, "market")
	ae, ok := err.(*apierr.ApiError)
	if !ok || ae.Kind != apierr.KindBusiness || ae.Code == nil || *ae.Code != 20001 {
		t.Fatalf("err=%v", err)
	}
}

func TestCatalogPageEmptyData(t *testing.T) {
	page, err := CatalogPage([]byte(`{"status":1,"errcode":0}`), 1, 20, "artist")
	if err != nil {
		t.Fatal(err)
	}
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("items=%v", page.Items)
	}
}

func TestPaging(t *testing.T) {
	if err := Paging(1, 20); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]uint32{{0, 20}, {1, 0}, {1, 51}} {
		if err := Paging(c[0], c[1]); err == nil {
			t.Fatalf("paging%v should fail", c)
		}
	}
}

func u32(v uint32) *uint32 { return &v }
