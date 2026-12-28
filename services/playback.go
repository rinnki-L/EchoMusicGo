package services

// 播放编排：播放队列 + 音质决策 + 取址映射 + 播放历史。
//
// 依赖方向：services → api/playback + player + store。本文件不 import ui，
// 也不调用 player 包中 S1 并行开发的新接口（SetNext/Preload）；自动续播的
// 接线留给主代理（见 Play 的 TODO）。

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"probe/api/ktv_bg_video"
	"probe/api/playback"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/player"
	"probe/store"
)

// 播放模式取值与队列实现已收敛到 player（ui 与 services 共用）：
// 这里保留同名常量与构造器，调用点不必改动。
const (
	PlayModeSequence = player.PlayModeSequence
	PlayModeLoop     = player.PlayModeLoop
	PlayModeSingle   = player.PlayModeSingle
	PlayModeShuffle  = player.PlayModeShuffle
)

// NormalizePlayMode 把偏好/界面传来的模式收敛到四种取值；空串与未知值
// 一律回落到 sequence（旧行为），坏配置不该让播放不可用。
func NormalizePlayMode(mode string) string {
	return player.NormalizePlayMode(mode)
}

// Queue 是播放队列（实现见 player.Queue）。保留类型别名，公开 API 不变。
type Queue = player.Queue

// NewQueue 创建队列；传空时当前索引为 -1。
func NewQueue(items ...domain.SearchSong) *Queue {
	return player.NewQueue(items...)
}

// SongFromSummary 把歌单/缓存里的 SongSummary 转成队列条目。
func SongFromSummary(s domain.SongSummary) domain.SearchSong {
	return domain.SearchSong{SongSummary: s}
}

// QualityFromPreference 把偏好字符串映射成协议音质（对齐酷狗官方档位）。
// 未知值或空值一律回落到 standard，绝不根据用户名/头像等现象猜测会员能力。
// 会员/曲目是否支持某档由取址接口决定；不支持时 ResolveQuality 会自动降级。
func QualityFromPreference(prefs store.Preferences) domain.Quality {
	switch strings.ToLower(strings.TrimSpace(prefs.Quality)) {
	case "higher":
		return domain.QualityHigher
	case "flac":
		return domain.QualityFlac
	case "high", "hires", "hi-res":
		return domain.QualityHiRes
	case "viper_tape":
		return domain.QualityViperTape
	case "viper_clear":
		return domain.QualityViperClear
	case "viper_atmos":
		return domain.QualityViperAtmos
	case "automatic":
		return domain.QualityAutomatic
	default:
		return domain.QualityStandard
	}
}

// qualityFallbackChain 返回从 want 依次向下的音质降级链，最后一定是
// standard。酷狗各档的数值越大越高，某首曲目没有某档时按此顺序降级。
func qualityFallbackChain(want domain.Quality) []domain.Quality {
	if want < domain.QualityStandard || want > domain.QualityViperAtmos {
		want = domain.QualityStandard
	}
	chain := make([]domain.Quality, 0, int(want)+1)
	for q := want; q >= domain.QualityStandard; q-- {
		chain = append(chain, q)
	}
	return chain
}

// qualityDegradable 判断取址失败是否值得降一档重试：认证、取消、输入类
// 错误换档也解决不了，直接返回；其余（无该音质/无版权 URL 等）继续降级。
func qualityDegradable(err error) bool {
	var ae *apierr.ApiError
	if errors.As(err, &ae) {
		switch ae.Kind {
		case apierr.KindAuthentication, apierr.KindCancelled, apierr.KindInput:
			return false
		}
	}
	return true
}

// Player 是播放编排对播放内核的最小依赖；*player.Player 满足它。
// 故意不包含 SetNext/Preload：S1 正在并行新增，接线留给主代理。
type Player interface {
	Open(ctx context.Context, src player.Source) error
	Play()
	Pause()
	Stop()
	Playing() bool
	SetVolume(v float64)
	Position() time.Duration
	Duration() time.Duration
	Seek(t time.Duration)
}

