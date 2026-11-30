// Command livecheck 是 S0 的真机冒烟工具：设备注册 → 二维码登录 → 8 个关键
// 端点真实请求。所有结论以「通过 / 失败 / 跳过 + 错误分类」输出，绝不打印
// token、签名 query 或音源 URL（含凭证）。
//
// 用法：
//
//	go run ./tools/livecheck -login            # 扫码登录，凭证落到 store（0600）
//	go run ./tools/livecheck -smoke            # 跑冒烟（默认）
//	go run ./tools/livecheck -smoke -q 晴天     # 指定搜索词
//	go run ./tools/livecheck -dir /tmp/echo-dev # 指定存储目录（默认用户配置目录）
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"probe/api/login_qr_check"
	"probe/api/login_qr_key"
	"probe/api/lyric"
	"probe/api/playback"
	"probe/api/playlist_detail"
	"probe/api/playlist_track_all_new"
	"probe/api/rank_list"
	"probe/api/rankcatalog"
	"probe/api/search"
	"probe/api/search_lyric"
	"probe/api/user_detail"
	"probe/api/user_playlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/services"
	"probe/store"
)

const stepTimeout = 25 * time.Second

func main() {
	login := flag.Bool("login", false, "二维码登录并把凭证写入 store")
	smoke := flag.Bool("smoke", false, "跑 8 个关键端点冒烟（默认）")
	keyword := flag.String("q", "晴天", "冒烟用的搜索关键词")
	dir := flag.String("dir", "", "存储目录（默认用户配置目录）")
	openQR := flag.Bool("open", true, "登录时自动打开二维码图片")
	full := flag.Bool("full", false, "附带 S4 新端点的只读验证（多 18 条链路）")
	writeCheck := flag.Bool("write", false, "P2 写操作验收（新建临时歌单，跑完即删）")
	flag.Parse()
	if *login && *smoke {
		fail("不能同时指定 -login 与 -smoke")
	}

	ctx := context.Background()
	client, err := apiutil.NewClient()
	if err != nil {
		fail("初始化 HTTP 客户端失败: %v", err)
	}
	st, err := store.Open(*dir)
	if err != nil {
		fail("%v", err)
	}

	// 1) 设备身份：首次运行会调 register_dev 换取 DFID。
	// 服务端风控可能对 status=1 的确认不分配身份（上游 register_dev.rs:1-2 已记载），
	// 此时按上游语义保持"未注册"，用临时身份继续——不伪造 DFID。
	_, err = services.LoadOrRegister(ctx, st, services.RegisterVia(client))
	if err != nil {
		var apiErr *apierr.ApiError
		if errors.As(err, &apiErr) && apiErr.Kind == apierr.KindDeviceRegistrationUnassigned {
			fmt.Println("提醒：设备服务本次未分配 DFID（风控），用临时身份继续；稍后可重跑 -login 重试注册")
		} else {
			fail("设备注册失败: %s", describe(err))
		}
	}
	device := loadDevice(st)
	id := identityWithCredentials(st, device)
	printIdentity(st, device, id)

	if *login {
		if err := runLogin(ctx, client, st, id, *openQR); err != nil {
			fail("%s", describe(err))
		}
		return
	}
	if !runSmoke(ctx, client, id, *keyword, *full, *writeCheck) {
		os.Exit(1)
	}
}

// ---------------- 登录 ----------------

