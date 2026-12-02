package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"
	mygovideo "github.com/egoist/mygo/ui/video"

	"probe/api/comment"
	"probe/api/import_playlist"
	"probe/api/playlist_sort"
	"probe/api/playlist_update"
	"probe/api/playlistcard"
	"probe/api/user_video_collect"
	"probe/apiutil"
	"probe/domain"
	"probe/internal/version"
	"probe/player"
	"probe/services"
	"probe/store"
	appui "probe/ui"
)

// trayIcon 是任务栏/菜单栏图标（由 resources/icon.webp 转出的 32×32 PNG）。
//
//go:embed resources/tray-icon.png
var trayIcon []byte

// windowRegistry 保存所有已创建的窗口，updater 需要把重绘送到每一个。
type windowRegistry struct {
	mu   sync.Mutex
	list []*mygo.Window
}

var wins windowRegistry

// 全局快捷键注册结果：WhenReady 里注册后写入，设置页读取（冲突提示）。
var (
	globalShortcutMu    sync.Mutex
	globalShortcutInfos []appui.ShortcutInfo
)

func (w *windowRegistry) add(win *mygo.Window) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.list = append(w.list, win)
}

// toggleFullscreen 切换第一个存活窗口的全屏（MyGo 公开 Window.ToggleFullScreen）。
func (w *windowRegistry) toggleFullscreen() {
	w.mu.Lock()
	list := append([]*mygo.Window(nil), w.list...)
	w.mu.Unlock()
	for _, win := range list {
		if win != nil && !win.IsDestroyed() {
			win.ToggleFullScreen()
			return
		}
	}
}

func (w *windowRegistry) update(fn func()) {
	w.mu.Lock()
	list := append([]*mygo.Window(nil), w.list...)
	w.mu.Unlock()
	for _, win := range list {
		if win != nil && !win.IsDestroyed() {
			win.Update(fn)
			return // 一次 Update 即可：所有窗口共享同一个视图状态，各自会重绘。
		}
	}
	fn()
}

var mainWin atomic.Pointer[mygo.Window]

// quitting 标记「已经在退出」：此后主窗的 OnClose 不再拦截，让默认动作
// 销毁窗口；退出被取消时（OnQuitCanceled）复位，否则以后关窗就再也留不住。
var quitting atomic.Bool

// trayAvailable 记录托盘是否真的建起来了。没有托盘就没有「留在托盘」，
// 关闭偏好必须降级为「关闭即退出」，否则窗口会藏进一个不存在的地方。
var trayAvailable atomic.Bool

// trayPtr 供退出时销毁图标（进程结束时部分桌面环境会留下残影）。
var trayPtr atomic.Pointer[mygo.Tray]