// PlaybackService 是播放编排入口。零值不可用，必须用 NewPlayback。
type PlaybackService struct {
	st     *store.Store
	lib    *store.Library
	client EndpointCaller
	player Player
	queue  *Queue
	now    func() time.Time
	// 启动恢复：上次播放的当前曲目与进度；首次 Play 到这首时 Seek 过去后清空。
	resumeSongID string
	resumePos    time.Duration
	// resumeAutoPlay 记录上次退出时是否正在播放：true 时主程序在窗口就绪后
	// 自动续播当前曲，false 时恢复为暂停态等待用户起播。
	resumeAutoPlay bool
	// affinity 是播放地址域名亲和（评分/优选/失败降权）；nil 时不排序。
	affinity *DomainAffinity
	// outputFormats 返回当前远端输出设备支持的音频格式；nil/空表示不限。
	// 对齐上游 PlaybackService 的 m_cast->audioFormats，用于决定 omit_ogg。
	outputFormats func() []string
	// playSeq 是取址/打开代际：Play 与 PlayEffect 每次发起都递增，异步返回后
	// 若已有更新的操作则放弃 Open，避免旧请求覆盖新曲。
	playSeq atomic.Uint64
}

// SetOutputFormatsProvider 注入远端输出格式提供器（投屏设备能力）。nil 关闭。
func (s *PlaybackService) SetOutputFormatsProvider(fn func() []string) {
	if s == nil {
		return
	}
	s.outputFormats = fn
}

// omitOggForFormats 对齐 PlaybackSourceRequest::omitOgg：只有输出格式非空且
// 不含 ogg 时才省略 need_ogg；空表示设备没有给出限制，保持默认请求。
func omitOggForFormats(formats []string) bool {
	if len(formats) == 0 {
		return false
	}
	for _, f := range formats {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "ogg", "opus":
			// Opus 通常封装在 Ogg 中；外部 provider 直接给 opus 时也按支持
			// ogg 处理，避免把「仅 opus」误判为不支持而省略 need_ogg。
			return false
		}
	}
	return true
}

// SetAffinity 注入域名亲和；nil 关闭排序。
func (s *PlaybackService) SetAffinity(affinity *DomainAffinity) {
	if s == nil {
		return
	}
	s.affinity = affinity
}

// NewPlayback 构造播放服务；client 用于取址，player 可为 nil（只做取址时）。
func NewPlayback(st *store.Store, lib *store.Library, client EndpointCaller, p Player) *PlaybackService {
	return &PlaybackService{
		st:     st,
		lib:    lib,
		client: client,
		player: p,
		queue:  NewQueue(),
		now:    time.Now,
	}
}

// SetClock 注入时间源（播放历史用）；nil 恢复系统时钟。
func (s *PlaybackService) SetClock(now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	s.now = now
}

// Queue 返回播放队列。
func (s *PlaybackService) Queue() *Queue {
	if s.queue == nil {
		s.queue = NewQueue()
	}
	return s.queue
}

// Resolve 按偏好音质取址，并把 api 的 PlaybackSource 映射成 player.Source。
// 偏好文件损坏时回落到 standard：设置错误不应阻断播放。
func (s *PlaybackService) Resolve(ctx context.Context, song domain.SearchSong) (player.Source, error) {
	return s.ResolveEffect(ctx, song, domain.EffectNone)
}

// ResolveEffect 按偏好音质取址，并带上音效（伴奏/原唱等）。音效不参与
// 音质降级判定：换档解决不了「没有该音效版本」，但取址失败仍按原逻辑降级。
func (s *PlaybackService) ResolveEffect(ctx context.Context, song domain.SearchSong, effect domain.SoundEffect) (player.Source, error) {
	quality := domain.QualityStandard
	if s != nil && s.st != nil {
		if prefs, err := store.LoadPreferences(s.st); err == nil {
			quality = QualityFromPreference(prefs)
		}
	}
	return s.ResolveQualityEffect(ctx, song, quality, effect)
}

