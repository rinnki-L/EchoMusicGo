package main

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/apiutil"
	"probe/domain"
	"probe/player"
	"probe/services"
	"probe/store"
	appui "probe/ui"
)

// win 用 atomic.Pointer 发布/读取：WhenReady 内 Store，后台回调的 updater 里 Load。
// 普通指针在"后台 goroutine 读 + WhenReady 写"之间是无保护的数据竞争（审查 H1）。
var win atomic.Pointer[mygo.Window]

func main() {
	client, err := apiutil.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open("")
	if err != nil {
		log.Fatal(err)
	}
	lib, err := store.OpenLibrary(st.Dir())
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()

	p := player.New()

	// 设备身份：首次运行换取 DFID。服务端风控可能只确认不分配（上游
	// register_dev.rs:1-2 已记载），此时按上游语义保持临时身份继续，
	// 不伪造 DFID，也不阻塞启动。
	regCtx, cancelRegister := context.WithTimeout(context.Background(), 8*time.Second)
	if _, err := services.LoadOrRegister(regCtx, st, services.RegisterVia(client)); err != nil {
		log.Printf("设备注册未完成，本次用临时身份: %v", err)
	}
	cancelRegister()

	auth := services.NewAuth(st, client)
	library := services.NewLibrary(st, lib, client)
	discovery := services.NewDiscovery(st, client, nil)
	playback := services.NewPlayback(st, lib, client, p)
	queue := playback.Queue()

	// 后台回调改 UI 必须走 win.Update。窗口未就绪（含 Tester 无窗口）时
	// 直接执行 fn——此时调用方即 UI 线程，无并发问题。
	updater := func(fn func()) {
		if w := win.Load(); w != nil {
			w.Update(fn)
			return
		}
		fn()
	}

	// 自动续播：自然播完取队列下一首，取址成功才续；播放历史在这里补记
	// （自动续播不经过 PlaybackService.Play）。
	p.SetNext(func(ctx context.Context) (player.Source, bool, error) {
		song, ok := queue.Next()
		if !ok {
			return player.Source{}, false, nil
		}
		if err := playback.RecordPlay(song.ID); err != nil {
			log.Printf("写入播放历史失败: %v", err)
		}
		src, err := playback.Resolve(ctx, song)
		if err != nil {
			return player.Source{}, false, err
		}
		return src, true, nil
	})

	// 搜索每次重新合成身份：登录后必须用新凭证，不能沿用启动时的匿名快照。
	search := func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, err
		}
		return services.SearchFunc(client, id)(ctx, keyword)
	}

	app := appui.NewShell(appui.ShellDeps{
		Search: search,
		Play:   playback.Play,
		Preload: func(ctx context.Context, song domain.SearchSong) error {
			src, err := playback.Resolve(ctx, song)
			if err != nil {
				return err
			}
			return p.Preload(ctx, src)
		},
		Queue:  queue,
		Player: p,
		Ranks:  discovery.Ranks,
		DailyRecommend: func(ctx context.Context) ([]domain.SearchSong, error) {
			daily, err := discovery.DailyRecommendations(ctx)
			if err != nil {
				return nil, err
			}
			if daily == nil {
				return nil, nil
			}
			out := make([]domain.SearchSong, 0, len(daily.Songs))
			for _, song := range daily.Songs {
				out = append(out, domain.SearchSong{SongSummary: song.SongSummary})
			}
			return out, nil
		},
		TopPlaylists: func(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
			// 660 是「推荐」分类；分类值非法时 api 层会返回 input 错误。
			return discovery.TopPlaylists(ctx, "660")
		},
		MyPlaylists: func(ctx context.Context) ([]appui.PlaylistRow, error) {
			playlists, err := library.Playlists(ctx)
			if err != nil {
				return nil, err
			}
			rows := make([]appui.PlaylistRow, 0, len(playlists))
			for _, item := range playlists {
				if item.CloudListID == nil {
					continue
				}
				row := appui.PlaylistRow{
					CloudListID: *item.CloudListID,
					Title:       item.Title,
					CoverURL:    item.CoverURL,
					Kind:        string(item.Kind),
				}
				if item.SongCount != nil {
					row.SongCount = int(*item.SongCount)
				}
				rows = append(rows, row)
			}
			return rows, nil
		},
		PlaylistTracks: func(ctx context.Context, cloudListID uint64) ([]domain.SearchSong, error) {
			songs, err := library.PlaylistTracks(ctx, cloudListID)
			if err != nil {
				return nil, err
			}
			out := make([]domain.SearchSong, 0, len(songs))
			for _, song := range songs {
				out = append(out, services.SongFromSummary(song))
			}
			return out, nil
		},
		Login: appui.LoginDeps{
			Start: func(ctx context.Context) (string, string, error) {
				session, err := auth.Start(ctx)
				if err != nil {
					return "", "", err
				}
				if session == nil {
					return "", "", nil
				}
				return session.Key, session.ImageDataURL, nil
			},
			Poll: func(ctx context.Context, key string) (domain.QrLoginStatus, error) {
				status, err := auth.Poll(ctx, key)
				if status == nil {
					return domain.QrLoginStatus{}, err
				}
				return *status, err
			},
			Logout: auth.Logout,
			CurrentUser: func() (string, bool) {
				creds, found, err := auth.Credentials()
				if err != nil || !found {
					return "", false
				}
				return creds.Nickname, creds.UserID != 0
			},
		},
		LoadVolume: func() (float64, error) {
			prefs, err := store.LoadPreferences(st)
			return prefs.Volume, err
		},
		SaveVolume: func(volume float64) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.Volume = volume
			return store.SavePreferences(st, prefs)
		},
		Update: updater,
	})

	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "echo-music-go",
			Width:     1100,
			Height:    720,
			MinWidth:  640,
			MinHeight: 480,
			StateKey:  "main",
			Content:   mygoui.View(appui.ShellView(app)),
		})
		win.Store(w)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
