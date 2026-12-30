package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	mygoupdater "github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/transfer"

	"probe/api/audioeffect"
	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/api/discoverycards"
	"probe/api/images_audio"
	"probe/api/playlist_sort"
	"probe/api/playlist_update"
	"probe/api/privilege_lite"
	"probe/api/search_lyric"
	"probe/api/user_preference"
	"probe/api/user_preference_update"
	"probe/api/videokit"
	"probe/apiutil"
	"probe/audiooutput"
	"probe/domain"
	"probe/internal/platform"
	"probe/player"
	"probe/plugin"
	"probe/services"
	"probe/store"
	appui "probe/ui"
)

// appServices 是服务层实例与由它们派生的 handler 的集合：newAppServices
// （services_setup.go）构造它，buildShellDeps 用它装配 appui.ShellDeps。
// 这样 main() 只做启动编排，不掺服务构造与字段映射。
type appServices struct {
	st       *store.Store
	lib      *store.Library
	p        *player.Player
	queue    *services.Queue
	mediaCtl *services.MediaControlService
	// client 是 apiutil.Client，供网络增强（DoH / 系统代理）设置项开关。
	client *apiutil.Client
	// libraryNotice 是资料库打开期的可展示提示（损坏自愈/降级空库），空串表示正常。
	libraryNotice string
	// audioOutput 是 Linux 输出设备枚举/切换（pactl / wpctl）；启动时恢复上次选择。
	audioOutput *audiooutput.Manager
	// 双轨交叠：Preload 解析好的下一首（song_id + source），供曲末前交叠复用，
	// 避免窗口内二次取址拿到不同签名 URL。
	preparedMu         sync.Mutex
	preparedNextID     string
	preparedNextSource player.Source

	search     func(ctx context.Context, keyword string) ([]domain.SearchSong, error)
	searchPage func(ctx context.Context, keyword string, page, pageSize uint32) ([]domain.SearchSong, bool, error)

	searchAlbums    func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error)
	searchArtists   func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.ArtistSummary], error)
	searchPlaylists func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.PlaylistSummary], error)
	searchLyrics    func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.LyricHit], error)
	searchMvs       func(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.MvSummary], error)

	cachePlayedSong  func(song domain.SearchSong)
	updateNowPlaying func(song domain.SearchSong)

	updater func(fn func())

	reporter     *services.ListeningReporter
	listenReport *services.ListenReportService

	// sleepTimer 是睡眠定时（定时关闭）；requestQuit 在窗口装配后接 desktop.quit，
	// 供定时动作「退出应用」调用。
	sleepTimer  *services.SleepTimer
	requestQuit func()

	playback        *services.PlaybackService
	cast            *services.CastService
	discovery       *services.DiscoveryService
	personalFM      *services.PersonalFMService
	searchSvc       *services.SearchService
	library         *services.LibraryService
	playlistWrite   *services.PlaylistWriteService
	taskCenter      *services.TaskService
	history         *services.HistoryService
	stats           *services.StatsService
	account         *services.AccountService
	asset           *services.AssetService
	cloudHistory    *services.CloudHistoryService
	artistDirectory *services.ArtistDirectoryService
	songInfo        *services.SongInfoService
	mv              *services.MvService
	effects         *services.EffectsService
	commentWrite    *services.CommentWriteService
	favorite        *services.FavoriteService
	album           *services.AlbumService
	artist          *services.ArtistService
	lyrics          *services.LyricsService
	cloud           *services.CloudService
	auth            *services.AuthService
	loginMethods    *services.LoginMethodsService
	verification    *services.VerificationService
	accountSecurity *services.AccountSecurityService
	// t7-social：社交关系（关注/粉丝/好友/访客/黑名单/私信）
	social *services.SocialService
	// 分享编排（生成 app 深链 / web 落地页 / 分享文案并复制剪贴板；解析分享目标）。
	share *services.ShareService
	// t6a 资料与推荐
	songFootprint *services.SongFootprintService
	freeListen    *services.FreeListenService
	// W3：概念推荐卡（single/recommend/tag）。
	discoveryCard    *services.DiscoveryCardService
	favoriteClassify *services.FavoriteClassifyService
	audiobook        *services.AudiobookService
	// 歌曲长尾数据（音质权限 / 高潮段 / 上榜详情 / 歌手图片）
	songExtras *services.SongExtrasService
	// t6b 传输线 UI
	youthHistory *services.YouthHistoryService
	preference   *services.PreferenceService
	backup       *services.BackupService
	cloudUpload  *services.CloudUploadService
	// 插件系统：本地插件安装/启停/授权/卸载与扩展点（plugin 包）。
	// 备份恢复在后台可能重新 OpenManager 并替换指针，读写统一走 atomic。
	plugin atomic.Pointer[plugin.Manager]

	// 扩展 P3：一起听
	listenTogether *services.ListenTogetherService
	ltPoller       *listenTogetherPoller

	// t7 听歌识曲
	audioMatch *services.AudioMatchService

	// W5 弹幕
	barrage *services.BarrageService

	// 听歌时长归属：listenedSongID 是本曲数据库 song_id 的当前归属。切歌时
	// （手动 Play 或自动续播 SetNext）都用它把「上一曲」的媒体播放位置结算进
	// 其最近一条播放历史，再把归属切到新曲。两条切曲路径共用 switchListenedSong，
	// 避免自动续播漏结算或把时长记到错误歌曲上。
	listenMu       sync.Mutex
	listenedSongID string
}

// shellHandlers 是 ShellDeps 里跨窗口/进程的回调，由 main() 的窗口装配提供。
type shellHandlers struct {
	toggleMini               func()
	toggleDesktopLyrics      func()
	showMain                 func()
	quit                     func()
	applyGlobalShortcuts     func(bool, map[string]string)
	resizeDesktopLyrics      func(int, int)
	desktopLyricPosition     func() (int, int)
	desktopLyricSize         func() (int, int)
	moveDesktopLyrics        func(int, int)
	saveDesktopLyricWindow   func(int, int, int, int) error
	resetDesktopLyricWindow  func() (int, int)
	setDesktopLyricLock      func(bool) error
	setDesktopLyricHotspot   func(int, int, int, int)
	clearDesktopLyricHotspot func()
	closeChoice              func(bool)
}

// switchListenedSong 是手动 Play 与自动续播共用的切曲结算：把「上一曲」的
// 媒体播放位置 positionMS 累加进它最近一条播放历史，然后把听歌归属切到
// nextSongID。positionMS<=0 或上一曲为空时只切归属，不写时长。
func (a *appServices) switchListenedSong(nextSongID string, positionMS int64) {
	a.listenMu.Lock()
	prev := a.listenedSongID
	a.listenedSongID = nextSongID
	a.listenMu.Unlock()
	if prev == "" || positionMS <= 0 {
		return
	}
	if err := a.playback.AddListenedDuration(prev, positionMS); err != nil {
		log.Printf("services: 结算听歌时长失败: %v", err)
	}
}

// setListenedSong 只更新听歌归属（起播成功后把当前曲记为结算对象）。
func (a *appServices) setListenedSong(songID string) {
	a.listenMu.Lock()
	a.listenedSongID = songID
	a.listenMu.Unlock()
}

// restoreAudioOutput 在启动时恢复上次选择的输出设备。设备已断开或没有
// PulseAudio/PipeWire 时保持系统默认；失败只记日志，不阻断启动。
func (a *appServices) restoreAudioOutput() {
	if a == nil || a.audioOutput == nil || a.st == nil {
		return
	}
	prefs, err := store.LoadPreferences(a.st)
	if err != nil || strings.TrimSpace(prefs.AudioOutputDevice) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.audioOutput.Ensure(ctx, prefs.AudioOutputDevice); err != nil {
		log.Printf("音频输出: 恢复上次设备失败: %v", err)
	}
}

// mapAudioMatchResult 把 services.AudioMatchResult 映射成 UI DTO。
func mapAudioMatchResult(res *services.AudioMatchResult) *appui.AudioMatchResult {
	if res == nil {
		return nil
	}
	out := &appui.AudioMatchResult{Matches: make([]appui.AudioMatchMatch, 0, len(res.Matches))}
	for _, m := range res.Matches {
		out.Matches = append(out.Matches, appui.AudioMatchMatch{
			Song:       m.Song,
			Distance:   m.Distance,
			Confidence: m.Confidence,
			TimeOffset: m.TimeOffset,
		})
	}
	return out
}

func buildShellDeps(s *appServices, h shellHandlers) appui.ShellDeps {
	// 按域拆分后逐组装配；具体字段见各 wire<Group>Deps（wiredeps.go 末尾）。
	var deps appui.ShellDeps
	s.wireAccountSocialDeps(&deps, h)
	s.wireArtistAlbumDeps(&deps, h)
	s.wireAudioMatchDeps(&deps, h)
	s.wireBarrageDeps(&deps, h)
	s.wireClipboardDeps(&deps, h)
	s.wireCloudDeps(&deps, h)
	s.wireCommentDeps(&deps, h)
	s.wireCoreDeps(&deps, h)
	s.wireDesktopLyricDeps(&deps, h)
	s.wireDiscoveryDeps(&deps, h)
	s.wireEffectsDeps(&deps, h)
	s.wireLibraryDeps(&deps, h)
	s.wireListenTogetherDeps(&deps, h)
	s.wireLoginDeps(&deps, h)
	s.wireLyricsDeps(&deps, h)
	s.wireMVDeps(&deps, h)
	s.wireNetworkDeps(&deps, h)
	s.wirePlaybackDeps(&deps, h)
	s.wirePluginDeps(&deps, h)
	s.wireSearchDeps(&deps, h)
	s.wireSettingsDeps(&deps, h)
	s.wireSongInfoDeps(&deps, h)
	s.wireStartupDeps(&deps, h)
	s.wireTaskDeps(&deps, h)
	s.wireUpdateDeps(&deps, h)
	s.wireW3Deps(&deps, h)
	s.wireWindowDeps(&deps, h)
	return deps
}

// mapMvDetail 把 api 层 videokit.Video 映射成界面 MvDetail（MV 页用）。
func mapMvDetail(video *videokit.Video) *appui.MvDetail {
	if video == nil {
		return nil
	}
	detail := &appui.MvDetail{
		Title:           video.Title,
		CoverURL:        video.CoverURL,
		Description:     video.Description,
		PublishedAt:     video.PublishedAt,
		DurationMS:      video.DurationMS,
		PlayCount:       video.PlayCount,
		CollectionCount: video.CollectionCount,
	}
	if video.ID != nil {
		detail.ID = strconv.FormatUint(*video.ID, 10)
	}
	if video.SongID != nil {
		detail.CommentID = *video.SongID
	}
	for _, a := range video.Artists {
		if strings.TrimSpace(a.Name) != "" {
			detail.Artists = append(detail.Artists, a.Name)
		}
	}
	return detail
}

// mapBarrageData 把 services.BarragePage 映射成界面 BarrageData。
func mapBarrageData(page *services.BarragePage) *appui.BarrageData {
	if page == nil {
		return nil
	}
	out := &appui.BarrageData{ResourceID: page.ResourceID, Total: page.Total}
	out.Comments = make([]appui.BarrageItem, 0, len(page.Comments))
	for _, c := range page.Comments {
		out.Comments = append(out.Comments, appui.BarrageItem{
			Content: c.Content, UserID: c.UserID, Mine: c.Mine,
		})
	}
	return out
}

// mapLyricDoc 把 services.Lyrics 映射成界面 LyricDoc，逐字时间轴一并搬过去
// （ui 侧靠 Words 判断按字高亮还是整行高亮）。
func mapLyricDoc(doc *services.Lyrics) *appui.LyricDoc {
	if doc == nil {
		return nil
	}
	lines := make([]appui.LyricLine, 0, len(doc.Lines))
	for _, line := range doc.Lines {
		var words []appui.LyricWord
		if len(line.Words) > 0 {
			words = make([]appui.LyricWord, 0, len(line.Words))
			for _, w := range line.Words {
				words = append(words, appui.LyricWord{At: w.At, Duration: w.Duration, Text: w.Text})
			}
		}
		lines = append(lines, appui.LyricLine{At: line.At, Text: line.Text,
			Translation: line.Translation, Romanization: line.Romanization, Words: words})
	}
	return &appui.LyricDoc{Lines: lines}
}