// Restore 从上次播放状态恢复队列、下标、模式与进度。队列恢复到「暂停态」：
// 播放器此时尚未装载音源，用户按播放键/空格时由 UI 触发一次完整取址 + Open
// 才会真正出声（见 Shell.togglePlay）。若上次退出时正在播放（state.Playing），
// 主程序在窗口就绪后自动续播当前曲；否则保持暂停等待用户起播。偏好关闭
// 「启动恢复上次播放」时直接返回，不动队列。
func (s *PlaybackService) Restore() {
	if s == nil || s.st == nil {
		return
	}
	if prefs, err := store.LoadPreferences(s.st); err == nil && !prefs.PlaybackResume {
		return
	}
	state, found, err := store.LoadPlaybackState(s.st)
	if err != nil {
		log.Printf("services: 读取上次播放状态失败: %v", err)
		return
	}
	if !found || len(state.Items) == 0 {
		return
	}
	items := make([]domain.SearchSong, len(state.Items))
	for i, sum := range state.Items {
		items[i] = SongFromSummary(sum)
	}
	q := s.Queue()
	q.Replace(items)
	q.SetMode(state.PlayMode)
	s.resumeAutoPlay = state.Playing
	if state.Index >= 0 && state.Index < len(items) {
		q.SetIndex(state.Index)
		if state.PositionMs > 0 {
			s.resumeSongID = items[state.Index].ID
			s.resumePos = time.Duration(state.PositionMs) * time.Millisecond
		}
	}
}

// RestoreAutoPlay 报告上次退出时是否正在播放，供主程序决定恢复后是否自动续播。
func (s *PlaybackService) RestoreAutoPlay() bool {
	if s == nil {
		return false
	}
	return s.resumeAutoPlay
}

// SaveState 把队列、下标、模式与当前进度写盘。辅助数据，失败只记日志。
func (s *PlaybackService) SaveState() {
	if s == nil || s.st == nil {
		return
	}
	q := s.Queue()
	sums := q.Summaries()
	state := store.PlaybackState{
		Items:    sums,
		Index:    q.Index(),
		PlayMode: q.Mode(),
	}
	if s.player != nil {
		posMs := s.player.Position().Milliseconds()
		// 播放器尚未装载音源（启动恢复后用户还没起播）时 Position() 恒为 0：
		// 别用 0 覆盖恢复出来的进度，否则定时保存 5 秒后就把「上次听到哪」
		// 抹掉了。保留内存里的 resumePos，等首次起播 Seek 用。
		if posMs == 0 && s.resumePos > 0 && s.resumeSongID != "" {
			if cur, ok := s.Queue().Current(); ok && cur.ID == s.resumeSongID {
				posMs = s.resumePos.Milliseconds()
			}
		}
		state.PositionMs = posMs
		// 只有真正开着音源时 Playing 才有意义；未打开时按暂停存取，
		// 避免「恢复出来的暂停队列」被误标成正在播放而自动续播。
		state.Playing = s.player.Playing()
	}
	if err := store.SavePlaybackState(s.st, state); err != nil {
		log.Printf("services: 保存上次播放状态失败: %v", err)
	}
}

// ResolveQuality 用显式音质取址；若该曲目没有所选音质，自动按档位逐级降级，
// 直到 standard。认证/取消/输入类错误不降级，直接返回。
func (s *PlaybackService) ResolveQuality(ctx context.Context, song domain.SearchSong, quality domain.Quality) (player.Source, error) {
	return s.ResolveQualityEffect(ctx, song, quality, domain.EffectNone)
}

