package services

import (
	"strings"
	"testing"
)

type fakeCopier struct{ text string }

func (f *fakeCopier) WriteText(text string) error { f.text = text; return nil }

func TestShareAppAndWebURL(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef"
	target := NewSongShareTarget(strings.ToUpper(hash), 42, 99)
	app := ShareAppURL(target)
	if !strings.HasPrefix(app, "echomusic://song/"+hash) {
		t.Fatalf("app url = %q", app)
	}
	if !strings.Contains(app, "albumId=42") || !strings.Contains(app, "albumAudioId=99") {
		t.Fatalf("app url 缺少 albumId/albumAudioId: %q", app)
	}
	web := ShareWebURL(target)
	if !strings.HasPrefix(web, shareBase+"?target=") {
		t.Fatalf("带 query 的 web url 应使用 target 参数: %q", web)
	}
}

func TestShareWebURLNoQuery(t *testing.T) {
	target := ShareTarget{Type: ShareResourceAlbum, ID: "123"}
	web := ShareWebURL(target)
	if web != shareBase+"?id=123&type=album" {
		t.Fatalf("web url = %q", web)
	}
}

func TestShareTextLayout(t *testing.T) {
	target := ShareTarget{Type: ShareResourceArtist, ID: "88"}
	text := ShareText(target, "周杰伦", "小明")
	want := "小明 给你分享了歌手「周杰伦」，快去看看吧\n" + shareBase + "?id=88&type=artist"
	if text != want {
		t.Fatalf("share text =\n%q\nwant\n%q", text, want)
	}
	// 缺省昵称回落 EchoMusic，缺省标题省略书名号。
	text = ShareText(target, "", "")
	if !strings.HasPrefix(text, "EchoMusic 给你分享了歌手，快去看看吧") {
		t.Fatalf("默认昵称/无标题文案错误: %q", text)
	}
}

func TestShareInvalidTarget(t *testing.T) {
	if got := ShareAppURL(ShareTarget{Type: ShareResourceSong, ID: "nothex"}); got != "" {
		t.Fatalf("非十六进制歌曲 ID 应无效，得到 %q", got)
	}
	if got := ShareAppURL(ShareTarget{Type: ShareResourceAlbum, ID: ""}); got != "" {
		t.Fatalf("空 ID 应无效")
	}
	if got := ShareText(ShareTarget{Type: ShareResourceAlbum, ID: ""}, "x", ""); got != "" {
		t.Fatalf("无效目标文案应为空")
	}
}

func TestParseShareRoundTrip(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef"
	cases := []ShareTarget{
		NewSongShareTarget(hash, 42, 99),
		{Type: ShareResourceAlbum, ID: "123"},
		{Type: ShareResourceArtist, ID: "88"},
		{Type: ShareResourcePlaylist, ID: "collection_3_1_2_0"},
		NewRoomShareTarget("room-1", "一起听"),
	}
	for _, target := range cases {
		// 深链解析
		app := ShareAppURL(target)
		got, ok := ParseShareTarget(app)
		if !ok {
			t.Fatalf("%s 深链解析失败: %q", target.Type, app)
		}
		if got.Type != target.Type || got.ID != target.ID {
			t.Fatalf("%s 深链解析结果 = %+v, want %+v", target.Type, got, target)
		}
		// web 链接解析
		web := ShareWebURL(target)
		got, ok = ParseShareTarget(web)
		if !ok || got.Type != target.Type || got.ID != target.ID {
			t.Fatalf("%s web 解析失败: %q -> %+v ok=%v", target.Type, web, got, ok)
		}
		// 分享文案里提取
		text := ShareText(target, "标题", "某人")
		got, ok = ParseShareTarget(text)
		if !ok || got.Type != target.Type || got.ID != target.ID {
			t.Fatalf("%s 文案解析失败: %q -> %+v ok=%v", target.Type, text, got, ok)
		}
	}
}

func TestParseShareRejectsGarbage(t *testing.T) {
	if _, ok := ParseShareTarget("随便一段没有链接的文本"); ok {
		t.Fatal("无链接文本不应解析成功")
	}
	if _, ok := ParseShareTarget("echomusicnext://song/nothex"); ok {
		t.Fatal("非法歌曲 ID 不应解析成功")
	}
	if _, ok := ParseShareTarget("https://evil.example.com/share/?type=album&id=1"); ok {
		t.Fatal("未知 host 不应解析成功")
	}
	// nested target 只接受本应用 scheme，不能借 web 链接塞任意 URL。
	for _, nested := range []string{
		"https://hoowhoami.github.io/EchoMusicNext/share/?target=https://evil.example.com/song/abc",
		"https://hoowhoami.github.io/EchoMusicNext/share/?target=javascript:alert(1)",
		"https://hoowhoami.github.io/EchoMusicNext/share/?target=ftp://evil.example.com/album/1",
		"https://hoowhoami.github.io/EchoMusicNext/share/?target=echomusic%3A%2F%2Falbum%2F1%23frag",
	} {
		if _, ok := ParseShareTarget(nested); ok {
			t.Fatalf("非法 nested target 不应解析成功: %s", nested)
		}
	}
}

// app 深链的 query 按百分号编码解析：+ 保持字面量；web 落地页才按表单把 + 当空格。
func TestParseShareQueryPlusSemantics(t *testing.T) {
	plusURL := "echomusic://listen-together/room-1?roomName=a+b"
	got, ok := ParseShareTarget(plusURL)
	if !ok || got.Query["roomName"] != "a+b" {
		t.Fatalf("app 深链 + 应保持字面量: %+v ok=%v", got, ok)
	}
	web := shareBase + "?target=" + percentEncode(plusURL)
	got, ok = ParseShareTarget(web)
	if !ok || got.Query["roomName"] != "a+b" {
		t.Fatalf("web 嵌套深链解析结果: %+v ok=%v", got, ok)
	}
	// 兼容旧 echomusicnext 深链。
	legacy := "echomusicnext://album/123?albumId=9"
	got, ok = ParseShareTarget(legacy)
	if !ok || got.Type != ShareResourceAlbum || got.ID != "123" {
		t.Fatalf("旧 echomusicnext 深链应兼容: %+v ok=%v", got, ok)
	}
}

func TestShareServiceCopy(t *testing.T) {
	clip := &fakeCopier{}
	svc := NewShare(clip, func() string { return "阿强" })
	text, err := svc.Copy(ShareTarget{Type: ShareResourceAlbum, ID: "9"}, "专辑名")
	if err != nil {
		t.Fatalf("copy err: %v", err)
	}
	if clip.text != text {
		t.Fatalf("剪贴板内容与返回文本不一致")
	}
	if !strings.Contains(text, "阿强 给你分享了专辑「专辑名」") {
		t.Fatalf("分享文案缺少昵称/标题: %q", text)
	}
	if _, err := svc.Copy(ShareTarget{Type: ShareResourceAlbum, ID: ""}, ""); err == nil {
		t.Fatal("无效目标应返回错误")
	}
}