// mapLyricCandidates 把 search_lyric.Candidate 映射成界面 LyricCandidate。
func mapLyricCandidates(cands []search_lyric.Candidate) []appui.LyricCandidate {
	out := make([]appui.LyricCandidate, 0, len(cands))
	for _, c := range cands {
		row := appui.LyricCandidate{
			SourceID: c.SourceID, AccessKey: c.AccessKey,
			Title: c.Title, Artist: c.Artist, Nickname: c.Nickname,
			SourceLabel: c.SourceLabel, Language: c.Language,
		}
		if c.DurationMS != nil {
			row.DurationMS = *c.DurationMS
			row.HasDuration = true
		}
		if c.WordTimed != nil {
			row.WordTimed = *c.WordTimed
		}
		if c.Scrollable != nil {
			row.Scrollable = *c.Scrollable
		}
		if c.Score != nil {
			row.Score = *c.Score
		}
		out = append(out, row)
	}
	return out
}

// eqStateFromPrefs 把偏好里的 EQ 字段映射成界面 EQState（空增益按平直）。
func eqStateFromPrefs(prefs store.Preferences) appui.EQState {
	st := appui.EQState{
		Enabled: prefs.EQEnabled,
		Bypass:  prefs.EQBypass,
		Preamp:  prefs.EQPreamp,
		Preset:  prefs.EQPreset,
	}
	for i := 0; i < len(st.Gains) && i < len(prefs.EQGains); i++ {
		st.Gains[i] = prefs.EQGains[i]
	}
	if st.Preset == "" {
		st.Preset = "flat"
	}
	return st
}

// eqSettings 把界面 EQState 映射成 player.EQSettings。
func eqSettings(eq appui.EQState) player.EQSettings {
	var s player.EQSettings
	s.Enabled = eq.Enabled
	s.Bypass = eq.Bypass
	s.Preamp = eq.Preamp
	for i := 0; i < player.EQBands && i < len(eq.Gains); i++ {
		s.Gains[i] = eq.Gains[i]
	}
	return s
}

// crossfadeSettings 把界面的淡变参数（开关 / 毫秒 / 曲线名）映射成
// player.CrossfadeSettings。曲线名 "linear" 为线性，其余按等功率。
func crossfadeSettings(enabled bool, durationMS int, curve string) player.CrossfadeSettings {
	c := player.FadeEqualPower
	if curve == "linear" {
		c = player.FadeLinear
	}
	return player.CrossfadeSettings{
		Enabled:  enabled,
		Duration: time.Duration(durationMS) * time.Millisecond,
		Curve:    c,
	}
}

// mapStatWindow 把 store 的统计窗口映射成界面 view model。
func mapStatWindow(w store.StatWindow) appui.StatsWindow {
	return appui.StatsWindow{
		Since:           w.Since,
		TotalPlays:      w.TotalPlays,
		TotalListenedMS: w.TotalListenedMS,
		TopSongs:        mapStatEntries(w.TopSongs),
		TopArtists:      mapStatEntries(w.TopArtists),
		TopAlbums:       mapStatEntries(w.TopAlbums),
	}
}

// mapStatEntries 把统计榜单映射成界面 view model。
func mapStatEntries(entries []store.StatEntry) []appui.StatEntry {
	out := make([]appui.StatEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, appui.StatEntry{
			Title: e.Title, Subtitle: e.Subtitle, CoverURL: e.CoverURL,
			PlayCount: e.PlayCount, ListenedMS: e.ListenedMS,
		})
	}
	return out
}

// rawText 把 JSON 原始值转成展示文本：字符串去引号，数字/布尔原样，缺失给空串。
func rawText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	s := strings.TrimSpace(string(raw))
	if s == "null" {
		return ""
	}
	return strings.Trim(s, `"`)
}

// commentImages 把 api/comment 的配图映射成 UI 视图模型。
func commentImages(in []comment.Image) []appui.CommentImage {
	if len(in) == 0 {
		return nil
	}
	out := make([]appui.CommentImage, 0, len(in))
	for _, img := range in {
		out = append(out, appui.CommentImage{URL: img.URL, Width: img.Width, Height: img.Height})
	}
	return out
}

// prefWeightView 把 user_preference 的权重偏好映射成界面视图：原文保留，
// 解析出的权重按键排序拼成可读摘要（避免 map 迭代顺序抖动）。
func prefWeightView(w user_preference.WeightPreference) appui.PreferenceWeightView {
	out := appui.PreferenceWeightView{}
	if w.Encoded != nil {
		out.Encoded = *w.Encoded
	}
	if w.Weights != nil {
		keys := make([]string, 0, len(w.Weights))
		for k := range w.Weights {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+strconv.FormatFloat(w.Weights[k], 'f', 2, 64))
		}
		out.Summary = strings.Join(parts, "、")
	}
	return out
}

// ---------------- 音效广场 UI 适配 ----------------

func valueU32(p *uint32) uint32 {
	if p == nil {
		return 0
	}
	return *p
}

func toEffectRow(e audioeffect.Effect) appui.EffectRow {
	return appui.EffectRow{
		ID: e.ID, Name: e.Name, Author: e.Author, Intro: e.Intro, IconURL: e.IconURL,
		Labels: e.Labels, UserCount: e.UserCount, Source: e.Source,
		SoundURLs: e.SoundURLs, VPFURLs: e.VPFURLs, FileSize: e.FileSize,
		UnavailableReason: derefString(e.UnavailableReason),
	}
}

func effectListPage(p domain.Page[audioeffect.Effect]) *appui.EffectListPage {
	rows := make([]appui.EffectRow, 0, len(p.Items))
	for _, e := range p.Items {
		rows = append(rows, toEffectRow(e))
	}
	return &appui.EffectListPage{Rows: rows, Page: valueU32(p.Page), PageSize: valueU32(p.PageSize), Total: p.Total}
}

func toEffectFileRow(f services.EffectFile) appui.EffectFileRow {
	return appui.EffectFileRow{
		ID: f.ID, Name: f.Name, Source: f.Source, Author: f.Author,
		SoundPath: f.SoundPath, VPFPath: f.VPFPath, SizeBytes: f.SizeBytes, DownloadedAt: f.DownloadedAt,
	}
}

// ---- 扩展 P3：一起听 ----

// listenTogetherPoller 按房间维护断线重连协调器（ListenTogetherSync 是有状态的：
// lastHeartbeat / 重连计数），避免每次轮询重建、丢失心跳节奏。
type listenTogetherPoller struct {
	mu    sync.Mutex
	svc   *services.ListenTogetherService
	syncs map[string]*services.ListenTogetherSync
}

func newListenTogetherPoller(svc *services.ListenTogetherService) *listenTogetherPoller {
	return &listenTogetherPoller{svc: svc, syncs: map[string]*services.ListenTogetherSync{}}
}

func (p *listenTogetherPoller) tick(ctx context.Context, roomID string, heartbeatSeconds uint64) (services.ListenTogetherTick, int, error) {
	p.mu.Lock()
	coord := p.syncs[roomID]
	if coord == nil {
		coord = p.svc.NewSync(roomID, heartbeatSeconds)
		p.syncs[roomID] = coord
	}
	p.mu.Unlock()
	res := coord.Tick(ctx, time.Now())
	return res, coord.Reconnects(), res.Err
}

func (p *listenTogetherPoller) forget(roomID string) {
	p.mu.Lock()
	delete(p.syncs, roomID)
	p.mu.Unlock()
}

// buildListenRoomView 汇总房间信息：会话状态（房主/心跳）+ 详情 + 成员 + 队列 +
// 最新聊天。详情失败不影响基础会话展示；成员/队列/聊天各自容错。
func buildListenRoomView(ctx context.Context, svc *services.ListenTogetherService, roomID string) (*appui.LTRoomView, error) {
	session, err := svc.RoomState(ctx, roomID)
	if err != nil {
		return nil, err
	}
	v := &appui.LTRoomView{ID: roomID}
	if session != nil {
		if session.RoomID != "" {
			v.ID = session.RoomID
		}
		v.Name = session.Name
		v.ChatCode = session.ChatCode
		v.ActiveCode = session.ActiveCode
		if session.ChatCode != nil {
			v.ChatEnabled = *session.ChatCode == 1
		}
		if session.Owner != nil {
			v.IsOwner = *session.Owner
		}
		if session.HeartbeatSec != nil {
			v.HeartbeatSec = *session.HeartbeatSec
		}
		if session.OwnerProfile != nil {
			v.OwnerID = session.OwnerProfile.ID
			v.OwnerName = session.OwnerProfile.Name
		}
	}
	if detail, derr := svc.Detail(ctx, roomID); derr == nil && detail != nil {
		if detail.Name != "" {
			v.Name = detail.Name
		}
		v.MemberCount = detail.MemberCount
		v.OwnerID = detail.Owner.ID
		v.OwnerName = detail.Owner.Name
		if detail.BackgroundURL != nil {
			v.BackgroundURL = *detail.BackgroundURL
		}
		if detail.ChatCode != nil {
			v.ChatCode = detail.ChatCode
			v.ChatEnabled = *detail.ChatCode == 1
		}
		if detail.PrivacyCode != nil {
			v.PrivacyCode = detail.PrivacyCode
		}
		if detail.ActiveCode != nil {
			v.ActiveCode = detail.ActiveCode
		}
	}
	if members, merr := svc.Members(ctx, roomID, 50); merr == nil && members != nil {
		for _, m := range members.Items {
			v.Members = append(v.Members, appui.LTMember{ID: m.ID, Name: m.Name, AvatarURL: strDeref(m.AvatarURL)})
		}
	}
	if pl, perr := svc.Playlist(ctx, roomID, nil); perr == nil && pl != nil {
		v.Version = pl.Version
		for _, item := range pl.Items {
			v.Queue = append(v.Queue, listenTogetherSong(item.Song))
		}
	}
	if page, cerr := svc.ChatHistory(ctx, roomID, ""); cerr == nil && page != nil {
		for _, m := range page.Items {
			v.Chat = append(v.Chat, appui.LTChatMessageView{
				ID: m.ID, AuthorName: m.Author.Name, AuthorAvatar: strDeref(m.Author.AvatarURL),
				Text: m.Text, SentAt: m.SentAtSeconds,
			})
		}
	}
	return v, nil
}

// listenTogetherSong 把房间歌曲（含房间事实）映射成与搜索/歌单一致的 SearchSong。
func listenTogetherSong(s domain.DiscoverySong) domain.SearchSong {
	facts := domain.CatalogSongFacts{
		PaymentType:      s.Metadata.PaymentType,
		FailureCode:      s.Metadata.FailureCode,
		OldCopyrightCode: s.Metadata.OldCopyrightCode,
		Resources:        s.Metadata.Resources,
	}
	rights := s.Metadata.Rights
	facts.Rights = &rights
	return domain.SearchSong{AudioID: s.Metadata.AudioID, SongSummary: s.SongSummary, Metadata: facts}
}

func strDeref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func u64Deref(v *uint64) uint64 {
	if v == nil {
		return 0
	}
	return *v
}

func boolDeref(v *bool) bool {
	if v == nil {
		return false
	}
	return *v
}

// shareClipboard 把 services.ShareCopier 接口适配到 mygo 剪贴板（写文本）。
type shareClipboard struct{}

func (shareClipboard) WriteText(text string) error {
	return mygo.Clipboard.Write(transfer.TextData(text))
}

// mapSongQuality 把 privilege_lite 的音质权限映射成资料页徽标（标准/高品/无损/
// Hi-Res 四档，present 表示该资源提供该档）。
func mapSongQuality(r domain.ResourcePrivileges) *appui.SongQualityView {
	present := map[string]bool{}
	add := func(q string) {
		if q = strings.ToLower(strings.TrimSpace(q)); q != "" {
			present[q] = true
		}
	}
	add(r.Primary.Quality)
	for _, v := range r.Variants {
		add(v.Quality)
	}
	if r.OGGStandard != nil {
		present["128"] = true
	}
	if r.OGGHigh != nil {
		present["320"] = true
	}
	view := &appui.SongQualityView{}
	for _, b := range []struct{ label, key string }{
		{"标准", "128"}, {"高品", "320"}, {"无损", "flac"}, {"Hi-Res", "high"},
	} {
		view.Badges = append(view.Badges, appui.QualityBadge{Label: b.label, Available: present[b.key]})
	}
	return view
}