// ResolveQualityEffect 是 ResolveQuality 加上音效参数。音效原样传给取址链，
// 音质回退规则不变（音效版本通常只有固定档位，取不到时仍按档位尝试）。
func (s *PlaybackService) ResolveQualityEffect(ctx context.Context, song domain.SearchSong, quality domain.Quality, effect domain.SoundEffect) (player.Source, error) {
	if s == nil || s.client == nil {
		return player.Source{}, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return player.Source{}, err
	}
	omitOgg := false
	if s.outputFormats != nil {
		omitOgg = omitOggForFormats(s.outputFormats())
	}
	var lastErr error
	for _, q := range qualityFallbackChain(quality) {
		if err := ctx.Err(); err != nil {
			return player.Source{}, apierr.New(apierr.KindCancelled, "操作已取消")
		}
		src, err := resolveSourceWithOmit(ctx, s.client, id, song, q, effect, omitOgg)
		if err == nil {
			if q != quality {
				log.Printf("services: 所选音质 %v 不可用，已自动降级到 %v", quality, q)
			}
			return s.applyAffinity(src), nil
		}
		lastErr = err
		if !qualityDegradable(err) {
			return player.Source{}, err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("音源为空")
	}
	return player.Source{}, lastErr
}

// PlayEffect 用指定音效重新取址并接着当前进度播放；用于播放中的「伴奏/原唱」
// 切换。保留播放位置与播放/暂停状态，不重复写播放历史。
//
// 异步取址可能持续数秒；返回后必须再次确认自己仍是当前请求（代际、ctx、队列
// 当前曲目都没有变化）才允许 Open，否则旧请求会把新歌/自动续播的新曲覆盖掉。
func (s *PlaybackService) PlayEffect(ctx context.Context, song domain.SearchSong, effect domain.SoundEffect) error {
	if s == nil || s.player == nil {
		return fmt.Errorf("services: 缺少播放器")
	}
	gen := s.playSeq.Add(1)
	wasPlaying := s.player.Playing()
	pos := s.player.Position()
	// 记录请求开始时的队列索引/当前曲：取址期间队列真正换曲才取消，不能
	// 用「目标歌是否在队列任意位置」判断（歌词命中可能直接播放队列里的歌）。
	queueIndex := s.Queue().Index()
	queueCurrentID := ""
	if cur, ok := s.Queue().Current(); ok {
		queueCurrentID = cur.ID
	}
	src, err := s.ResolveEffect(ctx, song, effect)
	if err != nil {
		return err
	}
	if err := s.checkEffectRequest(ctx, gen, queueIndex, queueCurrentID); err != nil {
		return err
	}
	if err := s.player.Open(ctx, src); err != nil {
		if s.affinity != nil {
			s.affinity.Observe(src.URL, false)
		}
		return err
	}
	if s.affinity != nil {
		s.affinity.Observe(src.URL, true)
	}
	if pos > 0 {
		s.player.Seek(pos)
	}
	if wasPlaying {
		s.player.Play()
	}
	return nil
}

// InvalidatePendingPlay 作废所有在途的取址/打开结果。自动续播（player 的
// SetNext 回调）在切点调用，保证自然播完换曲时旧效果请求不会覆盖新曲。
func (s *PlaybackService) InvalidatePendingPlay() {
	if s == nil {
		return
	}
	s.playSeq.Add(1)
}

// checkPlayRequest 在真正 Open 前复核请求是否仍有效：取消的代际或已取消的
// context 都要放弃，否则旧取址结果会覆盖新播放。PlayEffect 另用队列快照判断
// 是否真的切了曲；Play 不做队列成员判断（歌词命中可直接播放队列里的歌）。
func (s *PlaybackService) checkPlayRequest(ctx context.Context, gen uint64) error {
	if ctx != nil && ctx.Err() != nil {
		return apierr.New(apierr.KindCancelled, "操作已取消")
	}
	if s.playSeq.Load() != gen {
		return apierr.New(apierr.KindCancelled, "操作已取消")
	}
	return nil
}

// checkEffectRequest 检查队列索引/当前曲是否仍与请求开始时一致。
func (s *PlaybackService) checkEffectRequest(ctx context.Context, gen uint64, queueIndex int, queueCurrentID string) error {
	if err := s.checkPlayRequest(ctx, gen); err != nil {
		return err
	}
	if s.Queue().Index() != queueIndex {
		return apierr.New(apierr.KindCancelled, "操作已取消")
	}
	currentID := ""
	if cur, ok := s.Queue().Current(); ok {
		currentID = cur.ID
	}
	if currentID != queueCurrentID {
		return apierr.New(apierr.KindCancelled, "操作已取消")
	}
	return nil
}

// Play 取址 → 打开 → 播放 → 记录历史。
//
// TODO(S2/S3): 自动续播（OnEnd → PlayCurrent 或 queue.Next）不在本方法里接线，
// 由主代理在 player 与 S1 接口稳定后统一处理。
func (s *PlaybackService) Play(ctx context.Context, song domain.SearchSong) error {
	if s == nil || s.player == nil {
		return fmt.Errorf("services: 缺少播放器")
	}
	gen := s.playSeq.Add(1)
	src, err := s.Resolve(ctx, song)
	if err != nil {
		return err
	}
	if err := s.checkPlayRequest(ctx, gen); err != nil {
		return err
	}
	if err := s.player.Open(ctx, src); err != nil {
		if s.affinity != nil {
			s.affinity.Observe(src.URL, false)
		}
		return err
	}
	// 记录主域名播放成功，供下次优选。
	if s.affinity != nil {
		s.affinity.Observe(src.URL, true)
	}
	// 启动恢复：首次播放恢复到的当前曲目时，跳到上次的进度。
	if s.resumeSongID != "" && song.ID == s.resumeSongID && s.resumePos > 0 {
		s.player.Seek(s.resumePos)
	}
	s.resumeSongID, s.resumePos = "", 0
	s.player.Play()
	// 播放历史是辅助数据：写不进去不该让已开始的播放显示为失败。
	if err := s.RecordPlay(song.ID); err != nil {
		log.Printf("services: 播放已开始，但写入播放历史失败: %v", err)
	}
	return nil
}

// PlayCurrent 播放队列当前曲目（空队列返回错误）。
func (s *PlaybackService) PlayCurrent(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("services: 缺少播放器")
	}
	song, ok := s.Queue().Current()
	if !ok {
		return fmt.Errorf("services: 播放队列为空")
	}
	return s.Play(ctx, song)
}