// mainWindowOptions 为自绘标题栏挑选各平台最合适的窗口选项。
//
// 目标是三平台都只有一个标题栏、都能拖动/双击最大化、都能从边缘缩放：
//
//   - Windows / macOS：TitleBarStyle=HiddenInset + HideWindowButtons=true。
//     系统只隐藏按钮，保留阴影、圆角与四边（含顶边）的缩放边缘
//     （mygo window.go:123-130），Windows 11 的自绘最大化按钮还能拿到
//     snap layouts（Element.MaximizeButton）。
//
//   - Linux：KDE/KWin 这类「偏好服务端装饰」的合成器会为自己的窗口保留
//     标题栏；HideWindowButtons 只藏 GTK 按钮，系统标题栏仍在，结果就是
//     系统标题栏 + 自绘标题栏重复（2026-12-01 本机 KDE Wayland 实测，见
//     /tmp/opencode/ui-phase2-duplicate.png）。所以 Linux 改走 MyGo 的
//     Frameless：它在 Wayland 上向合成器声明 CSD（public API，不调用
//     internal/linux），由 GTK 画阴影、边框和缩放边缘；X11 下拖动/双击
//     最大化同样由 DragWindow 负责。
//
//     v0.10.0 里这是真限制，不是用法问题。上游已修未发版：PR #2154
//     （https://github.com/egoist/mygo/pull/2154，修 issue #2153）让偏好
//     服务端装饰的合成器也能隐藏系统标题栏。发版后可重估 Linux 这条分支：
//     改用 TitleBarHiddenInset + HideWindowButtons + GTK 原生窗口按钮
//     （Theme.SetGTKCSS 调 button.titlebutton），换取系统阴影、圆角与
//     四边（含顶边）缩放边缘，Frameless 只留作旧版回退。
//
// 两条分支都只用 mygo.WindowOptions 的公开字段，ui 层与平台代码零耦合。
func mainWindowOptions(content mygo.Content) mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:     "echo-music-go",
		Width:     1100,
		Height:    720,
		MinWidth:  640,
		MinHeight: 480,
		StateKey:  "main",
		Content:   content,
	}
	if runtime.GOOS == "linux" {
		// 不能同时设 TitleBarStyle：Linux 上「隐藏标题栏 + 合成器服务端
		// 装饰」会保留合成器标题栏，正是要避免的重复。
		opts.Frameless = true
		return opts
	}
	opts.TitleBarStyle = mygo.TitleBarHiddenInset
	opts.HideWindowButtons = true
	opts.TitleBarHeight = 46 // 与 ui.titleBarHeight 一致
	return opts
}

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

	// 系统媒体控制（MPRIS/SMTC/MPNowPlaying）：更新系统媒体面板并接收媒体键。
	mediaCtl := services.NewMediaControl()
	updateNowPlaying := func(song domain.SearchSong) {
		if mediaCtl == nil {
			return
		}
		names := make([]string, 0, len(song.Artists))
		for _, a := range song.Artists {
			if a.Name != "" {
				names = append(names, a.Name)
			}
		}
		album := ""
		if song.AlbumTitle != nil {
			album = *song.AlbumTitle
		}
		var dur time.Duration
		if song.DurationMS != nil {
			dur = time.Duration(*song.DurationMS) * time.Millisecond
		}
		mediaCtl.SetTrack(song.Title, strings.Join(names, "、"), album, dur)
	}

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
	lyrics := services.NewLyrics(st, client)
	searchSvc := services.NewSearch(st, client)
	history := services.NewHistory(lib)
	album := services.NewAlbum(st, client)
	artist := services.NewArtist(st, client)
	personalFM := services.NewPersonalFM(st, client)
	playlistWrite := services.NewPlaylistWrite(st, client)
	favorite := services.NewFavoriteService(library, playlistWrite)
	loginMethods := services.NewLoginMethods(st, client)
	commentWrite := services.NewCommentWrite(st, client)
	videoSvc := services.NewVideo(st, client)
	updateSvc := services.NewUpdate()
	cloud := services.NewCloud(st, client)
	// 无入口端点接线的服务层：账号资料 / 云端历史 / 歌手分类 / 歌曲资料。
	account := services.NewAccount(st, client)
	// B1：会员 / 资产（批量会员 / 已购 / 等级 / 等级榜 + 等级时长上报）。
	asset := services.NewAsset(st, client)
	cloudHistory := services.NewCloudHistory(st, client)
	artistDirectory := services.NewArtistDirectory(st, client)
	songInfo := services.NewSongInfo(st, client)
	// 方向 B：账号安全与资料管理（设备列表/踢线/资料编辑/头像）。
	accountSecurity := services.NewAccountSecurity(st, client)
	queue := playback.Queue()

	// 听歌时长上报：逐秒采样播放位置，累计满 60 秒时按上游 ListeningReporter
	// 的账本语义（先 GET 基准、再写 60 秒，不确定结果不重放）上报一次。
	// 未登录/暂停时只复位采样点，不发请求。
	reporter := services.NewListeningReporter(st, client)
	// 听歌事件上报（CSCC start/end）：与上面等级账本相互独立。
	listenReport := services.NewListenReport(st, client)
	var reportMixID uint64
	var reportDurMS uint64
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if p.Playing() && p.Duration() > 0 {
				reporter.Tick(true, true, int64(p.Position()/time.Millisecond), 1)
			} else {
				reporter.Tick(false, false, 0, 1)
			}
		}
	}()

	// 播放历史只存 song_id，最近播放页要显示歌名/歌手/封面，因此在开始播放时
	// 把歌曲元数据一并写进 SQLite 的 songs 缓存表（下次读历史即可关联）。
	// 缓存写入是辅助数据，失败只记日志，不影响播放。
	cachePlayedSong := func(song domain.SearchSong) {
		if err := lib.UpsertSongs([]domain.SongSummary{song.SongSummary}); err != nil {
			log.Printf("缓存播放歌曲元数据失败: %v", err)
		}
	}

	// 后台回调改 UI 必须走 windows.update。窗口未就绪（含 Tester 无窗口）时
	// 直接执行 fn——此时调用方即 UI 线程，无并发问题。
	updater := func(fn func()) { wins.update(fn) }

	// 自动续播：自然播完取队列下一首，取址成功才续；播放历史在这里补记
	// （自动续播不经过 PlaybackService.Play）。
	p.SetNext(func(ctx context.Context) (player.Source, bool, error) {
		song, ok := queue.Next()
		if !ok {
			return player.Source{}, false, nil
		}
		cachePlayedSong(song)
		if err := playback.RecordPlay(song.ID); err != nil {
			log.Printf("写入播放历史失败: %v", err)
		}
		src, err := playback.Resolve(ctx, song)
		if err != nil {
			return player.Source{}, false, err
		}
		updateNowPlaying(song)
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
	// 分页搜索：带上 page/pageSize，返回是否还有更多；搜索页「加载更多」用。
	searchPage := func(ctx context.Context, keyword string, page, pageSize uint32) ([]domain.SearchSong, bool, error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, false, err
		}
		return services.SearchPageFunc(client, id)(ctx, keyword, page, pageSize)
	}

	// ---- 窗口：主窗口 / 迷你播放器 / 桌面歌词 ----
	var app *appui.Shell
	var winMu sync.Mutex
	var miniWin, lyricWin *mygo.Window
	// newMainWindow 由 WhenReady 里赋值（建窗需要 App 就绪）；showMain 用它
	// 在窗口被销毁后重建。nil 表示还没就绪，此时静默返回即可。
	var newMainWindow func()

	showMain := func() {
		if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
			// 最小化状态 Show 不会还原，先 Restore；隐藏（关闭到托盘）时
			// Restore 是空操作。顺序固定为 Restore → Show → Focus，
			// 不能反着来，否则窗口可能已经可见但仍在最小化。
			if w.IsMinimized() {
				w.Restore()
			}
			w.Show()
			w.Focus()
			return
		}
		// 主窗被销毁（只可能发生在退出被取消之后）：重建一个并重新挂
		// 上同一份 Shell 状态，页/队列/播放器都不随窗口走，所以不丢。
		if create := newMainWindow; create != nil {
			create()
		}
	}

	toggleMini := func() {
		winMu.Lock()
		defer winMu.Unlock()
		created := false
		if miniWin == nil {
			created = true
			mx, my := placeWindow(miniWidth, miniHeight, anchorBottomRight)
			miniWin = mygo.NewWindow(mygo.WindowOptions{
				Title:          "echo-music-go mini",
				Width:          miniWidth,
				Height:         miniHeight,
				UseContentSize: true,
				Frameless:      true,
				X:              mx, Y: my,
				DisableResize: true,
				AlwaysOnTop:   true,
				SkipTaskbar:   true, // 与歌词窗一致：Wayland 下只有 overlay 层能真正置顶
				Content:       mygoui.View(appui.MiniView(app)),
			})
			wins.add(miniWin)
		}
		// NewWindow 默认已经显示；刚创建时不能再走下面的 IsVisible 分支，
		// 否则第一次切换会立刻把自己藏起来。
		if created {
			return
		}
		if miniWin.IsVisible() {
			miniWin.Hide()
			return
		}
		miniWin.Show()
	}

	toggleDesktopLyrics := func() {
		winMu.Lock()
		defer winMu.Unlock()
		created := false
		if lyricWin == nil {
			created = true
			lx, ly := placeWindow(lyricsWidth, lyricsHeight, anchorBottomCenter)
			lyricWin = mygo.NewWindow(mygo.WindowOptions{
				Title:          "echo-music-go lyrics",
				Width:          lyricsWidth,
				Height:         lyricsHeight,
				UseContentSize: true,
				Frameless:      true,
				Transparent:    true,
				AlwaysOnTop:    true,
				SkipTaskbar:    true,
				X:              lx, Y: ly,
				DisableResize: true,
				// 视图自带拖动区与关闭按钮，这里不再包一层。
				Content: mygoui.View(appui.DesktopLyricsView(app)),
			})
			wins.add(lyricWin)
		}
		if created {
			return
		}
		if lyricWin.IsVisible() {
			lyricWin.Hide()
			return
		}
		lyricWin.Show()
		// Wayland 下 keep-above 会被忽略，只有 gtk-layer-shell 的 overlay
		// 层能真正压在其他窗口上；没有该库时每次显示都再声明一次。
		lyricWin.SetAlwaysOnTop(true)
	}

	// 面板/托盘共用的播放控制。播放用的 ctx 必须长生命周期（S1：Open 的
	// ctx 贯穿整个流的读取期），所以统一用 Background。
	playCtx := context.Background()
	togglePlay := func() {
		if p.Playing() {
			p.Pause()
			return
		}
		if p.Duration() > 0 && p.Position() < p.Duration() {
			p.Play()
			return
		}
		if err := playback.PlayCurrent(playCtx); err != nil {
			log.Printf("继续播放失败: %v", err)
		}
	}
	nextTrack := func() {
		song, ok := queue.Next()
		if !ok {
			return
		}
		if err := playback.Play(playCtx, song); err != nil {
			log.Printf("下一首播放失败: %v", err)
		}
		updateNowPlaying(song)
	}
	prevTrack := func() {
		song, ok := queue.Prev()
		if !ok {
			return
		}
		if err := playback.Play(playCtx, song); err != nil {
			log.Printf("上一首播放失败: %v", err)
		}
		updateNowPlaying(song)
	}
	// 媒体键 / 系统媒体面板：播放、暂停、停止、定位、切歌。
	if mediaCtl != nil {
		mediaCtl.OnCommand(func(cmd string, pos time.Duration) {
			switch cmd {
			case services.MediaCmdPlay:
				p.Play()
			case services.MediaCmdPause:
				p.Pause()
			case services.MediaCmdStop:
				p.Stop()
			case services.MediaCmdSeek:
				p.Seek(pos)
			case services.MediaCmdNext:
				nextTrack()
			case services.MediaCmdPrevious:
				prevTrack()
			}
		})
	}

	// quit 是唯一真正的退出路径（托盘「退出」、Ctrl+Q、关闭即退出）。
	// 只做两件事：标记退出（解除主窗 OnClose 拦截）并请求 App.Quit。
	// 停播放器、销毁托盘放在 OnWillQuit——那条路径也覆盖系统信号
	// （SIGINT/SIGTERM 直接走 App.Quit，不经过这里），且只有在退出
	// 确实进行到那一步时才动音频设备，退出被取消时音乐不断。
	quit := func() {
		quitting.Store(true)
		mygo.App.Quit()
	}

	// closeToTrayPref 是「用户设置」与「托盘可用」的合成结果；没有托盘时
	// 一律按关闭即退出，避免把窗口藏进不存在的地方。
	closeToTrayPref := func() bool {
		prefs, err := store.LoadPreferences(st)
		if err != nil {
			// 读不到偏好按缺省值（开启）处理，但托盘不可用时仍然退出。
			return trayAvailable.Load()
		}
		return effectiveCloseToTray(prefs.CloseToTray, trayAvailable.Load())
	}

	// handleMainClose 是主窗关闭请求的唯一决策点，返回是否已拦截。
	// 与 closepolicy.go 的 decideClose 一一对应，便于单测。
	handleMainClose := func() bool {
		if quitting.Load() {
			return false // 退出流程中：放行默认关闭
		}
		switch decideClose(closeToTrayPref()) {
		case closeToTray:
			if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
				w.Hide()
			}
			return true
		default:
			// 不拦截：本次关闭照常销毁主窗，quit 负责停播放器并结束进程。
			quit()
			return false
		}
	}

	app = appui.NewShell(appui.ShellDeps{
		Search:     search,
		SearchPage: searchPage,
		Play: func(ctx context.Context, song domain.SearchSong) error {
			cachePlayedSong(song)
			reporter.ResetPosition() // 切歌：丢弃上一曲的采样点，避免跳变计入时长
			// 结束上一首的听歌事件（用切歌瞬间的位置作为播放时长，近似完整播放判定）。
			if reportMixID != 0 {
				elapsed := uint64(p.Position() / time.Millisecond)
				completed := reportDurMS > 0 && elapsed+1000 >= reportDurMS
				prev := reportMixID
				go func() { _ = listenReport.End(context.Background(), prev, elapsed, completed) }()
			}
			err := playback.Play(ctx, song)
			if err == nil {
				updateNowPlaying(song)
				if mix, perr := strconv.ParseUint(song.ID, 10, 64); perr == nil && mix != 0 {
					reportMixID = mix
					reportDurMS = 0
					if song.DurationMS != nil {
						reportDurMS = *song.DurationMS
					}
					go func() { _ = listenReport.Start(context.Background(), mix) }()
				} else {
					reportMixID = 0
				}
			}
			return err
		},
		Preload: func(ctx context.Context, song domain.SearchSong) error {
			src, err := playback.Resolve(ctx, song)
			if err != nil {
				return err
			}
			return p.Preload(ctx, src)
		},
		Queue:  queue,
		Player: p,
		// 榜单合并 rank_top 的推荐顺序（rank_list 只补字段），对齐上游 mergeRanks。
		Ranks: discovery.MergedRanks,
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
		// 发现页两个详情入口：榜单曲目 / 推荐歌单（公开歌单）曲目。
		RankSongs:            discovery.RankSongs,
		PublicPlaylistTracks: discovery.PublicPlaylistTracks,
		// 发现页「新歌」「新碟」两个区块。
		TopNewSongs: discovery.TopNewSongs,
		TopNewAlbums: func(ctx context.Context) ([]appui.NewAlbumRegionRow, error) {
			regions, err := discovery.TopNewAlbums(ctx)
			if err != nil {
				return nil, err
			}
			rows := make([]appui.NewAlbumRegionRow, 0, len(regions))
			for _, region := range regions {
				row := appui.NewAlbumRegionRow{Key: region.Key}
				for _, card := range region.Cards {
					item := appui.NewAlbumCardRow{
						Title:       card.Title,
						Creator:     card.Creator,
						CoverURL:    card.CoverURL,
						SongCount:   card.SongCount,
						PublishedAt: card.PublishedAt,
					}
					// 上游 AlbumCard.id 是十进制字符串；解析不了就当不可点，
					// 不把 0 当成合法专辑 ID 传给详情页。
					if id, ok := parseUintID(card.ID); ok {
						item.AlbumID = id
					}
					row.Cards = append(row.Cards, item)
				}
				rows = append(rows, row)
			}
			return rows, nil
		},
		// 发现页补充区块：为你推荐 / 风格推荐 / 编辑精选。
		HomeRecommendations: discovery.HomeRecommendations,
		StyleRecommendations: func(ctx context.Context, tagIDs []string) (*appui.StylePage, error) {
			page, err := discovery.StyleRecommendations(ctx, tagIDs)
			if err != nil || page == nil {
				return nil, err
			}
			out := &appui.StylePage{Songs: page.Songs}
			for _, group := range page.Groups {
				row := appui.StyleTagGroupRow{Name: group.Name}
				for _, tag := range group.Tags {
					row.Tags = append(row.Tags, appui.StyleTagRow{
						ID: tag.ID, Name: tag.Name, Selected: tag.Default,
					})
				}
				out.Groups = append(out.Groups, row)
			}
			return out, nil
		},
		EditorPlaylists: discovery.EditorPlaylists,
		// 私人 FM：取批（play）+ 标记不喜欢（garbage）。FmSong 走 DiscoverySong，
		// ID=MixSongID、Hash、AudioID（反馈时优先用作 songid）。
		PersonalFMNext: func(ctx context.Context) ([]appui.FMTrack, error) {
			songs, err := personalFM.Next(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]appui.FMTrack, 0, len(songs))
			for _, s := range songs {
				out = append(out, appui.FMTrack{
					Song: domain.SearchSong{
						AudioID:     s.Metadata.AudioID,
						SongSummary: s.SongSummary,
					},
					Mark:       s.PersonalFm.Mark,
					Headline:   s.Metadata.Recommendation.Headline,
					Similarity: s.PersonalFm.Similarity,
				})
			}
			return out, nil
		},
		PersonalFMGarbage: func(ctx context.Context, track appui.FMTrack, playtimeMS uint64) error {
			return personalFM.Garbage(ctx, track.Song, track.Mark, playtimeMS)
		},
		// 搜索页顶部三个区块：热搜 / 联想 / 搜索历史。
		HotSearches: searchSvc.HotSearches,
		Suggest:     searchSvc.Suggest,
		LoadSearchHistory: func() ([]string, error) {
			return searchSvc.History()
		},
		RecordSearch: searchSvc.RecordSearch,
		ClearSearchHistory: func() error {
			return searchSvc.ClearHistory()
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
				if item.Revision != nil {
					row.Revision = *item.Revision
				}
				if item.SortIndex != nil {
					row.SortIndex = *item.SortIndex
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
		// 歌单写操作：详情页带 file_id/revision 读取 + 新建/改名/删除/移出/排序。
		// 自建歌单才走带 file_id 的读取；收藏歌单在 UI 侧仍走 PlaylistTracks 只读。
		PlaylistTracksDetailed: func(ctx context.Context, cloudListID uint64) ([]appui.PlaylistTrackRow, uint64, error) {
			snap, err := playlistWrite.Tracks(ctx, cloudListID)
			if err != nil {
				return nil, 0, err
			}
			rows := make([]appui.PlaylistTrackRow, 0, len(snap.Tracks))
			for _, entry := range snap.Tracks {
				rows = append(rows, appui.NewPlaylistTrackRow(entry.Song, entry.FileID))
			}
			return rows, snap.Revision, nil
		},
		CreatePlaylist: func(ctx context.Context, title string, private bool) (uint64, error) {
			change, err := playlistWrite.Create(ctx, title, private)
			if err != nil {
				return 0, err
			}
			if change == nil || change.CloudListID == nil {
				return 0, nil
			}
			return *change.CloudListID, nil
		},
		RenamePlaylist: func(ctx context.Context, cloudListID uint64, title string, revision uint64, sortIndex int64) error {
			// 只对自建歌单改名，Kind 固定 owned。
			_, err := playlistWrite.Rename(ctx, cloudListID, title, revision, sortIndex, playlist_update.KindOwned)
			return err
		},
		UploadPlaylistCover: func(ctx context.Context, cloudListID uint64, revision uint64, sortIndex int64, path string) (string, error) {
			// 选文件 → 上传 → 用返回的 custom/ 引用更新封面（只改封面，Kind 固定 owned）。
			up, err := playlistWrite.UploadCoverFromFile(ctx, path)
			if err != nil {
				return "", err
			}
			change, err := playlistWrite.SetCover(ctx, cloudListID, revision, sortIndex, playlist_update.KindOwned, up.Reference)
			if err != nil {
				return "", err
			}
			if change != nil && change.CoverURL != nil {
				return *change.CoverURL, nil
			}
			return "", nil
		},
		PickImageFile: func() (string, error) {
			// 原生文件选择框；只在后台 goroutine 调用（Dialog.Open 会 postMain）。
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Title:       "选择歌单封面（PNG）",
				ButtonLabel: "选择",
				Filters: []mygo.FileFilter{{
					Name:       "图片",
					Extensions: []string{"png"},
					MIMETypes:  []string{"image/png"},
				}},
			})
			if err != nil {
				return "", err
			}
			if len(paths) == 0 {
				return "", nil // 用户取消
			}
			return paths[0], nil
		},
		DeletePlaylist: func(ctx context.Context, cloudListID uint64) error {
			_, err := playlistWrite.Delete(ctx, cloudListID)
			return err
		},
		RemovePlaylistTracks: func(ctx context.Context, cloudListID uint64, fileIDs []uint64) error {
			_, err := playlistWrite.RemoveTracks(ctx, cloudListID, fileIDs)
			return err
		},
		SortPlaylistTracks: func(ctx context.Context, cloudListID uint64, revision uint64, fileIDs []uint64) error {
			_, err := playlistWrite.SortTracks(ctx, cloudListID, revision, fileIDs)
			return err
		},
		// B2：歌单分类标签 / 导入 / 歌单库排序。
		PlaylistTags: func(ctx context.Context) ([]appui.PlaylistTagGroup, error) {
			cats, err := playlistWrite.Tags(ctx)
			if err != nil {
				return nil, err
			}
			groups := make([]appui.PlaylistTagGroup, 0, len(cats))
			for _, c := range cats {
				children := make([]appui.PlaylistTag, 0, len(c.Children))
				for _, ch := range c.Children {
					children = append(children, appui.PlaylistTag{ID: ch.ID, Name: ch.Name})
				}
				groups = append(groups, appui.PlaylistTagGroup{ID: c.ID, Name: c.Name, Children: children})
			}
			return groups, nil
		},
		PlaylistsByCategory: discovery.TopPlaylists,
		ImportPlaylist: func(ctx context.Context, url string) (*appui.ImportTaskRow, error) {
			task, err := playlistWrite.ImportLink(ctx, url)
			if err != nil {
				return nil, err
			}
			return importTaskRow(task), nil
		},
		ImportPlaylistStatus: func(ctx context.Context, taskIDs []uint64) ([]appui.ImportTaskRow, error) {
			tasks, err := playlistWrite.ImportStatus(ctx, taskIDs)
			if err != nil {
				return nil, err
			}
			rows := make([]appui.ImportTaskRow, 0, len(tasks))
			for i := range tasks {
				rows = append(rows, *importTaskRow(&tasks[i]))
			}
			return rows, nil
		},
		SortLibrary: func(ctx context.Context, order []appui.LibrarySortOrder) error {
			targets := make([]services.LibrarySortTarget, 0, len(order))
			for _, o := range order {
				kind := playlist_sort.KindOwned
				if o.Kind == "collected" {
					kind = playlist_sort.KindCollected
				}
				targets = append(targets, services.LibrarySortTarget{
					CloudListID: o.CloudListID, Kind: kind, Position: o.Position,
				})
			}
			_, err := playlistWrite.SortLibrary(ctx, targets)
			return err
		},
		RecentPlays: func(ctx context.Context, limit int) ([]appui.RecentPlayRow, error) {
			entries, err := history.RecentPlays(limit)
			if err != nil {
				return nil, err
			}
			rows := make([]appui.RecentPlayRow, 0, len(entries))
			for _, e := range entries {
				rows = append(rows, appui.RecentPlayRow{
					Song:     domain.SearchSong{SongSummary: e.Song},
					PlayedAt: e.PlayedAt,
					Source:   e.Source,
					HasMeta:  e.HasMetadata,
				})
			}
			return rows, nil
		},
		ClearPlayHistory: history.ClearPlayHistory,
		// ---- 无入口端点接线（账号资料 / 云端历史 / 歌手分类 / 歌曲资料 / 默认搜索词）----
		// 账号资料：user_detail + user_info + user_vip_detail。
		Account: func(ctx context.Context) (*appui.AccountInfo, error) {
			overview, err := account.Overview(ctx)
			if err != nil || overview == nil {
				return nil, err
			}
			info := &appui.AccountInfo{
				Nickname:  overview.Nickname,
				AvatarURL: overview.AvatarURL,
				Biography: overview.Biography,
				Badge:     overview.Badge,
				Failures:  overview.Failures,
			}
			info.Facts = make([]appui.AccountFact, 0, len(overview.Facts))
			for _, fact := range overview.Facts {
				info.Facts = append(info.Facts, appui.AccountFact{Label: fact.Label, Value: fact.Value})
			}
			return info, nil
		},
		// 会员 / 资产：B1 六个端点经 services.AssetService 合并后渲染到「我的」页。
		// 五个只读区块各自独立失败；user_grade_progress 是写端点，不自动触发。
		Asset: func(ctx context.Context) (*appui.AssetInfo, error) {
			overview, err := asset.Overview(ctx)
			if err != nil || overview == nil {
				return nil, err
			}
			info := &appui.AssetInfo{Failures: overview.Failures}
			for _, m := range overview.Memberships {
				info.Memberships = append(info.Memberships, appui.AssetMembership{
					Business: m.Business, Product: m.Product, Active: m.Active, Paid: m.Paid,
				})
			}
			for _, song := range overview.PurchasedSongs {
				info.PurchasedSongs = append(info.PurchasedSongs, appui.AssetSong{
					Title: song.Title, Artists: song.Artists, CoverURL: song.CoverURL,
				})
			}
			for _, album := range overview.PurchasedAlbums {
				info.PurchasedAlbums = append(info.PurchasedAlbums, appui.AssetAlbum{
					Title: album.Title, Artists: album.Artists, CoverURL: album.CoverURL,
				})
			}
			if g := overview.Grade; g != nil {
				info.Grade = &appui.AssetGrade{
					Grade: g.Grade, ListeningSpeed: g.ListeningSpeed,
					ListeningSeconds: g.ListeningSeconds, CurrentPoints: g.CurrentPoints,
					GradePoints: g.GradePoints, NextGradePoints: g.NextGradePoints, NextGrade: g.NextGrade,
				}
			}
			if r := overview.Rank; r != nil {
				info.Rank = &appui.AssetRank{
					RankType: r.RankType, Rank: r.Rank, RankPercent: r.RankPercent, Total: r.Total,
				}
				for _, e := range r.Entries {
					info.Rank.Entries = append(info.Rank.Entries, appui.AssetRankEntry{
						Rank: e.Rank, Nickname: e.Nickname, Points: e.Points,
					})
				}
			}
			return info, nil
		},
		// 等级时长上报：由播放/同步层按需调用，界面不自动写服务端。
		ReportGradeProgress: asset.ReportGradeProgress,
		// 云端播放历史（最近播放页「云端」页签）。
		CloudHistory: func(ctx context.Context, cursor string) (*appui.CloudHistoryPage, error) {
			page, err := cloudHistory.Page(ctx, cursor)
			if err != nil || page == nil {
				return nil, err
			}
			items := make([]appui.CloudHistoryItem, 0, len(page.Items))
			for _, item := range page.Items {
				items = append(items, appui.CloudHistoryItem{
					Song: item.Song, PlayCount: item.PlayCount, PlayedAt: item.PlayedAt,
				})
			}
			return &appui.CloudHistoryPage{Items: items, Cursor: page.Cursor, HasMore: page.HasMore}, nil
		},
		// 歌手分类目录（侧栏「歌手分类」页）。
		ArtistDirectory: func(ctx context.Context, sex, category, musician uint32) (*appui.ArtistDirectoryPage, error) {
			dir, err := artistDirectory.Directory(ctx, sex, category, musician)
			if err != nil || dir == nil {
				return nil, err
			}
			page := &appui.ArtistDirectoryPage{
				Groups:      make([]appui.ArtistGroupRow, 0, len(dir.Groups)),
				SexFilters:  make([]appui.ArtistFilterRow, 0, len(dir.SexFilters)),
				TypeFilters: make([]appui.ArtistFilterRow, 0, len(dir.TypeFilters)),
			}
			for _, group := range dir.Groups {
				row := appui.ArtistGroupRow{Label: group.Label}
				for _, artist := range group.Artists {
					row.Artists = append(row.Artists, appui.ArtistCardRow{
						ID: artist.ID, Name: artist.Name, CoverURL: artist.CoverURL,
						SongCount: artist.SongCount, Fans: artist.Fans, Introduction: artist.Introduction,
					})
				}
				page.Groups = append(page.Groups, row)
			}
			for _, filter := range dir.SexFilters {
				page.SexFilters = append(page.SexFilters, appui.ArtistFilterRow{
					Label: filter.Label, Sex: filter.Sex, Category: filter.Category, Musician: filter.Musician,
				})
			}
			for _, filter := range dir.TypeFilters {
				page.TypeFilters = append(page.TypeFilters, appui.ArtistFilterRow{
					Label: filter.Label, Sex: filter.Sex, Category: filter.Category, Musician: filter.Musician,
				})
			}
			return page, nil
		},
		// 歌曲资料（播放栏「资料」）：krm_audio + song_ranking。
		SongInfo: func(ctx context.Context, albumAudioID uint64) (*appui.SongInfo, error) {
			info, err := songInfo.Lookup(ctx, albumAudioID)
			if err != nil || info == nil {
				return nil, err
			}
			out := &appui.SongInfo{Failures: info.Failures}
			if info.Facts != nil {
				out.Facts = &appui.SongInfoFacts{
					Title: info.Facts.Title, AlbumTitle: info.Facts.AlbumTitle,
					CoverURL: info.Facts.CoverURL, Artists: info.Facts.Artists,
					PublishedAt: info.Facts.PublishedAt, AlbumPublishedAt: info.Facts.AlbumPublishedAt,
					Language: info.Facts.Language, Lyricist: info.Facts.Lyricist,
					Composer: info.Facts.Composer, BPM: info.Facts.BPM,
					TempoDescription: info.Facts.TempoDescription,
				}
			}
			if info.Ranking != nil {
				out.Ranking = &appui.SongInfoRanking{
					PlatformNum: info.Ranking.PlatformNum, PlatformTotal: info.Ranking.PlatformTotal,
				}
				for _, entry := range info.Ranking.Entries {
					out.Ranking.Entries = append(out.Ranking.Entries, appui.SongInfoRankingEntry{
						PlatformName: entry.PlatformName, Position: entry.Position,
						Times: entry.Times, LastTime: entry.LastTime,
					})
				}
			}
			return out, nil
		},
		// ---- B4：评论读一页 + 发 / 回复 / 删除 ----
		Comments: func(ctx context.Context, resource, id string, page, pageSize uint32) ([]appui.CommentRow, string, uint64, error) {
			entries, resID, total, err := commentWrite.Comments(ctx, commentResource(resource), id, page, pageSize)
			if err != nil {
				return nil, "", 0, err
			}
			rows := make([]appui.CommentRow, 0, len(entries))
			for _, e := range entries {
				c := e.Comment
				rows = append(rows, appui.CommentRow{
					ID: c.ID, ThreadID: c.ThreadID, ParentID: c.ParentID,
					ParentUserID: c.ParentUserID, ParentContent: c.ParentContent,
					UserID: c.UserID, UserName: c.UserName, AvatarURL: c.AvatarURL,
					Content: c.Content, CreatedAt: c.CreatedAt,
					Likes: c.Likes.Count, ReplyCount: c.ReplyCount, Mine: e.Mine,
				})
			}
			return rows, resID, total, nil
		},
		SendComment: func(ctx context.Context, resource, id string, mixSongID uint64, name, content string) error {
			var mix *uint64
			if mixSongID != 0 {
				m := mixSongID
				mix = &m
			}
			_, err := commentWrite.Send(ctx, commentResource(resource), id, mix, name, content)
			return err
		},
		ReplyComment: func(ctx context.Context, resource, id, threadID, parentID, replyUserName, replyContent, name, content string) error {
			_, err := commentWrite.Reply(ctx, commentResource(resource), id, threadID, parentID, replyUserName, replyContent, name, content)
			return err
		},
		DeleteComment: func(ctx context.Context, resource, id, commentID, threadID string) error {
			_, err := commentWrite.Delete(ctx, commentResource(resource), id, commentID, threadID)
			return err
		},
		// ---- 收藏（红心）/ 计数：默认收藏歌单 + 收藏数/评论数 ----
		ToggleFavorite: func(ctx context.Context, s domain.SearchSong) (bool, error) {
			return favorite.Toggle(ctx, s)
		},
		FavoriteState: func(ctx context.Context, s domain.SearchSong) (bool, bool, error) {
			return favorite.FavoriteState(ctx, s)
		},
		FavoriteCount: func(ctx context.Context, mixSongID uint64) (uint64, error) {
			counts, err := library.FavoriteCount(ctx, mixSongID)
			if err != nil {
				return 0, err
			}
			for _, c := range counts {
				if c.Count != nil {
					return *c.Count, nil
				}
			}
			return 0, nil
		},
		CommentCount: func(ctx context.Context, hash string) (uint64, error) {
			v, err := library.CommentCount(ctx, hash)
			if err != nil || v == nil {
				return 0, err
			}
			return *v, nil
		},
		// ---- D：MV/视频 ----
		MVCollected: func(ctx context.Context, page, pageSize uint32) ([]appui.MVRow, error) {
			pg, err := videoSvc.Collected(ctx, page, pageSize)
			if err != nil {
				return nil, err
			}
			if pg == nil {
				return nil, nil
			}
			rows := make([]appui.MVRow, 0, len(pg.Page.Items))
			for _, it := range pg.Page.Items {
				var id uint64
				if it.ID != nil {
					id = *it.ID
				}
				rows = append(rows, appui.MVRow{
					ID: id, Title: it.Title, Artist: it.Artist, CoverURL: it.CoverURL,
					Hash: pickMVHash(it.Variants), DurationMS: it.DurationMS,
				})
			}
			return rows, nil
		},
		MVOpenURL: func(ctx context.Context, hash string) (string, error) {
			v, err := videoSvc.URL(ctx, hash)
			if err != nil {
				return "", err
			}
			if v == nil || v.URL == "" {
				return "", fmt.Errorf("该视频没有可用的播放地址")
			}
			return v.URL, nil
		},
		MVOpenPlayer: func(url string) (*mygoui.VideoPlayer, error) {
			return mygovideo.OpenURL(url)
		},
		MVCollect: func(ctx context.Context, videoID uint64) error {
			_, err := videoSvc.Collect(ctx, videoID)
			return err
		},
		MVUncollect: func(ctx context.Context, videoID uint64) error {
			_, err := videoSvc.Uncollect(ctx, videoID)
			return err
		},
		MVFullscreen: wins.toggleFullscreen,
		// 搜索页默认词（推荐搜索区 + 输入框占位）。
		DefaultSearch: func(ctx context.Context) (*appui.DefaultSearchWords, error) {
			words, err := searchSvc.DefaultWords(ctx)
			if err != nil || words == nil {
				return nil, err
			}
			return &appui.DefaultSearchWords{Main: words.Main, Words: words.Words}, nil
		},
		// ---- 方向 B：账号与安全（设备列表/踢线/资料编辑/头像）----
		DeviceSessions: func(ctx context.Context) ([]appui.DeviceSession, error) {
			devices, err := accountSecurity.Devices(ctx)
			if err != nil {
				return nil, err
			}
			rows := make([]appui.DeviceSession, 0, len(devices))
			for _, d := range devices {
				rows = append(rows, appui.DeviceSession{
					ID: d.ID, TransportFingerprint: d.TransportFingerprint,
					Model: d.Model, Platform: d.Platform, Location: d.Location,
					LoginType: d.LoginType, ActiveAtSeconds: d.ActiveAtSeconds,
					AppID: d.AppID, ClientVersion: d.ClientVersion, Current: d.Current,
				})
			}
			return rows, nil
		},
		KickDevice: func(ctx context.Context, row appui.DeviceSession) error {
			return accountSecurity.KickDevice(ctx, domain.LoginDevice{
				ID: row.ID, TransportFingerprint: row.TransportFingerprint,
				Model: row.Model, Platform: row.Platform, Location: row.Location,
				LoginType: row.LoginType, ActiveAtSeconds: row.ActiveAtSeconds,
				AppID: row.AppID, ClientVersion: row.ClientVersion, Current: row.Current,
			})
		},
		UpdateProfile: func(ctx context.Context, patch appui.ProfilePatch) error {
			return accountSecurity.UpdateProfile(ctx, services.ProfilePatch{
				Nickname: patch.Nickname, Gender: patch.Gender, Birthday: patch.Birthday,
				Signature: patch.Signature, Province: patch.Province, City: patch.City,
			})
		},
		// 图片上传在无外部 BSS 传输时返回 KindUnsupported，UI 显示「不支持」。
		UploadAvatar: accountSecurity.UploadAvatar,
		UpdateAvatar: func(ctx context.Context, fileName string) (appui.AvatarUpdate, error) {
			res, err := accountSecurity.UpdateAvatar(ctx, fileName)
			if err != nil || res == nil {
				return appui.AvatarUpdate{}, err
			}
			return appui.AvatarUpdate{AvatarURL: res.AvatarURL, ReviewPending: res.ReviewPending}, nil
		},
		// 专辑详情：元数据 + 分页曲目（pageSize 传 0 由服务层取上游默认值）。
		AlbumDetail: func(ctx context.Context, albumID uint64) (*appui.AlbumInfo, error) {
			detail, err := album.Detail(ctx, albumID)
			if err != nil || detail == nil {
				return nil, err
			}
			info := &appui.AlbumInfo{
				Title:       detail.Title,
				Artists:     detail.Artists,
				CoverURL:    detail.CoverURL,
				PublishedAt: detail.PublishedAt,
				Publisher:   detail.Publisher,
			}
			if detail.ID != nil {
				info.ID = *detail.ID
			}
			return info, nil
		},
		AlbumSongs: album.Songs,
		// 歌手详情：元数据 + 分页歌曲 + 分页专辑。
		ArtistDetail: func(ctx context.Context, artistID uint64) (*appui.ArtistInfo, error) {
			detail, err := artist.Detail(ctx, artistID)
			if err != nil || detail == nil {
				return nil, err
			}
			info := &appui.ArtistInfo{
				Name:        detail.Name,
				AvatarURL:   detail.AvatarURL,
				Description: detail.Description,
				Fans:        detail.Fans,
				AlbumCount:  detail.AlbumCount,
			}
			if detail.ID != nil {
				info.ID = *detail.ID
			}
			return info, nil
		},
		ArtistSongs:  artist.Songs,
		ArtistAlbums: artist.Albums,
		Lyrics: func(ctx context.Context, song domain.SearchSong) (*appui.LyricDoc, error) {
			doc, err := lyrics.Fetch(ctx, song)
			if err != nil || doc == nil {
				return nil, err
			}
			lines := make([]appui.LyricLine, 0, len(doc.Lines))
			for _, line := range doc.Lines {
				// 逐字时间轴必须一并搬过去：ui 侧靠 Words 判断按字高亮还是
				// 整行高亮（纯 LRC 的 Words 为 nil，退化为旧行为）。
				var words []appui.LyricWord
				if len(line.Words) > 0 {
					words = make([]appui.LyricWord, 0, len(line.Words))
					for _, w := range line.Words {
						words = append(words, appui.LyricWord{At: w.At, Duration: w.Duration, Text: w.Text})
					}
				}
				lines = append(lines, appui.LyricLine{At: line.At, Text: line.Text, Words: words})
			}
			return &appui.LyricDoc{Lines: lines}, nil
		},
		// 云盘读侧：列表（分页 + 配额）+ 云盘自己的取址播放 + 可选删除。
		// 云盘取址走 user_cloud_url 的普通签名 GET，不经过 playback 三段链。
		CloudList: func(ctx context.Context, page, pageSize uint32) (*appui.CloudPage, error) {
			res, err := cloud.List(ctx, page, pageSize)
			if err != nil {
				return nil, err
			}
			if res == nil {
				return nil, nil
			}
			tracks := make([]appui.CloudTrack, 0, len(res.Files))
			for _, f := range res.Files {
				tracks = append(tracks, appui.CloudTrack{
					Song:         domain.SearchSong{SongSummary: f.Song},
					FileID:       f.FileID,
					AlbumAudioID: f.AlbumAudioID,
					AudioID:      f.AudioID,
					Hash:         f.Hash,
					Name:         f.SourceName,
					Extension:    f.Extension,
					SizeText:     formatCloudSize(f.SizeBytes),
				})
			}
			return &appui.CloudPage{
				Tracks:   tracks,
				Page:     res.Page,
				PageSize: res.PageSize,
				Total:    res.Total,
				Quota: appui.CloudQuota{
					UsedBytes:      res.Quota.UsedBytes,
					TotalBytes:     res.Quota.TotalBytes,
					AvailableBytes: res.Quota.AvailableBytes,
					FileCount:      res.Quota.FileCount,
				},
			}, nil
		},
		PlayCloud: func(ctx context.Context, track appui.CloudTrack) error {
			src, err := cloud.Resolve(ctx, services.CloudTrack{
				Hash:         track.Hash,
				AlbumAudioID: track.AlbumAudioID,
				AudioID:      track.AudioID,
				Name:         track.Name,
			})
			if err != nil {
				return err
			}
			if err := p.Open(ctx, src); err != nil {
				return err
			}
			reporter.ResetPosition()
			p.Play()
			return nil
		},
		DeleteCloud: func(ctx context.Context, fileID, albumAudioID uint64) error {
			return cloud.Delete(ctx, fileID, albumAudioID)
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
			Logout: func() error {
				reporter.Reset() // 退出登录：作废未结算账本，不再以旧账号身份上报
				return auth.Logout()
			},
			CurrentUser: func() (string, bool) {
				creds, found, err := auth.Credentials()
				if err != nil || !found {
					return "", false
				}
				return creds.Nickname, creds.UserID != 0
			},
		},
		LoginMethods: appui.LoginMethodDeps{
			QQCreate: loginMethods.QQCreate,
			QQPoll:   loginMethods.QQPoll,
			WXCreate: loginMethods.WXCreate,
			WXPoll:   loginMethods.WXPoll,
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
		LoadPlayMode: func() (string, error) {
			prefs, err := store.LoadPreferences(st)
			return prefs.PlayMode, err
		},
		SavePlayMode: func(mode string) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.PlayMode = mode
			return store.SavePreferences(st, prefs)
		},
		LoadAppearance: func() (string, string, error) {
			prefs, err := store.LoadPreferences(st)
			return prefs.Theme, prefs.ThemeAccent, err
		},
		SaveAppearance: func(theme, accent string) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.Theme, prefs.ThemeAccent = theme, accent
			return store.SavePreferences(st, prefs)
		},
		LoadNpScene: func() (int, int, bool, error) {
			prefs, err := store.LoadPreferences(st)
			return prefs.NpScene, prefs.NpStageStyle, prefs.NpSparks, err
		},
		SaveNpScene: func(scene, stageStyle int, sparks bool) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.NpScene, prefs.NpStageStyle, prefs.NpSparks = scene, stageStyle, sparks
			return store.SavePreferences(st, prefs)
		},
		LoadSidebarWidth: func() (int, error) {
			prefs, err := store.LoadPreferences(st)
			return prefs.SidebarWidth, err
		},
		SaveSidebarWidth: func(width int) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.SidebarWidth = width
			return store.SavePreferences(st, prefs)
		},
		Quality: func() (string, error) {
			prefs, err := store.LoadPreferences(st)
			return prefs.Quality, err
		},
		SetQuality: func(quality string) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.Quality = quality
			return store.SavePreferences(st, prefs)
		},
		GetConvertProfile: func() (string, error) {
			prefs, err := store.LoadPreferences(st)
			return prefs.ConvertProfile, err
		},
		SetConvertProfile: func(profile string) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.ConvertProfile = profile
			return store.SavePreferences(st, prefs)
		},
		CheckUpdate: func(ctx context.Context) (*appui.UpdateInfo, error) {
			info, err := updateSvc.Check(ctx)
			if err != nil || info == nil {
				return nil, err
			}
			return &appui.UpdateInfo{
				Current: info.Current, Latest: info.Latest, PageURL: info.PageURL,
				Notes: info.Notes, Available: info.Available,
			}, nil
		},
		OpenExternal: func(url string) error { return mygo.Shell.OpenExternal(url) },
		StorageInfo: func() (string, string) {
			return st.Dir(), filepath.Join(st.Dir(), store.LibraryFileName)
		},
		CopyText: func(text string) error {
			// 剪贴板写入对任意 goroutine 安全；在点击回调里直接调用即可。
			return mygo.Clipboard.Write(transfer.TextData(text))
		},
		GlobalShortcuts: func() []appui.ShortcutInfo {
			globalShortcutMu.Lock()
			defer globalShortcutMu.Unlock()
			return append([]appui.ShortcutInfo(nil), globalShortcutInfos...)
		},
		About:               aboutString,
		ToggleMini:          toggleMini,
		ToggleDesktopLyrics: toggleDesktopLyrics,
		ShowMain:            showMain,
		Quit:                quit,
		// 自绘标题栏的窗口按钮。全部在点击时才取 mainWin，
		// 因为 NewShell 早于建窗，闭包里不能捕获当时的空指针。
		MinimizeWindow: func() {
			if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
				w.Minimize()
			}
		},
		ToggleMaximizeWindow: func() {
			if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
				w.ToggleMaximize()
			}
		},
		CloseWindow: func() {
			if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
				// 延到本轮构建之后关闭：视图回调里直接销毁原生窗口，
				// GTK/AppKit 可能还在画这一帧。Close 仍走 OnClose，
				// 关闭到托盘的语义不变。
				w.Update(func() { w.Close() })
			}
		},
		LoadCloseToTray: func() (bool, error) {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				return true, err
			}
			return prefs.CloseToTray, nil
		},
		SaveCloseToTray: func(on bool) error {
			prefs, err := store.LoadPreferences(st)
			if err != nil {
				prefs = store.DefaultPreferences()
			}
			prefs.CloseToTray = on
			return store.SavePreferences(st, prefs)
		},
		Update: updater,
	})

	mygo.App.WhenReady(func() {
		// 主窗的创建收成一个闭包：首次创建与「退出被取消后重建」共用
		// 同一条路径，避免两套窗口选项漂移。
		newMainWindow = func() {
			w := mygo.NewWindow(mainWindowOptions(mygoui.View(appui.ShellView(app))))
			// 自绘的最大化按钮要跟着窗口状态换图标（最大化 ↔ 还原）。
			w.OnMaximize(func() { app.SetWindowMaximized(true) })
			w.OnUnmaximize(func() { app.SetWindowMaximized(false) })
			w.OnMinimize(func() { app.SetWindowMaximized(w.IsMaximized()) })
			// OnClose 是「关主窗」的唯一入口（关闭按钮、Ctrl+W、wmctrl 等
			// 都走它）：PreventDefault 即取消销毁，改隐藏到托盘。
			w.OnClose(func(e *mygo.CloseEvent) {
				if handleMainClose() {
					e.PreventDefault()
				}
			})
			wins.add(w)
			mainWin.Store(w)
			// 状态持久化可能把窗口恢复成最大化；同步一次按钮图标。
			app.SetWindowMaximized(w.IsMaximized())
		}
		newMainWindow()

		// 注册全局快捷键（应用在后台也生效）。冲突/未绑定只记录不崩溃，
		// 设置页「快捷键」区会显示 ⚠ 原因（Wayland 走 XDG portal，用户可拒绝）。
		for _, spec := range []struct {
			acc, desc string
			fn        func()
		}{
			{"CmdOrCtrl+Shift+Space", "播放 / 暂停", togglePlay},
			{"CmdOrCtrl+Shift+Left", "上一首", prevTrack},
			{"CmdOrCtrl+Shift+Right", "下一首", nextTrack},
			{"CmdOrCtrl+Shift+M", "显示主界面", showMain},
		} {
			acc := spec.acc
			info := appui.ShortcutInfo{Accelerator: acc, Description: spec.desc}
			globalShortcutMu.Lock()
			idx := len(globalShortcutInfos)
			globalShortcutInfos = append(globalShortcutInfos, info)
			globalShortcutMu.Unlock()
			setConflict := func(msg string) {
				globalShortcutMu.Lock()
				globalShortcutInfos[idx].Conflict = msg
				globalShortcutMu.Unlock()
			}
			err := mygo.GlobalShortcut.RegisterWith(acc, mygo.GlobalShortcutOptions{
				Description: spec.desc,
				OnKeys: func(keys string) {
					if keys == "" {
						setConflict("桌面未绑定（可能被拒绝或冲突）")
					}
				},
			}, spec.fn)
			if err != nil {
				setConflict(strings.SplitN(err.Error(), "\n", 2)[0])
				log.Printf("全局快捷键 %s 注册失败: %v", acc, err)
			}
		}

		// 有监听器时 MyGo 不再在「最后一个窗口关闭」时自动退出
		// （app.go:343-352）：迷你窗/歌词窗是顶层窗，主窗关掉后
		// len(Windows()) 可能非 0，但用户要的是进程留着；没有监听器
		// 时又会在辅助窗全关后偷偷退出。这里显式接管：只要还在跑，
		// 就不因为「窗口数归零」退出——真正的退出只走 quit()。
		mygo.App.OnWindowAllClosed(func() {
			if quitting.Load() {
				return
			}
			log.Printf("所有窗口已关闭，应用留在托盘运行（托盘菜单「退出」可结束）")
		})

		// 系统信号（SIGINT/SIGTERM）走 App.Quit() → OnBeforeQuit →
		// 逐窗 OnClose。必须先在这里把 quitting 置位，否则主窗的 OnClose
		// 会把「信号退出」也当成关窗而拦下来，prepareQuit 返回 false，
		// 进程退不掉。
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
			quitting.Store(true)
		})
		// 所有窗口已关闭、事件循环即将停止：这里才停播放器并销毁托盘，
		// 早于此刻退出仍可能被取消，不该提前停掉音乐。
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			p.Close()
			if tray := trayPtr.Load(); tray != nil {
				tray.Destroy()
				trayPtr.Store(nil)
			}
		})
		// 退出被取消时复位，否则此后关主窗就再也留不住托盘。
		mygo.App.OnQuitCanceled(func() {
			if quitting.Swap(false) {
				log.Printf("退出被取消，继续运行")
			}
		})

		warnOverlaySupport()
		openDevWindows(toggleMini, toggleDesktopLyrics)

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID: "main", Icon: trayIcon, ToolTip: "echo-music-go",
		})
		if err != nil {
			// 没有托盘就不能「隐藏到托盘」：关闭偏好降级为关闭即退出，
			// 否则窗口会藏进一个不存在的地方，用户找不回来。
			log.Printf("托盘创建失败（关闭主窗口将直接退出）: %v", err)
			return
		}
		trayAvailable.Store(true)
		trayPtr.Store(tray)
		tray.OnClick(showMain)
		tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{ID: "show", Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { showMain() }},
			{Type: mygo.MenuItemSeparator},
			{ID: "toggle", Label: "播放 / 暂停", Click: func(*mygo.MenuItem, *mygo.Window) {
				togglePlay()
				updater(func() {})
			}},
			{ID: "prev", Label: "上一首", Click: func(*mygo.MenuItem, *mygo.Window) {
				prevTrack()
				updater(func() {})
			}},
			{ID: "next", Label: "下一首", Click: func(*mygo.MenuItem, *mygo.Window) {
				nextTrack()
				updater(func() {})
			}},
			{Type: mygo.MenuItemSeparator},
			{ID: "mini", Label: "迷你播放器", Click: func(*mygo.MenuItem, *mygo.Window) { toggleMini() }},
			{ID: "lyrics", Label: "桌面歌词", Click: func(*mygo.MenuItem, *mygo.Window) { toggleDesktopLyrics() }},
			{Type: mygo.MenuItemSeparator},
			{ID: "quit", Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { quit() }},
		}))
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// parseUintID 把上游的十进制文本 ID 解析成数字；空/非数字/0 都按不可用处理
// （与 ui 层 parseAlbumID 同一口径，但这里用于接线层，不引入 ui 的展示类型）。
func parseUintID(raw string) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