// 以下各函数由原 buildShellDeps 的巨型复合字面量按域拆分而来：
// 每个函数只装配 ShellDeps 中同一域的一组字段，必要的局部别名在此处从
// *appServices / shellHandlers 重新取，闭包捕获语义不变（含 reportMixID 等进程内状态）。

func (s *appServices) wireAccountSocialDeps(d *appui.ShellDeps, h shellHandlers) {
	account := s.account
	accountSecurity := s.accountSecurity
	asset := s.asset
	auth := s.auth
	backup := s.backup
	preference := s.preference
	social := s.social
	youthHistory := s.youthHistory
	d.Social = socialDeps(social)
	d.Account = func(ctx context.Context) (*appui.AccountInfo, error) {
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
	}
	d.Asset = func(ctx context.Context) (*appui.AssetInfo, error) {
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
	}
	d.PurchasedSongs = func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.SearchSong], error) {
		return asset.PurchasedSongs(ctx, page, pageSize)
	}
	d.PurchasedAlbums = func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
		return asset.PurchasedAlbums(ctx, page, pageSize)
	}
	d.ListenRank = func(ctx context.Context, kind uint32) (*appui.ListenRankView, error) {
		r, err := youthHistory.ListenRank(ctx, kind)
		if err != nil || r == nil {
			return nil, err
		}
		return &appui.ListenRankView{
			ListenTotal: r.ListenTotal, TotalWeek: r.TotalWeek,
			TotalHistory: r.TotalHistory, Songs: r.Songs,
		}, nil
	}
	d.YouthPlayHistory = func(ctx context.Context, cursor string) (*appui.YouthHistoryPage, error) {
		p, err := youthHistory.PlayHistory(ctx, cursor)
		if err != nil || p == nil {
			return nil, err
		}
		items := make([]appui.YouthHistoryItem, 0, len(p.Items))
		for _, it := range p.Items {
			items = append(items, appui.YouthHistoryItem{
				Song: it.Song, PlayCount: it.PlayCount, PlayedAt: it.PlayedAt,
			})
		}
		return &appui.YouthHistoryPage{Items: items, Cursor: p.Cursor, HasMore: p.HasMore}, nil
	}
	d.LoadPreference = func(ctx context.Context) (*appui.PreferenceView, error) {
		p, err := preference.Load(ctx)
		if err != nil || p == nil {
			return nil, err
		}
		v := &appui.PreferenceView{
			Languages:      prefWeightView(p.Languages),
			Styles:         prefWeightView(p.Styles),
			Recommendation: prefWeightView(p.Recommendation),
		}
		if p.RecommendationMode != nil {
			v.RecommendationMode = *p.RecommendationMode
		}
		if p.Gender != nil {
			v.Gender = *p.Gender
		}
		if p.Age != nil {
			v.Age = *p.Age
		}
		return v, nil
	}
	d.SavePreference = func(ctx context.Context, patch appui.PreferencePatch) error {
		return preference.Update(ctx, user_preference_update.Query{
			RecommendationMode: patch.RecommendationMode,
			Gender:             patch.Gender,
			Age:                patch.Age,
		})
	}
	d.Accounts = func() ([]appui.AccountRow, error) {
		list, err := auth.Accounts()
		if err != nil {
			return nil, err
		}
		out := make([]appui.AccountRow, 0, len(list))
		for _, a := range list {
			out = append(out, appui.AccountRow{
				UserID: a.UserID, Nickname: a.Nickname, AvatarURL: a.AvatarURL, Active: a.Active,
			})
		}
		return out, nil
	}
	d.SwitchAccount = auth.SwitchAccount
	d.DeleteAccount = auth.DeleteAccount
	d.ImportAccount = func(text string) error {
		_, err := auth.ImportAccount(text)
		return err
	}
	d.ExportBackup = backup.Export
	d.ImportBackup = backup.Import
	d.DeviceSessions = func(ctx context.Context) ([]appui.DeviceSession, error) {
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
	}
	d.KickDevice = func(ctx context.Context, row appui.DeviceSession) error {
		return accountSecurity.KickDevice(ctx, domain.LoginDevice{
			ID: row.ID, TransportFingerprint: row.TransportFingerprint,
			Model: row.Model, Platform: row.Platform, Location: row.Location,
			LoginType: row.LoginType, ActiveAtSeconds: row.ActiveAtSeconds,
			AppID: row.AppID, ClientVersion: row.ClientVersion, Current: row.Current,
		})
	}
	d.UpdateProfile = func(ctx context.Context, patch appui.ProfilePatch) error {
		return accountSecurity.UpdateProfile(ctx, services.ProfilePatch{
			Nickname: patch.Nickname, Gender: patch.Gender, Birthday: patch.Birthday,
			Signature: patch.Signature, Province: patch.Province, City: patch.City,
		})
	}
	d.UploadAvatar = accountSecurity.UploadAvatar
	d.UpdateAvatar = func(ctx context.Context, fileName string) (appui.AvatarUpdate, error) {
		res, err := accountSecurity.UpdateAvatar(ctx, fileName)
		if err != nil || res == nil {
			return appui.AvatarUpdate{}, err
		}
		return appui.AvatarUpdate{AvatarURL: res.AvatarURL, ReviewPending: res.ReviewPending}, nil
	}
}

func (s *appServices) wireArtistAlbumDeps(d *appui.ShellDeps, h shellHandlers) {
	album := s.album
	artist := s.artist
	artistDirectory := s.artistDirectory
	d.ArtistDirectory = func(ctx context.Context, sex, category, musician uint32) (*appui.ArtistDirectoryPage, error) {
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
	}
	d.AlbumAudios = func(ctx context.Context, albumID uint64) (*appui.AlbumExtraView, error) {
		cats, err := s.audiobook.Categories(ctx, []uint64{albumID})
		if err != nil {
			return nil, err
		}
		view := &appui.AlbumExtraView{}
		if cat, ok := cats[strconv.FormatUint(albumID, 10)]; ok {
			view.Category = strconv.FormatUint(uint64(cat), 10)
			view.Audiobook = services.IsAudiobook(cat)
		}
		if audios, aerr := s.album.Audios(ctx, albumID, 1, 1); aerr == nil && audios != nil && audios.Detail != nil {
			view.DurationMS = audios.Detail.DurationMS
			view.Tags = audios.Detail.Tags
			view.RatingCount = audios.Detail.RatingCount
		}
		return view, nil
	}
	d.AudiobookSearch = func(ctx context.Context, keyword string, page, pageSize uint32) ([]appui.AlbumExtraCard, error) {
		pageRes, err := s.audiobook.SearchAlbums(ctx, keyword, page, pageSize)
		if err != nil || pageRes == nil {
			return nil, err
		}
		out := make([]appui.AlbumExtraCard, 0, len(pageRes.Items))
		for _, a := range pageRes.Items {
			var id uint64
			if a.ID != nil {
				id = *a.ID
			}
			names := make([]string, 0, len(a.Artists))
			for _, artist := range a.Artists {
				if artist.Name != "" {
					names = append(names, artist.Name)
				}
			}
			var count *uint64
			if a.SongCount != nil {
				v := uint64(*a.SongCount)
				count = &v
			}
			out = append(out, appui.AlbumExtraCard{
				AlbumID: id, Title: a.Title, Creator: strings.Join(names, "、"),
				CoverURL: a.CoverURL, SongCount: count,
			})
		}
		return out, nil
	}
	d.AlbumDetail = func(ctx context.Context, albumID uint64) (*appui.AlbumInfo, error) {
		audios, err := album.Audios(ctx, albumID, 1, 1)
		if err != nil {
			return nil, err
		}
		if audios == nil || audios.Detail == nil {
			return nil, nil
		}
		detail := audios.Detail
		info := &appui.AlbumInfo{
			Title:       detail.Title,
			Artists:     detail.Artists,
			CoverURL:    detail.CoverURL,
			PublishedAt: detail.PublishedAt,
			Publisher:   detail.Publisher,
			Description: detail.Description,
			Category:    detail.Category,
			DurationMS:  detail.DurationMS,
			Tags:        detail.Tags,
			RatingCount: detail.RatingCount,
		}
		if detail.ID != nil {
			info.ID = *detail.ID
		}
		return info, nil
	}
	d.AlbumSongs = album.Songs
	d.ArtistDetail = func(ctx context.Context, artistID uint64) (*appui.ArtistInfo, error) {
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
	}
	d.ArtistSongs = artist.Songs
	d.ArtistAlbums = artist.Albums
}

func (s *appServices) wireAudioMatchDeps(d *appui.ShellDeps, h shellHandlers) {
	audioMatch := s.audioMatch
	d.AudioMatchCaptureAvailable = func() bool {
		if audioMatch == nil {
			return false
		}
		return audioMatch.CaptureAvailable()
	}
	d.AudioMatchListen = func(ctx context.Context) (*appui.AudioMatchResult, error) {
		if audioMatch == nil {
			return nil, nil
		}
		res, err := audioMatch.Listen(ctx)
		if err != nil {
			return nil, err
		}
		return mapAudioMatchResult(res), nil
	}
	d.AudioMatchRecognizeFile = func(ctx context.Context, path string) (*appui.AudioMatchResult, error) {
		if audioMatch == nil {
			return nil, nil
		}
		res, err := audioMatch.RecognizeFile(ctx, path)
		if err != nil {
			return nil, err
		}
		return mapAudioMatchResult(res), nil
	}
	d.PickAudioFile = func() (string, error) {

		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:       "选择用于识别的音频文件",
			ButtonLabel: "选择",
			Filters: []mygo.FileFilter{{
				Name:       "音频",
				Extensions: []string{"mp3", "flac", "wav", "m4a", "aac", "ogg", "ape"},
			}},
		})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", nil
		}
		return paths[0], nil
	}
}

func (s *appServices) wireBarrageDeps(d *appui.ShellDeps, h shellHandlers) {
	barrage := s.barrage
	st := s.st
	d.BarrageSong = func(ctx context.Context, hash string) (*appui.BarrageData, error) {
		if barrage == nil {
			return nil, nil
		}
		page, err := barrage.Song(ctx, hash)
		if err != nil || page == nil {
			return nil, err
		}
		return mapBarrageData(page), nil
	}
	d.BarrageVideo = func(ctx context.Context, hash string) (*appui.BarrageData, error) {
		if barrage == nil {
			return nil, nil
		}
		page, err := barrage.Video(ctx, hash)
		if err != nil || page == nil {
			return nil, err
		}
		return mapBarrageData(page), nil
	}
	d.SendBarrageSong = func(ctx context.Context, hash, name, content string) error {
		if barrage == nil {
			return nil
		}
		_, err := barrage.SendSong(ctx, hash, name, content)
		return err
	}
	d.SendBarrageVideo = func(ctx context.Context, hash, name, content string) error {
		if barrage == nil {
			return nil
		}
		_, err := barrage.SendVideo(ctx, hash, name, content)
		return err
	}
	d.BarrageSelfUserID = func() string {
		id, err := services.Identity(st)
		if err != nil || id.UserID == 0 {
			return ""
		}
		return strconv.FormatUint(id.UserID, 10)
	}
	d.LoadBarrage = func() (appui.BarragePrefs, error) {
		prefs, err := store.LoadPreferences(st)
		if err != nil {
			return appui.BarragePrefs{}, err
		}
		return appui.BarragePrefs{
			SongEnabled: prefs.BarrageEnabled,
			MVEnabled:   prefs.BarrageMVEnabled,
			Opacity:     prefs.BarrageOpacity,
			Speed:       prefs.BarrageSpeed,
			FontSize:    prefs.BarrageFontSize,
			Density:     prefs.BarrageDensity,
			Area:        prefs.BarrageArea,
		}, nil
	}
	d.SaveBarrage = func(p appui.BarragePrefs) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.BarrageEnabled = p.SongEnabled
			prefs.BarrageMVEnabled = p.MVEnabled
			prefs.BarrageOpacity = p.Opacity
			prefs.BarrageSpeed = p.Speed
			prefs.BarrageFontSize = p.FontSize
			prefs.BarrageDensity = p.Density
			prefs.BarrageArea = p.Area
			return nil
		})
	}
}