func runLogin(ctx context.Context, client *apiutil.Client, st *store.Store, id apiutil.Identity, openQR bool) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	session, err := login_qr_key.Execute(ctx, client, id)
	if err != nil {
		return err
	}
	if session.Key == "" {
		return errors.New("二维码会话为空")
	}
	path, err := writeQRImage(session.ImageDataURL)
	if err != nil {
		return fmt.Errorf("二维码图片写入失败: %w", err)
	}
	fmt.Printf("二维码已保存: %s\n", path)
	if openQR {
		if err := openFile(path); err != nil {
			fmt.Printf("无法自动打开图片（请手动打开）: %v\n", err)
		}
	}
	fmt.Println("请用酷狗 App 扫码并确认…")

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	last := domain.QrLoginState("")
	for {
		select {
		case <-ctx.Done():
			return errors.New("等待扫码超时")
		case <-ticker.C:
		}
		status, err := login_qr_check.Execute(ctx, client, id, login_qr_check.Query{Key: session.Key})
		if err != nil {
			return err
		}
		if status.State != last {
			switch status.State {
			case domain.QrStateWaiting:
				fmt.Println("等待扫码…")
			case domain.QrStateScanned:
				fmt.Println("已扫码，等待手机端确认…")
			case domain.QrStateExpired:
				return errors.New("二维码已过期，请重新运行 -login")
			}
			last = status.State
		}
		if status.State != domain.QrStateAuthorized || status.Authorization == nil {
			continue
		}
		auth := status.Authorization
		creds := store.Credentials{
			UserID:      auth.UserID,
			Token:       auth.Token,
			Nickname:    auth.Nickname,
			AvatarURL:   auth.AvatarURL,
			SavedAtUnix: uint64(time.Now().Unix()),
		}
		if err := st.Write(store.CredentialsFile, creds, true); err != nil {
			return err
		}
		fmt.Printf("登录成功: %s (user %d)，凭证已保存（0600）\n", orDash(auth.Nickname), auth.UserID)
		return nil
	}
}