// RecordPlay 追加一条播放历史（SQLite，source=playback）。
func (s *PlaybackService) RecordPlay(songID string) error {
	if s == nil || s.lib == nil {
		return fmt.Errorf("services: 缺少资料库")
	}
	if songID == "" {
		return fmt.Errorf("services: 歌曲 ID 无效")
	}
	return s.lib.RecordPlay(songID, s.now(), "playback")
}

// AddListenedDuration 把一次播放的媒体时长（毫秒）累加到该歌曲最近一条
// 播放历史。口径见 store.AddPlayedDuration：只按媒体播放位置计，暂停不计；
// 切歌/退出时由接线层传入本次位置。辅助数据，写失败只记录、不影响播放。
func (s *PlaybackService) AddListenedDuration(songID string, listenedMS int64) error {
	if s == nil || s.lib == nil {
		return fmt.Errorf("services: 缺少资料库")
	}
	if songID == "" {
		return fmt.Errorf("services: 歌曲 ID 无效")
	}
	if listenedMS <= 0 {
		return nil
	}
	return s.lib.AddPlayedDuration(songID, listenedMS)
}

// FlushListenedDuration 在退出时把当前曲的媒体播放位置结算进播放历史。
// 退出前不会触发切歌，所以最后一曲的时长要在这里补记；按媒体位置取，暂停
// 的时长不计；尚未真正装载音源（恢复出来的暂停队列）时位置为 0，直接跳过。
func (s *PlaybackService) FlushListenedDuration() {
	if s == nil || s.lib == nil || s.player == nil {
		return
	}
	song, ok := s.Queue().Current()
	if !ok || song.ID == "" {
		return
	}
	ms := s.player.Position().Milliseconds()
	if ms <= 0 {
		return
	}
	if err := s.lib.AddPlayedDuration(song.ID, ms); err != nil {
		log.Printf("services: 退出时结算听歌时长失败: %v", err)
	}
}