func (s *appServices) wireClipboardDeps(d *appui.ShellDeps, h shellHandlers) {
	shareSvc := s.share
	d.CopyText = func(text string) error {
		return mygo.Clipboard.Write(transfer.TextData(text))
	}
	d.CopyImage = func(png []byte) error {
		return mygo.Clipboard.Write(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.PNG, png),
		)))
	}
	d.ShareCopy = func(target appui.ShareTarget, title string) error {
		if shareSvc == nil {
			return nil
		}
		_, err := shareSvc.Copy(services.ShareTarget{
			Type:  services.ShareResource(target.Kind),
			ID:    target.ID,
			Query: target.Query,
		}, title)
		return err
	}
	d.ParseShareTarget = func(text string) (appui.ShareTarget, bool) {
		target, ok := services.ParseShareTarget(text)
		if !ok || target == nil {
			return appui.ShareTarget{}, false
		}
		return appui.ShareTarget{Kind: string(target.Type), ID: target.ID, Query: target.Query}, true
	}
	d.ReadClipboard = func() (string, error) {
		data, err := mygo.Clipboard.Read(transfer.Text)
		if err != nil {
			return "", err
		}
		for _, item := range data.Items() {
			if b, rerr := item.Read(transfer.Text); rerr == nil {
				return string(b), nil
			}
		}
		return "", nil
	}
}

func (s *appServices) wireCloudDeps(d *appui.ShellDeps, h shellHandlers) {
	cloud := s.cloud
	cloudHistory := s.cloudHistory
	cloudUpload := s.cloudUpload
	p := s.p
	reporter := s.reporter
	d.CloudHistory = func(ctx context.Context, cursor string) (*appui.CloudHistoryPage, error) {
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
	}
	d.CloudUploadSupported = cloudUpload.CloudUploadSupported
	d.CloudUpload = func(ctx context.Context, path string, info appui.CloudUploadFileInfo, progress func(appui.CloudUploadProgress)) (*appui.CloudUploadOutcome, error) {
		res, err := cloudUpload.Upload(ctx, services.CloudUploadRequest{
			Path: path, AuthorName: info.Artist,
		}, func(p services.CloudUploadProgress) {
			if progress != nil {
				progress(appui.CloudUploadProgress{
					Stage: p.Stage, Part: p.Part, Parts: p.Parts,
					Sent: p.Sent, Total: p.Total, Instant: p.Instant,
				})
			}
		})
		if err != nil {
			return nil, err
		}
		if res == nil {
			return &appui.CloudUploadOutcome{}, nil
		}
		return &appui.CloudUploadOutcome{Instant: res.Instant}, nil
	}
	d.PickCloudUploadFiles = func() ([]string, error) {

		return mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:    "选择要上传到云盘的音频",
			Multiple: true,
			Filters: []mygo.FileFilter{{
				Name: "音频",
				Extensions: []string{
					"aac", "aif", "aiff", "amr", "ape", "caf", "dff", "dsf", "flac",
					"m4a", "mp3", "oga", "ogg", "opus", "wav", "wave", "wma",
				},
			}},
		})
	}
	d.CloudList = func(ctx context.Context, page, pageSize uint32) (*appui.CloudPage, error) {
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
	}
	d.PlayCloud = func(ctx context.Context, track appui.CloudTrack) error {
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
	}
	d.DeleteCloud = func(ctx context.Context, fileID, albumAudioID uint64) error {
		return cloud.Delete(ctx, fileID, albumAudioID)
	}
}

func (s *appServices) wireCommentDeps(d *appui.ShellDeps, h shellHandlers) {
	commentWrite := s.commentWrite
	library := s.library
	d.Comments = func(ctx context.Context, resource, id, hash string, page, pageSize uint32) ([]appui.CommentRow, string, uint64, error) {
		entries, resID, total, err := commentWrite.Comments(ctx, commentResource(resource), id, hash, page, pageSize)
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
				Images: commentImages(c.Images),
			})
		}
		return rows, resID, total, nil
	}
	d.CommentsRank = func(ctx context.Context, id, hash string, page, pageSize uint32, newest bool) ([]appui.CommentRow, uint64, error) {
		entries, total, err := commentWrite.RankedComments(ctx, id, hash, page, pageSize, newest)
		if err != nil {
			return nil, 0, err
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
				Images: commentImages(c.Images),
			})
		}
		return rows, total, nil
	}
	d.SendComment = func(ctx context.Context, resource, id string, mixSongID uint64, name, content string, images []appui.CommentImage) error {
		var mix *uint64
		if mixSongID != 0 {
			m := mixSongID
			mix = &m
		}
		attachments := make([]commentwrite.Attachment, 0, len(images))
		for _, image := range images {
			width, height := uint32(0), uint32(0)
			if image.Width != nil {
				width = *image.Width
			}
			if image.Height != nil {
				height = *image.Height
			}
			attachments = append(attachments, commentwrite.Attachment{
				URL: image.URL, Width: width, Height: height, Mark: 1, Scalable: true,
			})
		}
		_, err := commentWrite.Send(ctx, commentResource(resource), id, mix, name, content, attachments...)
		return err
	}
	d.UploadCommentImage = func(ctx context.Context, path string) (*appui.CommentImage, error) {
		up, err := commentWrite.UploadImage(ctx, path)
		if err != nil {
			return nil, err
		}
		width, height := up.Width, up.Height
		return &appui.CommentImage{URL: up.URL, Width: &width, Height: &height}, nil
	}
	d.PickCommentImageFile = func() (string, error) {

		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择评论图片",
			Filters: []mygo.FileFilter{{
				Name:       "图片",
				Extensions: []string{"jpg", "jpeg", "png", "webp"},
				MIMETypes:  []string{"image/jpeg", "image/png", "image/webp"},
			}},
		})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", nil
		}
		return paths[0], nil
	}
	d.ReplyComment = func(ctx context.Context, resource, id, threadID, parentID, replyUserName, replyContent, name, content string) error {
		_, err := commentWrite.Reply(ctx, commentResource(resource), id, threadID, parentID, replyUserName, replyContent, name, content)
		return err
	}
	d.DeleteComment = func(ctx context.Context, resource, id, commentID, threadID string) error {
		_, err := commentWrite.Delete(ctx, commentResource(resource), id, commentID, threadID)
		return err
	}
	d.CommentCount = func(ctx context.Context, hash string) (uint64, error) {
		v, err := library.CommentCount(ctx, hash)
		if err != nil || v == nil {
			return 0, err
		}
		return *v, nil
	}
}

func (s *appServices) wireCoreDeps(d *appui.ShellDeps, h shellHandlers) {
	st := s.st
	d.StartupNotice = s.libraryNotice
	d.StorageInfo = func() (string, string) {
		return st.Dir(), filepath.Join(st.Dir(), store.LibraryFileName)
	}
}

func (s *appServices) wireDesktopLyricDeps(d *appui.ShellDeps, h shellHandlers) {
	clearDesktopLyricHotspot := h.clearDesktopLyricHotspot
	desktopLyricPosition := h.desktopLyricPosition
	desktopLyricSize := h.desktopLyricSize
	moveDesktopLyrics := h.moveDesktopLyrics
	resetDesktopLyricWindow := h.resetDesktopLyricWindow
	saveDesktopLyricWindow := h.saveDesktopLyricWindow
	setDesktopLyricHotspot := h.setDesktopLyricHotspot
	setDesktopLyricLock := h.setDesktopLyricLock
	toggleDesktopLyrics := h.toggleDesktopLyrics
	d.ResizeDesktopLyrics = h.resizeDesktopLyrics
	d.DesktopLyricPosition = desktopLyricPosition
	d.DesktopLyricSize = desktopLyricSize
	d.MoveDesktopLyrics = moveDesktopLyrics
	d.SaveDesktopLyricWindow = saveDesktopLyricWindow
	d.ResetDesktopLyricWindow = resetDesktopLyricWindow
	d.SetDesktopLyricLock = setDesktopLyricLock
	d.SetDesktopLyricLockHotspot = setDesktopLyricHotspot
	d.ClearDesktopLyricLockHotspot = clearDesktopLyricHotspot
	d.ToggleDesktopLyrics = toggleDesktopLyrics
}

func (s *appServices) wireDiscoveryDeps(d *appui.ShellDeps, h shellHandlers) {
	discovery := s.discovery
	personalFM := s.personalFM
	d.Ranks = discovery.MergedRanks
	d.DailyRecommend = func(ctx context.Context) ([]domain.SearchSong, error) {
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
	}
	d.DailyHistory = func(ctx context.Context) ([]appui.DailyHistoryDay, error) {
		days, err := discovery.DailyHistory(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]appui.DailyHistoryDay, 0, len(days))
		for _, day := range days {
			out = append(out, appui.DailyHistoryDay{
				Date: day.Date, HistoryName: day.HistoryName, Title: day.Title,
			})
		}
		return out, nil
	}
	d.DailyHistorySongs = discovery.DailyHistorySongs
	d.DailyMore = discovery.DailyMore
	d.TopPlaylists = func(ctx context.Context) ([]domain.PlaylistCard, error) {

		return discovery.TopPlaylists(ctx, "660")
	}
	d.RankSongs = discovery.RankSongs
	d.PublicPlaylistTracks = discovery.PublicPlaylistTracks
	d.TopNewSongs = discovery.TopNewSongs
	d.TopNewAlbums = func(ctx context.Context) ([]appui.NewAlbumRegionRow, error) {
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

				if id, ok := parseUintID(card.ID); ok {
					item.AlbumID = id
				}
				row.Cards = append(row.Cards, item)
			}
			rows = append(rows, row)
		}
		return rows, nil
	}
	d.HomeRecommendations = discovery.HomeRecommendations
	d.StyleRecommendations = func(ctx context.Context, tagIDs []string) (*appui.StylePage, error) {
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
	}
	d.EditorPlaylists = discovery.EditorPlaylists
	d.PersonalFMNext = func(ctx context.Context) ([]appui.FMTrack, error) {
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
	}
	d.PersonalFMGarbage = func(ctx context.Context, track appui.FMTrack, playtimeMS uint64) error {
		return personalFM.Garbage(ctx, track.Song, track.Mark, playtimeMS)
	}
}

func (s *appServices) wireEffectsDeps(d *appui.ShellDeps, h shellHandlers) {
	effects := s.effects
	p := s.p
	d.EffectsArtist = func(ctx context.Context, page, pageSize uint32) (*appui.EffectListPage, error) {
		res, err := effects.Artist(ctx, page, pageSize)
		if err != nil {
			return nil, err
		}
		return effectListPage(res), nil
	}
	d.EffectsBrand = func(ctx context.Context, page, pageSize uint32) (*appui.EffectBrandPage, error) {
		res, err := effects.Brand(ctx, page, pageSize)
		if err != nil {
			return nil, err
		}
		rows := make([]appui.EffectBrandRow, 0, len(res.Items))
		for _, b := range res.Items {
			rows = append(rows, appui.EffectBrandRow{ID: b.ID, Name: b.Name, IconURL: b.IconURL, ModelCount: b.ModelCount})
		}
		return &appui.EffectBrandPage{Rows: rows, Page: valueU32(res.Page), PageSize: valueU32(res.PageSize), Total: res.Total}, nil
	}
	d.EffectsBrandModels = func(ctx context.Context, brandID uint64, page, pageSize uint32) (*appui.EffectListPage, error) {
		res, err := effects.BrandModels(ctx, brandID, page, pageSize)
		if err != nil {
			return nil, err
		}
		return effectListPage(res), nil
	}
	d.EffectsMatch = func(ctx context.Context) (*appui.EffectRow, error) {
		e, err := effects.Match(ctx)
		if err != nil || e == nil {
			return nil, err
		}
		row := toEffectRow(*e)
		return &row, nil
	}
	d.EffectsMarket = func(ctx context.Context, page, pageSize, sort uint32) (*appui.EffectListPage, error) {
		res, err := effects.Market(ctx, page, pageSize, sort)
		if err != nil {
			return nil, err
		}
		return effectListPage(res), nil
	}
	d.EffectsDownload = func(ctx context.Context, req appui.EffectDownloadRow) (appui.EffectFileRow, error) {
		rec, err := effects.Download(ctx, services.EffectDownloadRequest{
			ID: req.ID, Name: req.Name, Source: req.Source, Author: req.Author,
			SoundURLs: req.SoundURLs, VPFURLs: req.VPFURLs,
		})
		if err != nil {
			return appui.EffectFileRow{}, err
		}
		return toEffectFileRow(rec), nil
	}
	d.EffectsDownloaded = func() ([]appui.EffectFileRow, error) {
		files, err := effects.Downloaded()
		if err != nil {
			return nil, err
		}
		rows := make([]appui.EffectFileRow, 0, len(files))
		for _, f := range files {
			rows = append(rows, toEffectFileRow(f))
		}
		return rows, nil
	}
	d.EffectsDelete = func(id uint64) error {
		return effects.Delete(id)
	}
	d.EffectsApplyImpulse = func() func(soundPath string, mix float64) error {
		// 同一 IR 的滑杆拖动只更新 mix，不重复读文件/重建 FFT 分区。
		// lastPath 可能被 UI 线程之外的调用并发访问，用互斥锁保护。
		var lastPathMu sync.Mutex
		lastPath := ""
		return func(soundPath string, mix float64) error {
			if p == nil {
				return errors.New("播放器未就绪")
			}
			lastPathMu.Lock()
			defer lastPathMu.Unlock()
			if lastPath == soundPath {
				p.SetImpulseMix(mix)
				p.SetImpulseEnabled(true)
				return nil
			}
			if err := p.LoadImpulse(soundPath, mix); err != nil {
				return err
			}
			lastPath = soundPath
			return nil
		}
	}()
	d.EffectsClearImpulse = func() {
		if p != nil {
			p.SetImpulseEnabled(false)
		}
	}
}