func aboutString() string {
	return version.Display()
}

// formatCloudSize 把云盘文件字节数渲染成 B/KB/MB/GB（1024 进制，一位小数）。
// nil 或 0 返回空串，界面上不显示「0 B」这种噪声。
func formatCloudSize(size *uint64) string {
	if size == nil || *size == 0 {
		return ""
	}
	n := *size
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// 窗口落位：Wayland 下应用不能自己定位窗口（合成器决定），但 X11/Windows/
// macOS 能。这里按主屏工作区给出初始位置，Wayland 会忽略 X/Y。
// 辅助窗口不设 StateKey：尺寸由这里决定，旧状态会把它覆盖回旧值。
//
// 辅助窗口尺寸。迷你窗按内容高度给足（标题 24 + 主体 56 + 进度 18 + 内边距），
// 否则进度条会被裁掉。
const (
	miniWidth    = 380
	miniHeight   = 168
	lyricsWidth  = 900
	lyricsHeight = 120
)

type windowAnchor int

const (
	anchorBottomRight windowAnchor = iota
	anchorBottomCenter
)

func placeWindow(width, height int, anchor windowAnchor) (int, int) {
	area := mygo.Screen.PrimaryDisplay().WorkArea
	x := area.X + (area.Width-width)/2
	y := area.Y + area.Height - height - 24
	if anchor == anchorBottomRight {
		x = area.X + area.Width - width - 24
		// 迷你窗叠在歌词窗上方：两者都在底部时默认会完全重叠。
		y = area.Y + area.Height - height - 24 - lyricsHeight - 12
	}
	if x < area.X {
		x = area.X
	}
	if y < area.Y {
		y = area.Y
	}
	return x, y
}

// warnOverlaySupport 在 Wayland 且缺少 gtk-layer-shell 时提示一次：
// 没有它，桌面歌词/迷你窗的“置顶”会被合成器忽略（MyGo 只有 overlay 层能压住其他窗口）。
func warnOverlaySupport() {
	isWayland := os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland"
	if msg, ok := overlaySupportHint(isWayland, layerShellPresent()); ok {
		log.Printf("%s", msg)
	}
}

// layerShellPresent 检查常见发行版路径下是否存在 gtk-layer-shell 动态库
// （Arch/Cachy 在 /usr/lib，Debian/Ubuntu 在 /usr/lib/<triplet>）。
func layerShellPresent() bool {
	for _, p := range []string{
		"/usr/lib/libgtk-layer-shell.so.0",
		"/usr/lib/x86_64-linux-gnu/libgtk-layer-shell.so.0",
		"/usr/lib/aarch64-linux-gnu/libgtk-layer-shell.so.0",
	} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// overlaySupportHint 是纯函数：仅当「Wayland 且缺库」时返回提示与 true。
func overlaySupportHint(isWayland, libPresent bool) (string, bool) {
	if !isWayland || libPresent {
		return "", false
	}
	return "提示：Wayland 下未找到 libgtk-layer-shell.so.0，桌面歌词/迷你窗无法真正置顶" +
		"（会退化为普通窗口）；安装后重启即可——Arch/Cachy: sudo pacman -S gtk-layer-shell；" +
		"Debian/Ubuntu: sudo apt install libgtk-layer-shell0", true
}

// openDevWindows 让开发期用环境变量直接开辅助窗口，免去每次点托盘：
//
//	ECHO_DEV_WINDOWS=mini,lyrics go run .
//
// 生产使用不设该变量，行为不变。
func openDevWindows(toggleMini, toggleLyrics func()) {
	spec := os.Getenv("ECHO_DEV_WINDOWS")
	if spec == "" {
		return
	}
	for _, name := range strings.Split(spec, ",") {
		switch strings.TrimSpace(name) {
		case "mini":
			toggleMini()
			log.Printf("开发模式：已打开迷你播放器")
		case "lyrics", "desktop-lyrics":
			toggleLyrics()
			log.Printf("开发模式：已打开桌面歌词")
		}
	}
}

// importTaskRow 把 import_playlist.ImportTask 映射成界面 view model。
func importTaskRow(t *import_playlist.ImportTask) *appui.ImportTaskRow {
	if t == nil {
		return nil
	}
	row := &appui.ImportTaskRow{
		Title: t.Title, Message: t.Message,
		Status: t.Status, Total: t.Total, Matched: t.Matched,
		Imported: t.Imported, Missed: t.Missed,
	}
	if t.TaskID != nil {
		row.TaskID = *t.TaskID
	}
	if t.CloudListID != nil {
		row.CloudListID = *t.CloudListID
	}
	return row
}

// commentResource 把界面用的资源字符串映射成 api/comment.Resource。
func commentResource(resource string) comment.Resource {
	switch resource {
	case "album":
		return comment.ResourceAlbum
	case "playlist":
		return comment.ResourcePlaylist
	default:
		return comment.ResourceMusic
	}
}

// pickMVHash 从收藏视频的 variants 里挑一个可播 hash（优先 fhd/hd/qhd/sd/ld，再 mv）。
func pickMVHash(variants []user_video_collect.VideoVariant) string {
	for _, q := range []string{"fhd", "hd", "qhd", "sd", "ld", "mv"} {
		for _, v := range variants {
			if v.Quality == q && v.Hash != nil && *v.Hash != "" {
				return *v.Hash
			}
		}
	}
	return ""
}