// resolveSource 把歌曲映射成 playback.Query 再映射回 player.Source。
// 与 bridge.ResolveFunc 共用，避免两套取址语义；不限制输出格式。
func resolveSource(ctx context.Context, client EndpointCaller, id apiutil.Identity, s domain.SearchSong, quality domain.Quality, effect domain.SoundEffect) (player.Source, error) {
	return resolveSourceWithOmit(ctx, client, id, s, quality, effect, false)
}

// resolveSourceWithOmit 是带上 omit_ogg 的取址实现：当远端输出设备明确不支持
// ogg 时，tracker 请求不追加 need_ogg=1（对齐 song_url_auth.rs:163-165）。
func resolveSourceWithOmit(ctx context.Context, client EndpointCaller, id apiutil.Identity, s domain.SearchSong, quality domain.Quality, effect domain.SoundEffect, omitOgg bool) (player.Source, error) {
	songID, err := parseID("歌曲", s.ID)
	if err != nil {
		return player.Source{}, err
	}
	albumID, err := parseID("专辑", s.AlbumID)
	if err != nil {
		return player.Source{}, err
	}
	src, err := playback.Resolve(ctx, client, id, domain.Query{
		Hash: s.Hash, SongID: songID, AlbumID: albumID,
		Quality: quality, Effect: effect, OmitOgg: omitOgg,
	})
	if err != nil {
		return player.Source{}, err
	}
	if src == nil {
		return player.Source{}, fmt.Errorf("音源为空")
	}
	// player.Open 支持主 URL 为空、仅走 Backup 的情况（player.go:52-93），
	// 故只有两者都空才判无可用 URL。
	if len(src.URLs) == 0 && len(src.BackupURLs) == 0 {
		return player.Source{}, fmt.Errorf("音源没有可用 URL")
	}
	out := player.Source{
		Backup:  nil,
		Headers: nil, // tracker URL 已带 key/auth；如需额外 header 在此扩展
	}
	if len(src.URLs) > 0 {
		out.URL = src.URLs[0]
		// 保留其余主 URL 作为备份候选（域名亲和据此排序，减少取址失败）。
		out.Backup = append(out.Backup, src.URLs[1:]...)
	}
	out.Backup = append(out.Backup, src.BackupURLs...)
	return out, nil
}

// KtvBackgroundVideo 拉当前曲目的 KTV 静音背景视频 URL 列表（可选资源，无则
// 空）。需登录态：端点要求 identity 的 userid/token。audioID 是 album_audio_id
// （MixSongID）。失败时上层按「无资源」回退静态封面，不阻断播放。
func (s *PlaybackService) KtvBackgroundVideo(ctx context.Context, audioID uint64) ([]string, error) {
	if s == nil || s.st == nil {
		return nil, fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return nil, fmt.Errorf("services: 缺少传输客户端")
	}
	if audioID == 0 {
		return nil, nil
	}
	id, err := authenticatedIdentity(s.st)
	if err != nil {
		return nil, err
	}
	tracks, err := ktv_bg_video.Execute(ctx, s.client, id, ktv_bg_video.Query{IDs: []uint64{audioID}})
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, t := range tracks {
		urls = append(urls, t.URLs...)
	}
	return urls, nil
}

// applyAffinity 按域名分数重排候选 URL（主 URL 与备份一起排序）；没有亲和
// 或只有单个候选时原样返回。
func (s *PlaybackService) applyAffinity(src player.Source) player.Source {
	if s == nil || s.affinity == nil {
		return src
	}
	if src.URL == "" {
		src.Backup = s.affinity.Rank(src.Backup)
		return src
	}
	candidates := make([]string, 0, 1+len(src.Backup))
	candidates = append(candidates, src.URL)
	candidates = append(candidates, src.Backup...)
	ranked := s.affinity.Rank(candidates)
	if len(ranked) == 0 {
		return src
	}
	return player.Source{URL: ranked[0], Backup: ranked[1:], Headers: src.Headers}
}