func (s *appServices) wireLibraryDeps(d *appui.ShellDeps, h shellHandlers) {
	discovery := s.discovery
	favorite := s.favorite
	history := s.history
	library := s.library
	playlistWrite := s.playlistWrite
	social := s.social
	stats := s.stats
	d.MyPlaylists = func(ctx context.Context) ([]appui.PlaylistRow, error) {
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
				CloudListID:     *item.CloudListID,
				Title:           item.Title,
				CoverURL:        item.CoverURL,
				Kind:            string(item.Kind),
				GlobalID:        item.GlobalID,
				CreatorGlobalID: item.CreatorGlobalID,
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
	}
	d.PlaylistTracks = func(ctx context.Context, cloudListID uint64) ([]domain.SearchSong, error) {
		songs, err := library.PlaylistTracks(ctx, cloudListID)
		if err != nil {
			return nil, err
		}
		out := make([]domain.SearchSong, 0, len(songs))
		for _, song := range songs {
			out = append(out, services.SongFromSummary(song))
		}
		return out, nil
	}
	d.PlaylistTracksDetailed = func(ctx context.Context, cloudListID uint64) ([]appui.PlaylistTrackRow, uint64, error) {
		snap, err := playlistWrite.Tracks(ctx, cloudListID)
		if err != nil {
			return nil, 0, err
		}
		rows := make([]appui.PlaylistTrackRow, 0, len(snap.Tracks))
		for _, entry := range snap.Tracks {
			rows = append(rows, appui.NewPlaylistTrackRowAt(entry.Song, entry.FileID, entry.CollectedAt))
		}
		return rows, snap.Revision, nil
	}
	d.CollectedPlaylistTracks = func(ctx context.Context, globalID string) ([]appui.PlaylistTrackRow, error) {
		entries, err := library.CollectedPlaylistTracks(ctx, globalID)
		if err != nil {
			return nil, err
		}
		rows := make([]appui.PlaylistTrackRow, 0, len(entries))
		for _, entry := range entries {
			rows = append(rows, appui.NewPlaylistTrackRowAt(entry.Song, 0, entry.CollectedAt))
		}
		return rows, nil
	}
	d.CreatePlaylist = func(ctx context.Context, title string, private bool) (uint64, error) {
		change, err := playlistWrite.Create(ctx, title, private)
		if err != nil {
			return 0, err
		}
		if change == nil || change.CloudListID == nil {
			return 0, nil
		}
		return *change.CloudListID, nil
	}
	d.RenamePlaylist = func(ctx context.Context, cloudListID uint64, title string, revision uint64, sortIndex int64) error {

		_, err := playlistWrite.Rename(ctx, cloudListID, title, revision, sortIndex, playlist_update.KindOwned)
		return err
	}
	d.UploadPlaylistCover = func(ctx context.Context, cloudListID uint64, revision uint64, sortIndex int64, path string) (string, error) {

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
	}
	d.PickImageFile = func() (string, error) {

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
			return "", nil
		}
		return paths[0], nil
	}
	d.DeletePlaylist = func(ctx context.Context, cloudListID uint64) error {
		_, err := playlistWrite.Delete(ctx, cloudListID)
		return err
	}
	d.RemovePlaylistTracks = func(ctx context.Context, cloudListID uint64, fileIDs []uint64) error {
		_, err := playlistWrite.RemoveTracks(ctx, cloudListID, fileIDs)
		return err
	}
	d.SortPlaylistTracks = func(ctx context.Context, cloudListID uint64, revision uint64, fileIDs []uint64) error {
		_, err := playlistWrite.SortTracks(ctx, cloudListID, revision, fileIDs)
		return err
	}
	d.SetFavoriteBatch = func(ctx context.Context, songs []domain.SearchSong, liked bool) (int, error) {
		return favorite.SetLiked(ctx, songs, liked)
	}
	d.AddPlaylistTracks = func(ctx context.Context, cloudListID uint64, songs []domain.SearchSong) error {
		return playlistWrite.AddSongs(ctx, cloudListID, songs)
	}
	d.PlaylistTags = func(ctx context.Context) ([]appui.PlaylistTagGroup, error) {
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
	}
	d.PlaylistsByCategory = discovery.TopPlaylists
	d.ImportPlaylist = func(ctx context.Context, url string) (*appui.ImportTaskRow, error) {
		task, err := playlistWrite.ImportLink(ctx, url)
		if err != nil {
			return nil, err
		}
		return importTaskRow(task), nil
	}
	d.ImportPlaylistStatus = func(ctx context.Context, taskIDs []uint64) ([]appui.ImportTaskRow, error) {
		tasks, err := playlistWrite.ImportStatus(ctx, taskIDs)
		if err != nil {
			return nil, err
		}
		rows := make([]appui.ImportTaskRow, 0, len(tasks))
		for i := range tasks {
			rows = append(rows, *importTaskRow(&tasks[i]))
		}
		return rows, nil
	}
	d.SortLibrary = func(ctx context.Context, order []appui.LibrarySortOrder) error {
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
	}
	d.RecentPlays = func(ctx context.Context, limit int) ([]appui.RecentPlayRow, error) {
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
	}
	d.ClearPlayHistory = history.ClearPlayHistory
	d.Stats = func(ctx context.Context) (*appui.StatsOverview, error) {
		res, err := stats.Overview(ctx, 10, 30)
		if err != nil {
			return nil, err
		}
		ov := &appui.StatsOverview{
			Week: mapStatWindow(res.Stats.Week),
			All:  mapStatWindow(res.Stats.All),
		}
		ov.Recent = make([]appui.RecentPlayRow, 0, len(res.Recent))
		for _, e := range res.Recent {
			ov.Recent = append(ov.Recent, appui.RecentPlayRow{
				Song:     domain.SearchSong{SongSummary: e.Song},
				PlayedAt: e.PlayedAt, Source: e.Source, HasMeta: e.HasMetadata,
			})
		}
		return ov, nil
	}
	d.FavoriteTracks = func(ctx context.Context) ([]domain.SearchSong, error) {
		songs, err := favorite.LikedTracks(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]domain.SearchSong, 0, len(songs))
		for _, song := range songs {
			out = append(out, services.SongFromSummary(song))
		}
		return out, nil
	}
	d.FavoriteFollowing = func(ctx context.Context) ([]appui.FollowUserRow, error) {
		if social == nil {
			return nil, nil
		}
		page, err := social.Following(ctx)
		if err != nil || page == nil {
			return nil, err
		}
		out := make([]appui.FollowUserRow, 0, len(page.Users))
		for _, u := range page.Users {
			row := appui.FollowUserRow{
				Key:       u.Key,
				UserID:    u.UserID,
				Nickname:  u.Nickname,
				AvatarURL: u.AvatarURL,
				Singer:    u.ArtistID != nil || u.Identity.Singer,
			}
			if u.ArtistID != nil {
				row.ArtistID = *u.ArtistID
			}
			out = append(out, row)
		}
		return out, nil
	}
	d.FavoriteVideos = func(ctx context.Context, page, pageSize uint32) (*domain.Page[appui.FavoriteVideoRow], error) {
		if social == nil {
			return nil, nil
		}
		res, err := social.CollectedVideos(ctx, page, pageSize)
		if err != nil || res == nil {
			return nil, err
		}
		out := &domain.Page[appui.FavoriteVideoRow]{
			Page: res.Page.Page, PageSize: res.Page.PageSize, Total: res.Page.Total,
		}
		out.Items = make([]appui.FavoriteVideoRow, 0, len(res.Page.Items))
		for _, v := range res.Page.Items {
			row := appui.FavoriteVideoRow{
				Title: v.Title, Artist: v.Artist, CoverURL: v.CoverURL, DurationMS: v.DurationMS,
			}
			if v.ID != nil {
				row.ID = *v.ID
			}
			out.Items = append(out.Items, row)
		}
		return out, nil
	}
	d.FavoriteClassify = func(ctx context.Context) (*appui.FavoriteClassifyView, error) {
		cls, err := s.favoriteClassify.Version(ctx, 0)
		if err != nil {
			return nil, err
		}
		if cls == nil {
			return nil, nil
		}
		view := &appui.FavoriteClassifyView{Visible: cls.Visible != nil && *cls.Visible}
		if cls.Minimum != nil {
			view.Minimum = *cls.Minimum
		}
		for _, card := range cls.Cards {
			var typ uint64
			if card.Type != nil {
				typ = *card.Type
			}
			aid := ""
			if card.ArtistID != nil {
				aid = *card.ArtistID
			}
			name := rawText(card.Name)
			var count int
			if card.Count != nil {
				count = int(*card.Count)
			}
			key := strconv.FormatUint(typ, 10) + ":" + aid + ":" + name
			view.Cards = append(view.Cards, appui.FavoriteClassifyCard{Key: key, Name: name, Type: int64(typ), Count: count})
		}
		return view, nil
	}
	d.ToggleFavorite = func(ctx context.Context, s domain.SearchSong) (bool, error) {
		return favorite.Toggle(ctx, s)
	}
	d.FavoriteState = func(ctx context.Context, s domain.SearchSong) (bool, bool, error) {
		return favorite.FavoriteState(ctx, s)
	}
	d.FavoriteCount = func(ctx context.Context, mixSongID uint64) (uint64, error) {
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
	}
}

