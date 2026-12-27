package ui

// 播放页可选视频资源（动态专辑封面 / KTV 背景）：后台拉 URL，视图里惰性打开
// MyGo 播放器（纯 Go；Linux 用 GStreamer，缺失时 video.OpenURL 返回错误 → 回退
// 静态封面）。播放器按资源键缓存，换曲即关闭；静音循环。绝不把视频 URL 写日志。

import (
	"context"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// npVideoState 是一个可选视频资源的缓存与状态。
type npVideoState struct {
	key       string // 当前资源键（曲目/类型）
	urls      []string
	fetched   bool
	fetching  bool
	player    *ui.VideoPlayer
	openTried bool
	gen       uint64
}

// reset 换键：关闭旧播放器并清空状态。调用须在主线程（视图或输入处理里）。
func (st *npVideoState) reset(key string) {
	if st.player != nil {
		st.player.Close()
		st.player = nil
	}
	st.key = key
	st.urls = nil
	st.fetched = false
	st.fetching = false
	st.openTried = false
	st.gen++
}

// npEnsureVideo 保证 st 对应 key 的资源已拉取一次（后台）；loader 为 nil 表示未接入。
func (s *Shell) npEnsureVideo(st *npVideoState, key string, loader func(context.Context) ([]string, error)) {
	if loader == nil {
		if st.key != key {
			st.reset(key)
		}
		return
	}
	if st.key != key {
		st.reset(key)
	}
	if st.fetching || st.fetched {
		return
	}
	st.fetching = true
	st.gen++
	gen := st.gen
	go func() {
		urls, err := loader(context.Background())
		s.update(func() {
			if gen != st.gen {
				return
			}
			st.fetching = false
			st.fetched = true
			if err != nil {
				st.urls = nil
				return
			}
			st.urls = urls
		})
	}()
}

// npVideoPlayer 取（并惰性打开）st 的播放器；无 URL 或打开失败返回 nil（静态回退）。
// 须在主线程调用；只在第一次尝试打开，避免每帧重试。
func (s *Shell) npVideoPlayer(st *npVideoState) *ui.VideoPlayer {
	if st.player != nil {
		return st.player
	}
	if len(st.urls) == 0 || st.openTried {
		return nil
	}
	st.openTried = true
	p, err := video.OpenURL(st.urls[0])
	if err != nil {
		return nil
	}
	p.SetLoop(true).SetMuted(true)
	st.player = p
	return p
}

// closeNpVideos 关闭动态封面 / KTV 背景两个可选视频播放器，释放解码与 GPU
// 资源。收起播放页、切走 cover/ktv 皮肤时调用；须在主线程。按空键 reset 会
// 关闭底层 VideoPlayer 并让在途拉取（gen 不匹配）作废。
func (s *Shell) closeNpVideos() {
	s.npCoverVideo.reset("")
	s.npKtvVideo.reset("")
}

// npDynamicCoverVideo 为动态封面触发一次拉取（音频 id / 专辑 id 来自当前曲）。
func (s *Shell) npDynamicCoverVideo() {
	if s.deps.LoadDynamicCover == nil || !s.hasPlaying {
		return
	}
	audio, _ := parseMixSongID(s.nowPlaying.ID)
	album, _ := parseAlbumID(s.nowPlaying.AlbumID)
	s.npEnsureVideo(&s.npCoverVideo, "cover:"+s.nowPlaying.ID, func(ctx context.Context) ([]string, error) {
		return s.deps.LoadDynamicCover(ctx, audio, album)
	})
}

// npKtvBackgroundVideo 为 KTV 皮肤触发一次背景视频拉取（需登录）。
func (s *Shell) npKtvBackgroundVideo() {
	if s.deps.LoadKtvVideo == nil || !s.hasPlaying {
		return
	}
	audio, _ := parseMixSongID(s.nowPlaying.ID)
	s.npEnsureVideo(&s.npKtvVideo, "ktv:"+s.nowPlaying.ID, func(ctx context.Context) ([]string, error) {
		return s.deps.LoadKtvVideo(ctx, audio)
	})
}

// npVideoClip 把播放器画成铺满的封面（圆角可选）。
func npVideoClip(c *ui.Context, p *ui.VideoPlayer, radius float32) {
	ui.Video(c, p).Fill().Fit(ui.Cover).Radius(radius)
}