// writeQRImage 把 data URL 解成 PNG 写到用户缓存目录。
func writeQRImage(dataURL string) (string, error) {
	const marker = "base64,"
	index := strings.Index(dataURL, marker)
	if index < 0 {
		return "", errors.New("二维码不是 base64 data URL")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[index+len(marker):])
	if err != nil {
		return "", err
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "echo-music-go")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "login-qr.png")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func openFile(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

// ---------------- 冒烟 ----------------

func runSmoke(ctx context.Context, client *apiutil.Client, id apiutil.Identity, keyword string, full, writeCheck bool) bool {
	ok, failed := 0, 0
	run := func(name string, fn func(ctx context.Context) (string, error)) {
		started := time.Now()
		result, err := fn(ctx)
		elapsed := time.Since(started).Round(time.Millisecond)
		if err != nil {
			if skip, ok := err.(skipError); ok {
				fmt.Printf("[跳过] %-22s %8s  %s\n", name, elapsed, string(skip))
				return
			}
			failed++
			fmt.Printf("[失败] %-22s %8s  %s\n", name, elapsed, describe(err))
			return
		}
		ok++
		fmt.Printf("[通过] %-22s %8s  %s\n", name, elapsed, result)
	}

	var song *domain.SearchSong
	var candidates []search_lyric.Candidate

	run("search", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			results, err := search.ExecuteDTO(ctx, client, id, domain.SearchQuery{
				Keyword: keyword, Kind: domain.KindSong, Page: 1, PageSize: 30,
			})
			if err != nil {
				return "", err
			}
			page, ok := results.Value.(*domain.Page[domain.SearchSong])
			if !ok || results.Kind != domain.ResultsSongs {
				return "", fmt.Errorf("结果类型异常: %q", results.Kind)
			}
			if len(page.Items) == 0 {
				return "0 首（关键词可能过于生僻）", nil
			}
			song = &page.Items[0]
			return fmt.Sprintf("%d 首，首条《%s》", len(page.Items), song.Title), nil
		})
	})

	run("song_url_auth_merge", func(ctx context.Context) (string, error) {
		if song == nil {
			return "", errors.New("没有搜索样本")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			songID, err := strconv.ParseUint(song.ID, 10, 64)
			if err != nil {
				return "", errors.New("歌曲 ID 无效")
			}
			albumID, _ := strconv.ParseUint(song.AlbumID, 10, 64)
			src, err := playback.Resolve(ctx, client, id, domain.Query{
				Hash: song.Hash, SongID: songID, AlbumID: albumID,
				Quality: domain.QualityStandard, Effect: domain.EffectNone,
			})
			if err != nil {
				return "", err
			}
			if src == nil {
				return "", errors.New("音源为空")
			}
			// 只报数量：URL 自带 key/auth，绝不打印。
			return fmt.Sprintf("主链 %d 条 / 备份 %d 条", len(src.URLs), len(src.BackupURLs)), nil
		})
	})

	run("search_lyric", func(ctx context.Context) (string, error) {
		if song == nil {
			return "", errors.New("没有搜索样本")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			songID, _ := strconv.ParseUint(song.ID, 10, 64)
			var duration uint64
			if song.DurationMS != nil {
				duration = *song.DurationMS
			}
			list, err := search_lyric.Execute(ctx, client, id, search_lyric.Query{
				Hash: song.Hash, SongID: songID, DurationMS: duration,
			})
			if err != nil {
				return "", err
			}
			candidates = list
			return fmt.Sprintf("%d 个候选", len(list)), nil
		})
	})

	run("lyric", func(ctx context.Context) (string, error) {
		if len(candidates) == 0 {
			return "", errors.New("没有歌词候选")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			doc, err := lyric.Execute(ctx, client, id, lyric.Query{
				ID: candidates[0].SourceID, AccessKey: candidates[0].AccessKey,
			})
			if err != nil {
				return "", err
			}
			if doc == nil || doc.Content == "" {
				return "响应成功但没有歌词正文", nil
			}
			return fmt.Sprintf("format=%s 正文 %d 字节（base64）", orDash(doc.Format), len(doc.Content)), nil
		})
	})

	run("user_detail", func(ctx context.Context) (string, error) {
		if id.UserID == 0 {
			return "", skipError("未登录（先跑 -login）")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			profile, err := user_detail.Execute(ctx, client, id, user_detail.Query{})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("昵称 %s / uid %d", orDash(profile.Nickname), profile.ID), nil
		})
	})

	var playlists *user_playlist.UserPlaylists
	run("user_playlist", func(ctx context.Context) (string, error) {
		if id.UserID == 0 {
			return "", skipError("未登录（先跑 -login）")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			result, apiErr := user_playlist.Execute(ctx, client, id, user_playlist.Query{Page: 1, PageSize: 30})
			if apiErr != nil {
				return "", apiErr
			}
			playlists = result
			return fmt.Sprintf("%d 个歌单", len(result.Page.Items)), nil
		})
	})

	// 选曲目最多的歌单：空歌单无法证明曲目 DTO 解码正确。
	var detailTarget, tracksTarget *user_playlist.UserPlaylist
	if playlists != nil {
		for i := range playlists.Page.Items {
			item := &playlists.Page.Items[i]
			// 自建歌单优先：实测 2026-11-30，v4/get_list_all_file_v3 对"收藏"歌单
			// 返回 count=0（服务端限制），自建歌单能拿到完整曲目，验证力更强。
			better := func(current *user_playlist.UserPlaylist) bool {
				return current == nil || playlistScore(item) > playlistScore(current)
			}
			if item.GlobalID != "" && better(detailTarget) {
				detailTarget = item
			}
			if item.CloudListID != nil && *item.CloudListID != 0 && better(tracksTarget) {
				tracksTarget = item
			}
		}
	}

	run("playlist_detail", func(ctx context.Context) (string, error) {
		if detailTarget == nil {
			return "", errors.New("没有可用歌单样本")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			details, apiErr := playlist_detail.Execute(ctx, client, id, playlist_detail.Query{
				GlobalIDs: []string{detailTarget.GlobalID},
			})
			if apiErr != nil {
				return "", apiErr
			}
			if len(details) == 0 {
				return "0 条详情", nil
			}
			return fmt.Sprintf("《%s》 %s 首", details[0].Title, countText(details[0].SongCount)), nil
		})
	})

	run("playlist_track_all_new", func(ctx context.Context) (string, error) {
		if tracksTarget == nil {
			return "", errors.New("没有 cloud_list_id 样本")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			tracks, apiErr := playlist_track_all_new.Execute(ctx, client, id, playlist_track_all_new.Query{
				CloudListID: *tracksTarget.CloudListID, Page: 1, PageSize: 30,
			})
			if apiErr != nil {
				return "", apiErr
			}
			sample := ""
			if len(tracks.Page.Items) > 0 {
				sample = "，首条《" + tracks.Page.Items[0].Song.Title + "》"
			}
			return fmt.Sprintf("《%s》%d 首%s", tracksTarget.Title, len(tracks.Page.Items), sample), nil
		})
	})

	var ranks []rankcatalog.Rank
	run("rank_list", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			list, err := rank_list.Execute(ctx, client, id)
			if err != nil {
				return "", err
			}
			ranks = list
			return fmt.Sprintf("%d 个榜单", len(list)), nil
		})
	})

	if full {
		runS4(run, client, id, s4Samples{song: song, ranks: ranks, logged: id.UserID != 0})
	}
	if writeCheck {
		runWriteCheck(run, client, id, song)
	}

	fmt.Printf("\n汇总：通过 %d / 失败 %d\n", ok, failed)
	return failed == 0
}