func (s *appServices) wireListenTogetherDeps(d *appui.ShellDeps, h shellHandlers) {
	listenTogether := s.listenTogether
	ltPoller := s.ltPoller
	d.ListenTogetherRooms = func(ctx context.Context, page, pageSize uint32, tags string) (*appui.LTDiscoverView, error) {
		p, err := listenTogether.Rooms(ctx, page, pageSize, tags)
		if err != nil || p == nil {
			return nil, err
		}
		v := &appui.LTDiscoverView{Ended: boolDeref(p.Ended), Cursor: u64Deref(p.Cursor)}
		for _, r := range p.Items {
			card := appui.LTRoomCard{
				ID: r.ID, Name: r.Name, OwnerName: r.Owner.Name,
				MemberCount: r.MemberCount, BackgroundURL: strDeref(r.BackgroundURL),
			}
			if r.CurrentSong != nil {
				card.CurrentTitle = r.CurrentSong.Song.Title
			}
			v.Items = append(v.Items, card)
		}
		return v, nil
	}
	d.ListenTogetherCreate = func(ctx context.Context, name string, privacy uint8, capacity uint32) (string, error) {
		session, err := listenTogether.RoomCreate(ctx, name, privacy, capacity)
		if err != nil || session == nil {
			return "", err
		}
		return session.RoomID, nil
	}
	d.ListenTogetherJoin = func(ctx context.Context, roomID string) error {
		_, err := listenTogether.RoomJoin(ctx, roomID)
		return err
	}
	d.ListenTogetherRoom = func(ctx context.Context, roomID string) (*appui.LTRoomView, error) {
		return buildListenRoomView(ctx, listenTogether, roomID)
	}
	d.ListenTogetherTick = func(ctx context.Context, roomID string, heartbeatSeconds uint64) (*appui.LTTickView, error) {
		res, reconnects, err := ltPoller.tick(ctx, roomID, heartbeatSeconds)
		v := &appui.LTTickView{Hearted: res.Hearted, Rejoined: res.Rejoined, Reconnects: reconnects}
		if res.Playback != nil {
			np := &appui.LTNowPlaying{
				Hash: res.Playback.Hash, SongID: res.Playback.SongID,
				PositionMS: res.Playback.PositionMS, PlayMode: res.Playback.PlayModeCode,
			}
			if res.Playback.PauseCode != nil {
				np.Paused = *res.Playback.PauseCode == 2
				np.PauseKnown = true
			}
			if len(res.Playback.Songs) > 0 {
				np.Title = res.Playback.Songs[0].Song.Title
			}
			v.Playback = np
		}
		return v, err
	}
	d.ListenTogetherLeave = func(ctx context.Context, roomID string) error {
		ltPoller.forget(roomID)
		_, err := listenTogether.RoomLeave(ctx, roomID)
		return err
	}
	d.ListenTogetherDismiss = func(ctx context.Context, roomID string) error {
		ltPoller.forget(roomID)
		_, err := listenTogether.RoomDismiss(ctx, roomID)
		return err
	}
	d.ListenTogetherUpdateChat = func(ctx context.Context, roomID string, enabled bool) error {
		_, err := listenTogether.RoomUpdateChat(ctx, roomID, enabled)
		return err
	}
	d.ListenTogetherChatSend = func(ctx context.Context, roomID, text, nickname, avatarURL string) error {
		_, err := listenTogether.ChatSend(ctx, roomID, text, nickname, avatarURL)
		return err
	}
}

func (s *appServices) wireLoginDeps(d *appui.ShellDeps, h shellHandlers) {
	auth := s.auth
	loginMethods := s.loginMethods
	reporter := s.reporter
	st := s.st
	verification := s.verification
	d.Login = appui.LoginDeps{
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
			reporter.Reset()
			return auth.Logout()
		},
		CurrentUser: func() (string, bool) {
			creds, found, err := auth.Credentials()
			if err != nil || !found {
				return "", false
			}
			return creds.Nickname, creds.UserID != 0
		},
	}
	d.LoginMethods = appui.LoginMethodDeps{
		QQCreate:      loginMethods.QQCreate,
		QQPoll:        loginMethods.QQPoll,
		WXCreate:      loginMethods.WXCreate,
		WXPoll:        loginMethods.WXPoll,
		PasswordLogin: loginMethods.PasswordLogin,
		SendSMSCode:   loginMethods.SendSMSCode,
		SMSLogin: func(ctx context.Context, mobile, code string, userID *uint64) (*appui.LoginSMSResult, error) {
			out, err := loginMethods.SMSLogin(ctx, mobile, code, userID)
			if err != nil {
				return nil, err
			}
			result := &appui.LoginSMSResult{}
			if out.Authorization != nil {
				result.UserID = out.Authorization.UserID
				result.Token = out.Authorization.Token
				result.Nickname = out.Authorization.Nickname
				result.AvatarURL = out.Authorization.AvatarURL
			}
			for _, candidate := range out.Candidates {
				result.Candidates = append(result.Candidates, appui.LoginSMSCandidate{
					UserID:    candidate.UserID,
					Nickname:  candidate.Nickname,
					AvatarURL: candidate.AvatarURL,
					Username:  candidate.Username,
					AppID:     candidate.AppID,
				})
			}
			return result, nil
		},
	}
	d.LoginVerification = appui.LoginVerificationDeps{
		Info:        loginMethods.VerificationInfo,
		Submit:      verification.SubmitLoginChallenge,
		Browser:     verification.RunBrowserVerification,
		OpenBrowser: platform.OpenVerificationURL,
	}
	d.LoadUserAgreement = func() (bool, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.UserAgreementAccepted, err
	}
	d.SaveUserAgreement = func(accepted bool) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.UserAgreementAccepted = accepted
			return nil
		})
	}
}

func (s *appServices) wireLyricsDeps(d *appui.ShellDeps, h shellHandlers) {
	lib := s.lib
	lyrics := s.lyrics
	st := s.st
	d.Lyrics = func(ctx context.Context, song domain.SearchSong) (*appui.LyricDoc, error) {

		if lib != nil {
			if sid, ak, ok, err := lib.LyricChoice(song.ID); err == nil && ok {
				doc, status, ferr := lyrics.FetchCandidate(ctx, song, search_lyric.Candidate{SourceID: sid, AccessKey: ak})
				if ferr == nil && status == services.LyricFetchOK {
					return mapLyricDoc(doc), nil
				}
			}
		}
		doc, err := lyrics.Fetch(ctx, song)
		if err != nil || doc == nil {
			return nil, err
		}
		return mapLyricDoc(doc), nil
	}
	d.LyricCandidates = func(ctx context.Context, song domain.SearchSong) ([]appui.LyricCandidate, error) {
		cands, err := lyrics.Candidates(ctx, song)
		if err != nil {
			return nil, err
		}
		return mapLyricCandidates(cands), nil
	}
	d.FetchLyricCandidate = func(ctx context.Context, song domain.SearchSong, cand appui.LyricCandidate) (*appui.LyricDoc, error) {
		doc, status, err := lyrics.FetchCandidate(ctx, song, search_lyric.Candidate{
			SourceID: cand.SourceID, AccessKey: cand.AccessKey,
		})
		if err != nil {
			return nil, err
		}
		if status != services.LyricFetchOK || doc == nil || len(doc.Lines) == 0 {
			return nil, nil
		}
		return mapLyricDoc(doc), nil
	}
	d.LoadLyricOffset = func(songID string) (int64, bool, error) {
		if lib == nil {
			return 0, false, nil
		}
		return lib.LyricOffset(songID)
	}
	d.SaveLyricOffset = func(songID string, offsetMS int64) error {
		if lib == nil {
			return nil
		}
		return lib.SetLyricOffset(songID, offsetMS)
	}
	d.ClearLyricOffset = func(songID string) error {
		if lib == nil {
			return nil
		}
		return lib.ClearLyricOffset(songID)
	}
	d.LoadLyricChoice = func(songID string) (string, string, bool, error) {
		if lib == nil {
			return "", "", false, nil
		}
		return lib.LyricChoice(songID)
	}
	d.SaveLyricChoice = func(songID, sourceID, accessKey string) error {
		if lib == nil {
			return nil
		}
		return lib.SetLyricChoice(songID, sourceID, accessKey)
	}
	d.ClearLyricChoice = func(songID string) error {
		if lib == nil {
			return nil
		}
		return lib.ClearLyricChoice(songID)
	}
	d.LoadDesktopLyricSize = func() (int, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.DesktopLyricSize, err
	}
	d.SaveDesktopLyricSize = func(size int) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.DesktopLyricSize = size
			return nil
		})
	}
	d.LoadDesktopLyricStyle = func() (bool, bool, int, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.DesktopLyricNextLine, prefs.DesktopLyricBold, prefs.DesktopLyricAlign, err
	}
	d.LoadDesktopLyricLook = func() (string, bool, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.DesktopLyricLook, prefs.DesktopLyricNextAlways, err
	}
	d.SaveDesktopLyricLook = func(look string, nextAlways bool) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.DesktopLyricLook = look
			prefs.DesktopLyricNextAlways = nextAlways
			return nil
		})
	}
	d.SaveDesktopLyricStyle = func(nextLine, bold bool, align int) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.DesktopLyricNextLine = nextLine
			prefs.DesktopLyricBold = bold
			prefs.DesktopLyricAlign = align
			return nil
		})
	}
	d.LoadLyricSkin = func() (string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.LyricSkin, err
	}
	d.SaveLyricSkin = func(skin string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.LyricSkin = skin
			return nil
		})
	}
	d.LoadLyricConvert = func() (string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.LyricConvert, err
	}
	d.SaveLyricConvert = func(profile string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.LyricConvert = profile
			return nil
		})
	}
	d.ConvertLyricText = services.ConvertText
	d.LoadLyricSnap = func() (bool, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.LyricSnap, err
	}
	d.SaveLyricSnap = func(on bool) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.LyricSnap = on
			return nil
		})
	}
}

func (s *appServices) wireMVDeps(d *appui.ShellDeps, h shellHandlers) {
	mv := s.mv
	d.MvDetail = func(ctx context.Context, id string) (*appui.MvDetail, error) {
		if mv == nil {
			return nil, nil
		}
		video, err := mv.Detail(ctx, id)
		if err != nil || video == nil {
			return nil, err
		}
		return mapMvDetail(video), nil
	}
	d.MvStream = func(ctx context.Context, hash string) (*appui.MvStream, error) {
		if mv == nil {
			return nil, nil
		}
		stream, err := mv.Stream(ctx, hash)
		if err != nil || stream == nil {
			return nil, err
		}
		return &appui.MvStream{URL: stream.URL, BackupURLs: stream.BackupURLs, SizeBytes: stream.SizeBytes}, nil
	}
	d.MvCollect = func(ctx context.Context, id uint64, collect bool) error {
		if mv == nil {
			return nil
		}
		return mv.Collect(ctx, id, collect)
	}
}

func (s *appServices) wireNetworkDeps(d *appui.ShellDeps, h shellHandlers) {
	var dohEnabledDep func() bool
	var setDoHDep func(bool) error
	var systemProxyEnabledDep func() bool
	var setSystemProxyDep func(bool) error
	if s.client != nil {
		dohEnabledDep = s.client.DoHEnabled
		setDoHDep = func(on bool) error {
			if !s.client.SetDoH(on) {
				return errors.New("网络设置失败")
			}
			return nil
		}
		systemProxyEnabledDep = s.client.SystemProxyEnabled
		setSystemProxyDep = func(on bool) error {
			if !s.client.SetSystemProxy(on) {
				return errors.New("网络设置失败")
			}
			return nil
		}
	}
	d.DoHEnabled = dohEnabledDep
	d.SetDoH = setDoHDep
	d.SystemProxyEnabled = systemProxyEnabledDep
	d.SetSystemProxy = setSystemProxyDep
}

