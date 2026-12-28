package main

// 服务层构造：把 main() 里的「建 client、开库、建玩家、建一堆 service、
// 派生搜索/历史缓存/系统媒体面板 handler、启动听歌时长采样」整块搬到这里，
// 返回一个 appServices 与它的 cleanup。main() 只做启动编排。
//
// 都是纯构造，不含窗口/事件逻辑；行为与原 main() 中的顺序逐行一致。

import (
	"context"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"probe/apiutil"
	"probe/audiooutput"
	"probe/domain"
	"probe/player"
	"probe/plugin"
	"probe/services"
	"probe/store"
)

// newAppServices 构造服务层与派生 handler。cleanup 关闭 SQLite 主资料库。
func newAppServices() (*appServices, func()) {
	client, err := apiutil.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open("")
	if err != nil {
		log.Fatal(err)
	}
	// 资料库是缓存：库文件损坏时自愈（隔离损坏文件 + 重建空库），不再因损坏
	// 直接退出；自愈提示留给界面展示（见 s.libraryNotice）。
	lib, libNotice, err := store.OpenLibraryWithNotice(st.Dir())
	if err != nil {
		// 无法打开文件库（权限 / IO 等）：退回进程内空库继续启动，数据不落盘。
		log.Printf("资料库打开失败，本次使用临时内存空库: %v", err)
		memLib, merr := store.NewInMemoryLibrary()
		if merr != nil {
			log.Fatalf("无法创建内存资料库: %v", merr)
		}
		lib = memLib
		libNotice = "资料库不可用，本次使用临时空库（播放历史与缓存不会保存）"
	}

	// 插件管理器：本地插件根目录在配置目录下的 plugins/。初始化失败只告警，
	// 不阻断启动（插件是可选能力，界面会显示「未接入」）。
	// 打开管理器前先完成上次中断的插件恢复（备份导入崩溃/断电留下的 journal）。
	pluginRoot := filepath.Join(st.Dir(), "plugins")
	if rerr := services.RecoverPluginRestore(pluginRoot); rerr != nil {
		log.Printf("plugin: 恢复上次未完成的插件恢复失败: %v", rerr)
	}
	var plg *plugin.Manager
	if mgr, perr := plugin.OpenManager(pluginRoot); perr != nil {
		log.Printf("plugin: 初始化插件管理器失败: %v", perr)
	} else {
		plg = mgr
	}

	p := player.New()
	// 音频磁盘缓存：分块流的按块 LRU 缓存，减少重复播放/来回 Seek 的网络请求。
	// 目录不可用时静默退回无缓存路径（不影响播放）。
	if dc, derr := player.NewDiskCache(filepath.Join(st.Dir(), "cache", "audio"), 0); derr == nil {
		p.SetDiskCache(dc)
	} else {
		log.Printf("音频磁盘缓存不可用，本次不启用: %v", derr)
	}
	// 播放防休眠：播放时占用一次 mygo.Power.KeepAwake（display=false：屏幕可关、
	// 系统不睡），暂停/停止/自然播完（无续播时）/退出时由 player 释放。获取器
	// 注入到 player，player 包本身不依赖 mygo，便于单测。
	p.SetKeepAwake(func() func() { return mygo.Power.KeepAwake("正在播放音乐", false) })

	// 系统媒体控制（MPRIS/SMTC/MPNowPlaying）：更新系统媒体面板并接收媒体键。
	mediaCtl := services.NewMediaControl()
	s := &appServices{st: st, lib: lib, p: p, mediaCtl: mediaCtl, libraryNotice: libNotice, client: client, audioOutput: audiooutput.New()}
	s.plugin.Store(plg)
	// 恢复上次选择的音频输出设备（PulseAudio/PipeWire）。异步执行：pactl
	// 可能因声卡服务启动慢而阻塞，绝不挡启动。
	go s.restoreAudioOutput()
	// 睡眠定时：墙钟计时，到点暂停播放或退出应用；可选「播完当前曲」（到点
	// 不打断当前曲，等自然播完再执行，期间 SetNext 见 ShouldHaltAtTrackEnd
	// 为真则不续播）。曲目自然播完经 player.SetTrackEndHook 通知它。
	s.sleepTimer = services.NewSleepTimer(time.Now, p.Playing, func(action services.SleepTimerAction) {
		switch action {
		case services.SleepActionPause:
			p.Pause()
		case services.SleepActionQuit:
			if s.requestQuit != nil {
				s.requestQuit()
			}
		}
	})
	p.SetTrackEndHook(func() { s.sleepTimer.OnTrackEnded() })
	// mediaArtGen 递增标记「最近一次请求封面的曲目」；异步下载回来只在仍是
	// 当前曲目时才贴到媒体面板，避免切歌后旧封面晚到覆盖新曲。每次
	// updateNowPlaying 都先无条件递增，切到无封面的新曲也会让旧请求失效。
	var mediaArtGen atomic.Uint64
	s.updateNowPlaying = func(song domain.SearchSong) {
		if mediaCtl == nil {
			return
		}
		gen := mediaArtGen.Add(1)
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
		token := mediaCtl.SetTrack(song.Title, strings.Join(names, "、"), album, dur, nil)
		// 封面位图异步补上：先在面板显示元数据，封面下载完再贴，不阻塞切歌。
		coverURL := song.CoverURL
		if coverURL == "" {
			return
		}
		go func() {
			data, ok := fetchArtworkBytes(coverURL)
			if !ok || mediaArtGen.Load() != gen {
				return
			}
			mediaCtl.SetArtwork(token, data)
		}()
	}

	// 设备身份：首次运行换取 DFID。服务端风控可能只确认不分配（上游
	// register_dev.rs:1-2 已记载），此时按上游语义保持临时身份继续，
	// 不伪造 DFID，也不阻塞启动。
	regCtx, cancelRegister := context.WithTimeout(context.Background(), 8*time.Second)
	if _, err := services.LoadOrRegister(regCtx, st, services.RegisterVia(client)); err != nil {
		log.Printf("设备注册未完成，本次用临时身份: %v", err)
	}
	cancelRegister()

	s.auth = services.NewAuth(st, client)
	if err := s.auth.SetAccounts(lib); err != nil {
		log.Printf("多账号表初始化失败，退回单账号: %v", err)
	}
	// 登录自动续期：墙钟调度，到期前续、失败退避、重启按 SavedAtUnix 恢复。
	// 令牌只在 store 的 0600 文件里流转，日志不打印凭证。
	renewal := services.NewRenewal(s.auth, st)
	stopRenewal := renewal.Start(context.Background())
	s.library = services.NewLibrary(st, lib, client)
	s.discovery = services.NewDiscovery(st, client, nil)
	s.playback = services.NewPlayback(st, lib, client, p)
	// 播放地址域名亲和：按历史成功/失败给 CDN 域名打分并优选，减少取址失败。
	s.playback.SetAffinity(services.NewDomainAffinity(st))
	// 启动恢复上次播放的队列/当前曲（进度在首次播放时 Seek 过去）。
	s.playback.Restore()
	// 投屏：DLNA（SSDP + AVTransport + 中转）与 AirPlay（mDNS + RAOP + PCM tap）。
	// AirPlay 是本机解码的输出路由：本机继续解码供 PCM，扬声器静音；DLNA 才把
	// 音源地址交给远端。自然播完时按队列续播（DLNA 投放不走 SetNext）。
	s.cast = services.NewCast(s.playback.Resolve)
	// 对齐上游 PlaybackService 的 m_cast->audioFormats：DLNA 设备声明不支持
	// ogg 时，取址请求带 omit_ogg，避免发 need_ogg=1 拿回不可播格式。
	s.playback.SetOutputFormatsProvider(s.cast.OutputFormats)
	s.cast.SetLocalPlay(func(ctx context.Context, song domain.SearchSong) error {
		return s.playback.Play(ctx, song)
	})
	s.cast.SetLocalStatus(func() (bool, bool, time.Duration, time.Duration) {
		return p.Playing(), p.HasSource(), p.Position(), p.Duration()
	})
	s.cast.SetLocalMute(p.SetOutputMute)
	s.cast.SetInitialVolume(func() float64 {
		prefs, err := store.LoadPreferences(s.st)
		if err != nil {
			return 1
		}
		return prefs.Volume
	})
	s.cast.SetOnEnded(func() {
		if s.queue == nil {
			return
		}
		song, ok := s.queue.Next()
		if !ok {
			return
		}
		s.cachePlayedSong(song)
		if err := s.playback.RecordPlay(song.ID); err != nil {
			log.Printf("投放续播写播放历史失败: %v", err)
		}
		if s.updateNowPlaying != nil {
			s.updateNowPlaying(song)
		}
		if err := s.cast.PlaySong(context.Background(), song); err != nil {
			log.Printf("投放续播失败: %v", err)
		}
	})
	s.lyrics = services.NewLyrics(st, client)
	s.searchSvc = services.NewSearch(st, client)
	s.history = services.NewHistory(lib)
	s.stats = services.NewStats(lib, s.history)
	s.album = services.NewAlbum(st, client)
	s.artist = services.NewArtist(st, client)
	s.personalFM = services.NewPersonalFM(st, client)
	s.playlistWrite = services.NewPlaylistWrite(st, client)
	// 后台任务中心：歌单导入等长任务在后台运行，界面读取快照渲染。
	s.taskCenter = services.NewTaskService(s.playlistWrite)
	s.favorite = services.NewFavoriteService(s.library, s.playlistWrite)
	s.loginMethods = services.NewLoginMethods(st, client)
	if err := s.loginMethods.SetAccounts(lib); err != nil {
		log.Printf("登录方式多账号表初始化失败，退回单账号: %v", err)
	}
	// SSA 登录挑战：短信/浏览器回执经 sidedt 提交，身份与登录请求同为 DeviceOnly。
	s.verification = services.NewVerification(st, client)
	s.commentWrite = services.NewCommentWrite(st, client)
	s.cloud = services.NewCloud(st, client)
	// 无入口端点接线的服务层：账号资料 / 云端历史 / 歌手分类 / 歌曲资料。
	s.account = services.NewAccount(st, client)
	// B1：会员 / 资产（批量会员 / 已购 / 等级 / 等级榜 + 等级时长上报）。
	s.asset = services.NewAsset(st, client)
	s.cloudHistory = services.NewCloudHistory(st, client)
	s.artistDirectory = services.NewArtistDirectory(st, client)
	s.songInfo = services.NewSongInfo(st, client)
	// 歌曲长尾数据：音质权限（privilege_lite）/ 高潮段（song_climax）/ 上榜详情
	// （song_ranking_filter）/ 歌手图片（images_audio）。
	s.songExtras = services.NewSongExtras(st, client)
	// t6a 资料与推荐：歌曲足迹 / 概念场景 / 收藏智能分类 / 有声书。
	s.songFootprint = services.NewSongFootprint(st, client)
	s.freeListen = services.NewFreeListen(st, client)
	s.discoveryCard = services.NewDiscoveryCard(st, client)
	s.favoriteClassify = services.NewFavoriteClassify(st, client)
	s.audiobook = services.NewAudiobook(st, client)
	// t7 MV：MV 详情/取址/权限/收藏。
	s.mv = services.NewMv(st, client)
	// t6b 传输线：听歌排行/云历史、听歌偏好、备份恢复、云盘上传。
	s.youthHistory = services.NewYouthHistory(st, client)
	s.preference = services.NewPreference(st, client)
	s.backup = services.NewBackup(st)
	s.backup.SetPluginRoot(pluginRoot)
	s.backup.SetPluginReload(func() error {
		if mgr := s.plugin.Load(); mgr != nil {
			return mgr.Reload()
		}
		// 启动时目录不存在/状态损坏导致管理器没建起来：恢复后重新尝试打开。
		mgr, err := plugin.OpenManager(pluginRoot)
		if err != nil {
			return err
		}
		s.plugin.Store(mgr)
		return nil
	})
	s.cloudUpload = services.NewCloudUpload(st, client)
	// t7 音效广场：目录浏览 + 音效文件下载/管理（下载函数用 HTTP GET）。
	s.effects = services.NewEffects(st, client, services.HTTPEffectFetcher(nil))
	// 扩展 P3：一起听（房间/队列同步/聊天/断线重连）。
	s.listenTogether = services.NewListenTogether(st, client)
	s.ltPoller = newListenTogetherPoller(s.listenTogether)
	// t7 听歌识曲（audio_match + 系统音频采集 / 音频文件识别）。
	s.audioMatch = services.NewAudioMatch(st, client)
	// W5 弹幕：歌曲/MV 弹幕读取与发送（默认关闭，见 UI 偏好）。
	s.barrage = services.NewBarrage(st, client)
	// 方向 B：账号安全与资料管理（设备列表/踢线/资料编辑/头像）。
	s.accountSecurity = services.NewAccountSecurity(st, client)
	// t7-social：社交关系（关注/粉丝/好友/访客/黑名单/私信）。
	s.social = services.NewSocial(st, client)
	// 分享：生成深链/落地页/文案并复制到剪贴板；昵称取当前账号快照。
	s.share = services.NewShare(shareClipboard{}, func() string {
		creds, found, err := s.auth.Credentials()
		if err != nil || !found {
			return ""
		}
		return creds.Nickname
	})
	s.queue = s.playback.Queue()

	// 听歌时长上报：逐秒采样播放位置，累计满 60 秒时按上游 ListeningReporter
	// 的账本语义（先 GET 基准、再写 60 秒，不确定结果不重放）上报一次。
	// 未登录/暂停时只复位采样点，不发请求。
	s.reporter = services.NewListeningReporter(st, client)
	// 听歌事件上报（CSCC start/end）：与上面等级账本相互独立。
	s.listenReport = services.NewListenReport(st, client)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if p.Playing() && p.Duration() > 0 {
				s.reporter.Tick(true, true, int64(p.Position()/time.Millisecond), 1)
			} else {
				s.reporter.Tick(false, false, 0, 1)
			}
			// 系统媒体面板状态/进度同步：让 MPRIS 的播放/暂停切换始终基于真实
			// 状态（UI 按钮改状态后 1 秒内也会反映到面板，媒体键随即能恢复）。
			s.syncMediaPlayback()
		}
	}()

	// 每 5 秒把播放现场（队列/下标/进度/模式）写盘，供下次启动恢复。
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			s.playback.SaveState()
		}
	}()

	// 播放历史只存 song_id，最近播放页要显示歌名/歌手/封面，因此在开始播放时
	// 把歌曲元数据一并写进 SQLite 的 songs 缓存表（下次读历史即可关联）。
	// 缓存写入是辅助数据，失败只记日志，不影响播放。
	s.cachePlayedSong = func(song domain.SearchSong) {
		if err := lib.UpsertSongs([]domain.SongSummary{song.SongSummary}); err != nil {
			log.Printf("缓存播放歌曲元数据失败: %v", err)
		}
	}

	// 后台回调改 UI 必须走 windows.update。窗口未就绪（含 Tester 无窗口）时
	// 直接执行 fn——此时调用方即 UI 线程，无并发问题。
	s.updater = func(fn func()) { wins.update(fn) }
	// 任务状态变化（后台 goroutine）触发一次界面重绘；UI 每帧读快照。
	if s.taskCenter != nil {
		s.taskCenter.OnChange(func() { s.updater(func() {}) })
	}

	// 自动续播：自然播完取队列下一首，取址成功才续；播放历史在这里补记
	// （自动续播不经过 PlaybackService.Play）。
	p.SetNext(func(ctx context.Context) (player.Source, bool, error) {
		// 自然播完切点：先作废在途的伴奏/重取址请求，避免旧结果覆盖新曲。
		s.playback.InvalidatePendingPlay()
		// 自然播完切点：先用结束曲的最终媒体位置结算它的听歌时长，并清空归属。
		// 与手动 Play 共用同一结算函数（switchListenedSong），这样连播时每一曲的
		// 时长都记到它自己名下，不会漏结算或错记到上一曲。无论后续是否续播成功，
		// 结束曲都已真实播完，先结算。
		s.switchListenedSong("", int64(p.Position()/time.Millisecond))
		// 睡眠定时「播完当前曲」：到点且等曲末时，在这里确定性地触发动作并
		// 不续播（让当前曲自然收尾）。放在这里而不是自然播完钩子里，是为了
		// 避免与续播判定竞争——若钩子先清掉 pending，这里就会误判可续播。
		if s.sleepTimer != nil && s.sleepTimer.ShouldHaltAtTrackEnd() {
			s.sleepTimer.OnTrackEnded()
			return player.Source{}, false, nil
		}
		song, ok := s.queue.Next()
		if !ok {
			return player.Source{}, false, nil
		}
		s.cachePlayedSong(song)
		if err := s.playback.RecordPlay(song.ID); err != nil {
			log.Printf("写入播放历史失败: %v", err)
		}
		src, prepared := s.takePreparedNext(song.ID)
		if !prepared {
			var err error
			src, err = s.playback.Resolve(ctx, song)
			if err != nil {
				return player.Source{}, false, err
			}
		}
		// 续播成功：把听歌归属切到新曲（起播后按它结算时长）。
		s.setListenedSong(song.ID)
		s.updateNowPlaying(song)
		return src, true, nil
	})
	go s.crossfadeLoop()

	// 搜索每次重新合成身份：登录后必须用新凭证，不能沿用启动时的匿名快照。
	s.search = func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, err
		}
		return services.SearchFunc(client, id)(ctx, keyword)
	}
	// 分页搜索：带上 page/pageSize，返回是否还有更多；搜索页「加载更多」用。
	s.searchPage = func(ctx context.Context, keyword string, page, pageSize uint32) ([]domain.SearchSong, bool, error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, false, err
		}
		return services.SearchPageFunc(client, id)(ctx, keyword, page, pageSize)
	}
	// 搜索页各 kind 页签：同样每次重新合成身份，返回带 page/total 的分页结果。
	// MV 页签暂不接后端（MV 详情/播放属后续 MV 待办），留 nil 让界面显示
	// 「MV 搜索待 MV 待办接入」的诚实空态，不伪造结果。
	s.searchAlbums = func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, err
		}
		return services.SearchAlbumsPageFunc(client, id)(ctx, keyword, page, pageSize)
	}
	s.searchArtists = func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.ArtistSummary], error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, err
		}
		return services.SearchArtistsPageFunc(client, id)(ctx, keyword, page, pageSize)
	}
	s.searchPlaylists = func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.PlaylistSummary], error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, err
		}
		return services.SearchPlaylistsPageFunc(client, id)(ctx, keyword, page, pageSize)
	}
	s.searchLyrics = func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.LyricHit], error) {
		id, err := services.Identity(st)
		if err != nil {
			return nil, err
		}
		return services.SearchLyricsPageFunc(client, id)(ctx, keyword, page, pageSize)
	}

	return s, func() {
		// 退出前结算当前曲的听歌时长，再关库（关库后写入会失败）。
		stopRenewal()
		if s.cast != nil {
			s.cast.Close()
		}
		s.playback.FlushListenedDuration()
		lib.Close()
	}
}

// syncMediaPlayback 把播放器当前的播放/暂停与进度同步到系统媒体面板。
// 供每秒定时器与媒体命令处理后调用；mediaCtl/player 缺失时静默。
func (s *appServices) syncMediaPlayback() {
	if s == nil || s.mediaCtl == nil || s.p == nil {
		return
	}
	s.mediaCtl.SetPlaying(s.p.Playing(), s.p.Position())
}

// artworkHTTPClient 限制单次封面下载时长，避免后台 goroutine 永久挂住。
var artworkHTTPClient = &http.Client{Timeout: 15 * time.Second}

// fetchArtworkBytes 下载封面位图供系统媒体面板显示（MPRIS/SMTC）。只做无凭证
// 依赖的 GET，8 MiB 上限；日志纪律：绝不打印含签名参数的 URL。
func fetchArtworkBytes(url string) ([]byte, bool) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, false
	}
	resp, err := artworkHTTPClient.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false
	}
	const maxArtworkBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxArtworkBytes+1))
	if err != nil || len(data) > maxArtworkBytes {
		return nil, false
	}
	return data, true
}