func withTimeout(parent context.Context, fn func(context.Context) (string, error)) (string, error) {
	ctx, cancel := context.WithTimeout(parent, stepTimeout)
	defer cancel()
	return fn(ctx)
}

// ---------------- 身份与输出 ----------------

func loadDevice(st *store.Store) store.Device {
	var device store.Device
	found, err := st.Read(store.DeviceFile, &device)
	if err != nil || !found {
		fail("设备身份读取失败")
	}
	return device
}

func identityWithCredentials(st *store.Store, device store.Device) apiutil.Identity {
	var creds store.Credentials
	found, err := st.Read(store.CredentialsFile, &creds)
	if err != nil {
		fail("登录凭证读取失败: %v", err)
	}
	if !found {
		return services.IdentityOf(device, nil)
	}
	return services.IdentityOf(device, &creds)
}

func printIdentity(st *store.Store, device store.Device, id apiutil.Identity) {
	fmt.Printf("存储目录: %s\n", st.Dir())
	fmt.Printf("设备: guid=%s dfid=%s\n", device.GUID, mask(device.DFID))
	if id.UserID != 0 {
		var creds store.Credentials
		_, _ = st.Read(store.CredentialsFile, &creds)
		fmt.Printf("账号: %s (uid %d)\n\n", orDash(creds.Nickname), id.UserID)
	} else {
		fmt.Printf("账号: 未登录\n\n")
	}
}

// describe 只输出错误分类与安全文案；apierr 保证不含 URL/token/签名。
func describe(err error) string {
	if err == nil {
		return ""
	}
	return strings.SplitN(err.Error(), "\n", 2)[0]
}

func mask(value string) string {
	if value == "" {
		return "<空>"
	}
	if value == "-" {
		return "未注册"
	}
	if len(value) <= 8 {
		return value[:1] + "…"
	}
	return value[:6] + "…"
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

// playlistScore 让自建歌单排在收藏歌单之前，其余按曲目数排序。
func playlistScore(item *user_playlist.UserPlaylist) uint64 {
	score := songCount(item)
	if item.Kind == user_playlist.KindOwned {
		score += 1 << 40
	}
	return score
}

func songCount(item *user_playlist.UserPlaylist) uint64 {
	if item == nil || item.SongCount == nil {
		return 0
	}
	return *item.SongCount
}

func countText(n *uint64) string {
	if n == nil {
		return "?"
	}
	return strconv.FormatUint(*n, 10)
}

// skipError 表示该步缺少前置样本，不计入失败。
type skipError string

func (e skipError) Error() string { return string(e) }

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "livecheck: "+format+"\n", args...)
	os.Exit(2)
}