func (s *appServices) wirePlaybackDeps(d *appui.ShellDeps, h shellHandlers) {
	cachePlayedSong := s.cachePlayedSong
	castSvc := s.cast
	listenReport := s.listenReport
	p := s.p
	playback := s.playback
	queue := s.queue
	reporter := s.reporter
	sleepTimer := s.sleepTimer
	updateNowPlaying := s.updateNowPlaying
	var reportMixID uint64
	var reportDurMS uint64
	d.Play = func(ctx context.Context, song domain.SearchSong) error {
		cachePlayedSong(song)
		reporter.ResetPosition()

		if reportMixID != 0 {
			elapsed := uint64(p.Position() / time.Millisecond)
			completed := reportDurMS > 0 && elapsed+1000 >= reportDurMS
			prev := reportMixID
			go func() { _ = listenReport.End(context.Background(), prev, elapsed, completed) }()
		}

		s.switchListenedSong("", int64(p.Position()/time.Millisecond))
		var err error
		if castSvc != nil && castSvc.RemotePlayback() {

			p.Stop()
			err = castSvc.PlaySong(ctx, song)
		} else {
			err = playback.Play(ctx, song)
		}
		if err == nil {
			updateNowPlaying(song)
			if castSvc != nil && castSvc.RemotePlayback() {

				reportMixID = 0
				s.setListenedSong(song.ID)
				_ = playback.RecordPlay(song.ID)
				return nil
			}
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
			s.setListenedSong(song.ID)
		}
		return err
	}
	d.PlayEffect = func(ctx context.Context, song domain.SearchSong, accompanied bool) error {
		effect := domain.EffectNone
		if accompanied {
			effect = domain.EffectAccompaniment
		}
		return playback.PlayEffect(ctx, song, effect)
	}
	d.AudioOutputDevices = func(ctx context.Context) (appui.AudioOutputState, error) {
		if s.audioOutput == nil {
			return appui.AudioOutputState{Message: "未接入音频输出服务"}, nil
		}
		st, err := s.audioOutput.Snapshot(ctx)
		if err != nil {
			return appui.AudioOutputState{}, err
		}
		out := appui.AudioOutputState{
			Backend: st.Backend, Available: st.Available, Message: st.Message,
		}
		for _, d := range st.Devices {
			out.Devices = append(out.Devices, appui.AudioOutputDevice{ID: d.ID, Name: d.Name, Default: d.Default})
		}
		if prefs, perr := store.LoadPreferences(s.st); perr == nil {
			out.Selected = prefs.AudioOutputDevice
		}
		return out, nil
	}
	d.AudioOutputSwitch = func(ctx context.Context, id string) error {
		if s.audioOutput == nil {
			return errors.New("音频输出服务不可用")
		}
		if err := s.audioOutput.Switch(ctx, id); err != nil {
			return err
		}
		return s.st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.AudioOutputDevice = strings.TrimSpace(id)
			return nil
		})
	}
	d.Preload = func(ctx context.Context, song domain.SearchSong) error {
		if castSvc != nil && castSvc.RemotePlayback() {
			return nil
		}
		src, err := playback.Resolve(ctx, song)
		if err != nil {
			return err
		}
		if err := p.Preload(ctx, src); err != nil {
			return err
		}
		s.setPreparedNext(song.ID, src)
		return nil
	}
	d.Queue = queue
	d.Player = newCastRouter(p, castSvc)
	d.Cast = castDeps(castSvc, queue, p)
	d.SleepTimerStart = func(minutes int, action string, finishCurrent bool) {
		if sleepTimer == nil || minutes <= 0 {
			return
		}
		a := services.SleepActionPause
		if action == "quit" {
			a = services.SleepActionQuit
		}
		sleepTimer.Start(time.Duration(minutes)*time.Minute, a, finishCurrent)
	}
	d.SleepTimerCancel = func() {
		if sleepTimer != nil {
			sleepTimer.Cancel()
		}
	}
	d.SleepTimerState = func() (time.Duration, bool, bool, string, bool) {
		if sleepTimer == nil {
			return 0, false, false, "pause", false
		}
		st := sleepTimer.State()
		action := "pause"
		if st.Action == services.SleepActionQuit {
			action = "quit"
		}
		return st.Remaining, st.Active, st.Pending, action, st.FinishCurrent
	}
}

func (s *appServices) wirePluginDeps(d *appui.ShellDeps, h shellHandlers) {
	d.Plugin = pluginDepsFor(func() *plugin.Manager { return s.plugin.Load() })
}

func (s *appServices) wireSearchDeps(d *appui.ShellDeps, h shellHandlers) {
	search := s.search
	searchAlbums := s.searchAlbums
	searchArtists := s.searchArtists
	searchLyrics := s.searchLyrics
	searchMvs := s.searchMvs
	searchPage := s.searchPage
	searchPlaylists := s.searchPlaylists
	searchSvc := s.searchSvc
	d.Search = search
	d.SearchPage = searchPage
	d.SearchAlbums = searchAlbums
	d.SearchArtists = searchArtists
	d.SearchPlaylists = searchPlaylists
	d.SearchLyrics = searchLyrics
	d.SearchMvs = searchMvs
	d.HotSearches = searchSvc.HotSearches
	d.Suggest = searchSvc.Suggest
	d.LoadSearchHistory = func() ([]string, error) {
		return searchSvc.History()
	}
	d.RecordSearch = searchSvc.RecordSearch
	d.ClearSearchHistory = func() error {
		return searchSvc.ClearHistory()
	}
	d.DefaultSearch = func(ctx context.Context) (*appui.DefaultSearchWords, error) {
		words, err := searchSvc.DefaultWords(ctx)
		if err != nil || words == nil {
			return nil, err
		}
		return &appui.DefaultSearchWords{Main: words.Main, Words: words.Words}, nil
	}
}

func (s *appServices) wireSettingsDeps(d *appui.ShellDeps, h shellHandlers) {
	p := s.p
	st := s.st
	d.LoadVolume = func() (float64, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.Volume, err
	}
	d.SaveVolume = func(volume float64) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.Volume = volume
			return nil
		})
	}
	d.LoadLayout = func() (appui.UILayoutPrefs, error) {
		prefs, err := store.LoadPreferences(st)
		return appui.UILayoutPrefs{
			PlayerBarOrder:      prefs.PlayerBarOrder,
			PlayerBarHidden:     prefs.PlayerBarHidden,
			SidebarGroupOrder:   prefs.SidebarGroupOrder,
			SidebarNavCollapsed: prefs.SidebarNavCollapsed,
		}, err
	}
	d.SaveLayout = func(p appui.UILayoutPrefs) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.PlayerBarOrder = p.PlayerBarOrder
			prefs.PlayerBarHidden = p.PlayerBarHidden
			prefs.SidebarGroupOrder = p.SidebarGroupOrder
			prefs.SidebarNavCollapsed = p.SidebarNavCollapsed
			return nil
		})
	}
	d.LoadPlayMode = func() (string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.PlayMode, err
	}
	d.SavePlayMode = func(mode string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.PlayMode = mode
			return nil
		})
	}
	d.LoadAppearance = func() (string, string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.Theme, prefs.ThemeAccent, err
	}
	d.SaveAppearance = func(theme, accent string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.Theme, prefs.ThemeAccent = theme, accent
			return nil
		})
	}
	d.LoadThemeBackground = func() (string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.ThemeBackground, err
	}
	d.SaveThemeBackground = func(path string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.ThemeBackground = path
			return nil
		})
	}
	d.LoadLanguage = func() (string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.Language, err
	}
	d.SaveLanguage = func(lang string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.Language = lang
			return nil
		})
	}
	d.LoadNpScene = func() (int, int, bool, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.NpScene, prefs.NpStageStyle, prefs.NpSparks, err
	}
	d.SaveNpScene = func(scene, stageStyle int, sparks bool) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.NpScene, prefs.NpStageStyle, prefs.NpSparks = scene, stageStyle, sparks
			return nil
		})
	}
	d.LoadSidebarWidth = func() (int, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.SidebarWidth, err
	}
	d.SaveSidebarWidth = func(width int) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.SidebarWidth = width
			return nil
		})
	}
	d.LoadUiPrefs = func() (bool, int, string, int, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.GlassOff, prefs.MotionLevel, prefs.FontFamily, prefs.PlaylistSort, err
	}
	d.LoadGlassOpacity = func() (int, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.GlassOpacity, err
	}
	d.SaveGlassOpacity = func(v int) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.GlassOpacity = v
			prefs.GlassOff = v == 0
			return nil
		})
	}
	d.SaveUiPrefs = func(glassOff bool, motionLevel int, fontFamily string, playlistSort int) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.GlassOff = glassOff
			prefs.MotionLevel = motionLevel
			prefs.FontFamily = fontFamily
			prefs.PlaylistSort = playlistSort
			return nil
		})
	}
	d.LoadPlaybackBehavior = func() (bool, bool, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.PlaybackResume, prefs.PlaybackFade, err
	}
	d.SavePlaybackBehavior = func(resume, fade bool) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.PlaybackResume = resume
			prefs.PlaybackFade = fade
			return nil
		})
	}
	d.SetPlaybackFade = func(on bool) {
		if p != nil {
			p.SetFade(on)
		}
	}
	d.LoadCrossfade = func() (int, string, error) {
		prefs, err := store.LoadPreferences(st)
		if err != nil {
			return 2000, "equalPower", err
		}

		ms := 2000
		if prefs.PlaybackFadeDurationMS != nil {
			ms = *prefs.PlaybackFadeDurationMS
		}
		curve := prefs.PlaybackFadeCurve
		if curve == "" {
			curve = "equalPower"
		}
		return ms, curve, nil
	}
	d.SaveCrossfade = func(durationMS int, curve string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			ms := durationMS
			prefs.PlaybackFadeDurationMS = &ms
			prefs.PlaybackFadeCurve = curve
			return nil
		})
	}
	d.SetCrossfade = func(enabled bool, durationMS int, curve string) {
		if p != nil {
			p.SetCrossfade(crossfadeSettings(enabled, durationMS, curve))
		}
	}
	d.LoadEQ = func() (appui.EQState, error) {
		prefs, err := store.LoadPreferences(st)
		if err != nil {
			return appui.EQState{}, err
		}
		return eqStateFromPrefs(prefs), nil
	}
	d.SaveEQ = func(eq appui.EQState) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.EQEnabled = eq.Enabled
			prefs.EQBypass = eq.Bypass
			prefs.EQPreamp = eq.Preamp
			prefs.EQGains = append([]float64(nil), eq.Gains[:]...)
			prefs.EQPreset = eq.Preset
			return nil
		})
	}
	d.ApplyEQ = func(eq appui.EQState) {
		if p != nil {
			p.SetEQ(eqSettings(eq))
		}
	}
	d.LoadNormalize = func() (bool, float64, float64, error) {
		prefs, err := store.LoadPreferences(st)
		if err != nil {
			return false, -18, 12, err
		}
		target := prefs.NormalizeTargetLUFS
		if target == 0 {
			target = -18
		}
		maxGain := prefs.NormalizeMaxGainDB
		if maxGain <= 0 {
			maxGain = 12
		}
		return prefs.NormalizeEnabled, target, maxGain, nil
	}
	d.SaveNormalize = func(enabled bool, targetLUFS, maxGainDB float64) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.NormalizeEnabled = enabled
			prefs.NormalizeTargetLUFS = targetLUFS
			prefs.NormalizeMaxGainDB = maxGainDB
			return nil
		})
	}
	d.ApplyNormalize = func(enabled bool, targetLUFS, maxGainDB float64) {
		if p != nil {
			p.SetNormalization(player.NormalizationSettings{Enabled: enabled, TargetLUFS: targetLUFS, MaxGainDB: maxGainDB})
		}
	}
	d.LoadShortcutOverrides = func() (map[string]string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.ShortcutOverrides, err
	}
	d.LoadGlobalShortcuts = func() (bool, map[string]string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.GlobalShortcutsEnabled, prefs.GlobalShortcutOverrides, err
	}
	d.SaveGlobalShortcuts = func(enabled bool, m map[string]string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.GlobalShortcutsEnabled = enabled
			prefs.GlobalShortcutOverrides = m
			return nil
		})
	}
	d.ApplyGlobalShortcuts = h.applyGlobalShortcuts
	d.Quality = func() (string, error) {
		prefs, err := store.LoadPreferences(st)
		return prefs.Quality, err
	}
	d.SetQuality = func(quality string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.Quality = quality
			return nil
		})
	}
}

func (s *appServices) wireSongInfoDeps(d *appui.ShellDeps, h shellHandlers) {
	songExtras := s.songExtras
	songInfo := s.songInfo
	d.SongInfo = func(ctx context.Context, albumAudioID uint64) (*appui.SongInfo, error) {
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
	}
	d.SongQuality = func(ctx context.Context, hash string, albumID uint64) (*appui.SongQualityView, error) {
		if songExtras == nil || strings.TrimSpace(hash) == "" {
			return nil, nil
		}
		rq := privilege_lite.ResourceQuery{Hash: hash}
		if albumID != 0 {
			a := albumID
			rq.AlbumID = &a
		}
		res, err := songExtras.Privileges(ctx, []privilege_lite.ResourceQuery{rq})
		if err != nil || len(res) == 0 {
			return nil, err
		}
		return mapSongQuality(res[0]), nil
	}
	d.SongClimax = func(ctx context.Context, hash string) (*appui.SongClimaxView, error) {
		if songExtras == nil || strings.TrimSpace(hash) == "" {
			return nil, nil
		}
		segs, err := songExtras.Climax(ctx, hash)
		if err != nil || len(segs) == 0 {
			return nil, err
		}
		for _, s := range segs {
			if s.StartMS != nil && s.EndMS != nil && *s.EndMS > *s.StartMS {
				return &appui.SongClimaxView{StartMS: *s.StartMS, EndMS: *s.EndMS}, nil
			}
		}
		return nil, nil
	}
	d.SongRankingDetail = func(ctx context.Context, albumAudioID uint64) (*appui.SongRankingDetailView, error) {
		if songExtras == nil || albumAudioID == 0 {
			return nil, nil
		}
		ranking, err := songExtras.RankingFilter(ctx, albumAudioID, 1, 20)
		if err != nil || ranking == nil {
			return nil, err
		}
		view := &appui.SongRankingDetailView{}
		for _, row := range ranking.List {
			view.Rows = append(view.Rows, appui.SongRankingDetailRow{
				Name: row.Name, PlatformName: row.PlatformName, LogoURL: row.LogoPic,
				TopRanking: row.TopRanking, Count: row.Count,
			})
		}
		return view, nil
	}
	d.ArtistImages = func(ctx context.Context, hash string, albumAudioID uint64, count uint32) ([]string, error) {
		if songExtras == nil || strings.TrimSpace(hash) == "" {
			return nil, nil
		}
		res := images_audio.Resource{Hash: hash}
		if albumAudioID != 0 {
			res.AlbumAudioID = images_audio.ResourceID(albumAudioID)
		}
		groups, err := songExtras.ArtistImages(ctx, []images_audio.Resource{res}, count)
		if err != nil || len(groups) == 0 {
			return nil, err
		}
		out := make([]string, 0, 8)
		for _, artist := range groups[0] {
			if artist.AvatarURL != nil && strings.TrimSpace(*artist.AvatarURL) != "" {
				out = append(out, *artist.AvatarURL)
			}
			for _, portraits := range artist.Images {
				for _, p := range portraits {
					if p.URL != nil && strings.TrimSpace(*p.URL) != "" {
						out = append(out, *p.URL)
					}
				}
			}
		}
		return out, nil
	}
	d.SongExponent = func(ctx context.Context, mixSongID uint64) (*appui.SongExponentView, error) {
		exp, err := s.songFootprint.Exponent(ctx, mixSongID)
		if err != nil {
			return nil, err
		}
		view := &appui.SongExponentView{Days: 90}
		if exp != nil {
			view.ID = exp.ID
			view.IndexText = rawText(exp.Index)
			view.IndexChange = exp.IndexChange
			view.Rank = exp.Rank
			view.RankChange = rawText(exp.RankChange)
			view.Listeners = exp.Listeners
		}
		if trend, terr := s.songFootprint.ExponentTrend(ctx, mixSongID, 90); terr == nil && trend != nil {
			for _, p := range trend.Points {
				view.Points = append(view.Points, appui.SongExponentPoint{
					Label: time.Unix(p.Timestamp, 0).Format("01-02"),
					Value: p.Index,
				})
			}
		}
		return view, nil
	}
	d.ArtistProfileExtra = func(ctx context.Context, artistID uint64) (*appui.ArtistProfileExtra, error) {
		out := &appui.ArtistProfileExtra{}
		if info, err := s.artist.Info(ctx, artistID); err != nil {
			out.Failures = append(out.Failures, "资料")
		} else if info != nil {
			for _, sec := range info.Sections {
				out.Sections = append(out.Sections, appui.ArtistProfileSection{Title: sec.Title, Content: sec.Content})
			}
			for _, l := range info.Listeners {
				out.Listeners = append(out.Listeners, appui.ArtistListenerRow{Label: rawText(l.Label), Count: l.Count})
			}
			out.Songs, out.Albums, out.Videos = info.Songs, info.Albums, info.Videos
		}
		if prof, err := s.artist.Author(ctx, artistID); err != nil {
			out.Failures = append(out.Failures, "合作歌手")
		} else if prof != nil {
			for _, p := range prof.Profiles {
				for _, c := range p.Collaborators {
					out.Collaborators = append(out.Collaborators, appui.ArtistCollaboratorRow{
						Name: rawText(c.Name), Avatar: c.Avatar, Role: rawText(c.Roles), Songs: c.Songs,
					})
				}
			}
		}
		if mem, err := s.artist.Memory(ctx, artistID); err != nil {
			out.Failures = append(out.Failures, "听歌足迹")
		} else if mem != nil {
			out.Memory = &appui.ArtistMemoryView{
				Plays: mem.Stats.Plays, Duration: mem.Stats.Duration, FollowDays: mem.Stats.FollowDays,
				FirstListen: rawText(mem.Stats.FirstListen), Fans: mem.Stats.Fans, Total: mem.Stats.Total,
			}
		}
		if hw, err := s.artist.Hotwords(ctx, artistID); err != nil {
			out.Failures = append(out.Failures, "热词")
		} else if hw != nil {
			for _, w := range hw.Words {
				out.Hotwords = append(out.Hotwords, appui.ArtistHotwordRow{Word: rawText(w.Word), Frequency: w.Frequency})
			}
		}
		if len(out.Sections) == 0 && len(out.Listeners) == 0 && len(out.Collaborators) == 0 &&
			out.Memory == nil && len(out.Hotwords) == 0 && out.Songs == nil {
			return nil, nil
		}
		return out, nil
	}
	d.ArtistHotwordSongs = func(ctx context.Context, artistID uint64, word string) ([]domain.SearchSong, error) {
		res, err := s.artist.HotwordSongs(ctx, artistID, word, 1, 50)
		if err != nil || res == nil {
			return nil, err
		}
		out := make([]domain.SearchSong, 0, len(res.Items))
		for _, it := range res.Items {
			arts := make([]domain.ArtistRef, 0, len(it.Artists))
			for _, a := range it.Artists {
				arts = append(arts, domain.ArtistRef{ID: a.ID, Name: rawText(a.Name)})
			}
			out = append(out, domain.SearchSong{SongSummary: domain.SongSummary{
				ID: it.ID, Title: rawText(it.Title), Hash: rawText(it.Hash),
				AlbumID: it.AlbumID, DurationMS: it.DurationMS, Artists: arts,
			}})
		}
		return out, nil
	}
}

func (s *appServices) wireStartupDeps(d *appui.ShellDeps, h shellHandlers) {
	var autostartEnabledDep func() bool
	var setAutostartDep func(bool) error
	if runtime.GOOS == "linux" {
		autostartEnabledDep = platform.AutostartEnabled
		executable, _ := os.Executable()
		setAutostartDep = func(enabled bool) error { return platform.SetAutostart(enabled, executable) }
	}
	d.AutostartEnabled = autostartEnabledDep
	d.SetAutostart = setAutostartDep
}

func (s *appServices) wireTaskDeps(d *appui.ShellDeps, h shellHandlers) {
	taskCenter := s.taskCenter
	var tasksDep func() []appui.TaskRow
	var startImportDep func(url string) uint64
	var cancelTaskDep, retryTaskDep, removeTaskDep func(id uint64)
	if taskCenter != nil {
		tasksDep = func() []appui.TaskRow { return taskRows(taskCenter.Snapshot()) }
		startImportDep = taskCenter.StartImport
		cancelTaskDep = taskCenter.Cancel
		retryTaskDep = taskCenter.Retry
		removeTaskDep = taskCenter.Remove
	}
	d.Tasks = tasksDep
	d.StartImportTask = startImportDep
	d.CancelTask = cancelTaskDep
	d.RetryTask = retryTaskDep
	d.RemoveTask = removeTaskDep
}

func (s *appServices) wireUpdateDeps(d *appui.ShellDeps, h shellHandlers) {
	updater := s.updater
	var updateStatus func() appui.UpdateStatus
	var checkUpdates func()
	var setAutoUpdate, setAutoDownload func(bool) error
	if updatePluginReady.Load() {
		enabled := mygo.Updater.Enabled()
		updateStatus = func() appui.UpdateStatus {
			return appui.UpdateStatus{
				Enabled:      enabled,
				AutoCheck:    mygoupdater.AutomaticChecks(),
				AutoDownload: mygoupdater.AutomaticDownloads(),
				Available:    mygoupdater.AvailableVersion(),
				LastCheck:    mygoupdater.LastCheck(),
			}
		}
		checkUpdates = mygoupdater.CheckForUpdates
		setAutoUpdate = func(on bool) error { mygoupdater.SetAutomaticChecks(on); return nil }
		setAutoDownload = func(on bool) error { mygoupdater.SetAutomaticDownloads(on); return nil }
	}
	d.UpdateStatus = updateStatus
	d.CheckUpdates = checkUpdates
	d.SetAutoUpdate = setAutoUpdate
	d.SetAutoDownload = setAutoDownload
	d.Update = updater
}

func (s *appServices) wireW3Deps(d *appui.ShellDeps, h shellHandlers) {
	d.FreeListenScenes = func(ctx context.Context) ([]appui.FreeListenScene, error) {
		scenes, err := s.freeListen.Scenes(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]appui.FreeListenScene, 0, len(scenes))
		for _, sc := range scenes {
			var tag int64
			if sc.TagID != nil {
				tag = *sc.TagID
			}
			out = append(out, appui.FreeListenScene{ID: sc.ID, Name: sc.Name, TagID: tag, IconURL: sc.IconURL})
		}
		return out, nil
	}
	d.FreeListenSceneSongs = func(ctx context.Context, tagID int64) ([]domain.SearchSong, error) {
		if tagID <= 0 {
			return nil, nil
		}
		return s.freeListen.SceneSongs(ctx, uint32(tagID))
	}
	d.FreeListenSongPage = func(ctx context.Context, page, pageSize uint32) (*appui.FreeListenResult, error) {
		res, err := s.freeListen.FreeListenSongPage(ctx, page, pageSize)
		if err != nil {
			return nil, err
		}
		return &appui.FreeListenResult{Songs: res.Songs, CardTitle: res.CardTitle, HasMore: res.HasMore}, nil
	}
	d.DiscoveryCards = func(ctx context.Context) ([]appui.DiscoveryCardView, error) {
		cards, err := s.discoveryCard.RecommendCards(ctx, discoverycards.Query{})
		if err != nil {
			return nil, err
		}
		out := make([]appui.DiscoveryCardView, 0, len(cards))
		for _, card := range cards {
			songs := make([]domain.SearchSong, 0, len(card.Songs))
			for _, ds := range card.Songs {
				songs = append(songs, domain.SearchSong{SongSummary: ds.SongSummary})
			}
			view := appui.DiscoveryCardView{
				Title: card.Title, Description: card.Description, Songs: songs,
			}
			for _, g := range card.Groups {
				start, end := g.StartIndex, g.StartIndex+g.SongCount
				if start < 0 {
					start = 0
				}
				if end > len(songs) {
					end = len(songs)
				}
				var groupSongs []domain.SearchSong
				if start < end {
					groupSongs = songs[start:end]
				}
				view.Groups = append(view.Groups, appui.DiscoveryGroupView{
					Title: g.Title, SongCount: g.SongCount, Songs: groupSongs,
				})
			}
			out = append(out, view)
		}
		return out, nil
	}
}

func (s *appServices) wireWindowDeps(d *appui.ShellDeps, h shellHandlers) {
	quit := h.quit
	showMain := h.showMain
	st := s.st
	toggleMini := h.toggleMini
	d.SaveShortcutOverrides = func(m map[string]string) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.ShortcutOverrides = m
			return nil
		})
	}
	d.GlobalShortcuts = func() []appui.ShortcutInfo {
		globalShortcutMu.Lock()
		defer globalShortcutMu.Unlock()
		return append([]appui.ShortcutInfo(nil), globalShortcutInfos...)
	}
	d.About = aboutString
	d.ToggleMini = toggleMini
	d.ShowMain = showMain
	d.CloseChoice = h.closeChoice
	d.Quit = quit
	d.MinimizeWindow = func() {
		if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
			w.Minimize()
		}
	}
	d.ToggleMaximizeWindow = func() {
		if w := mainWin.Load(); w != nil && !w.IsDestroyed() {
			w.ToggleMaximize()
		}
	}
	d.CloseWindow = func() {
		if w := mainWin.Load(); w != nil && !w.IsDestroyed() {

			w.Update(func() { w.Close() })
		}
	}
	d.LoadCloseToTray = func() (bool, error) {
		prefs, err := store.LoadPreferences(st)
		if err != nil {
			return false, err
		}
		return prefs.CloseToTray, nil
	}
	d.SaveCloseToTray = func(on bool) error {
		return st.UpdatePreferences(func(prefs *store.Preferences) error {
			prefs.CloseToTray = on
			prefs.CloseChoiceMade = true
			return nil
		})
	}
}
