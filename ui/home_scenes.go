package ui

// item7：首页「概念场景」区块（ai_free_scene 场景切换 + ai_free_scene_recommend 推荐流）。
// 场景来自服务端配置，不硬编码；空/错态给原因与下一步，不造假。

import (
	"context"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ensureScenes 首次进入首页时拉一次场景目录。
func (s *Shell) ensureScenes() {
	if s.deps.FreeListenScenes == nil || s.scenesState != stateIdle {
		return
	}
	s.scenesGen++
	gen := s.scenesGen
	s.scenesState = stateLoading
	s.scenesErr = ""
	fetch := s.deps.FreeListenScenes
	go func() {
		scenes, err := fetch(context.Background())
		s.update(func() { s.applyScenes(gen, scenes, err) })
	}()
}

func (s *Shell) applyScenes(gen uint64, scenes []FreeListenScene, err error) {
	if gen != s.scenesGen {
		return
	}
	if err != nil {
		log.Printf("ui: 概念场景加载失败: %v", err)
		s.scenesState = stateError
		s.scenesErr = s.briefReason(err)
		return
	}
	if len(scenes) == 0 {
		s.scenesState = stateEmpty
		s.scenesErr = ""
		return
	}
	s.scenes = scenes
	s.scenesState = stateLoaded
	if s.sceneSel < 0 || s.sceneSel >= len(scenes) {
		s.sceneSel = 0
	}
	s.loadSceneSongs(scenes[s.sceneSel])
}

// loadSceneSongs 拉某场景标签的推荐歌（点击场景触发）。
func (s *Shell) loadSceneSongs(scene FreeListenScene) {
	if s.deps.FreeListenSceneSongs == nil || scene.TagID == 0 {
		return
	}
	s.sceneSongsFor = scene.TagID
	s.sceneSongsGen++
	gen := s.sceneSongsGen
	s.sceneSongsState = stateLoading
	s.sceneSongsErr = ""
	s.sceneSongs = nil
	fetch := s.deps.FreeListenSceneSongs
	tagID := scene.TagID
	go func() {
		songs, err := fetch(context.Background(), tagID)
		s.update(func() {
			if gen != s.sceneSongsGen {
				return
			}
			if err != nil {
				log.Printf("ui: 场景推荐加载失败: %v", err)
				s.sceneSongsState = stateError
				s.sceneSongsErr = s.briefReason(err)
				return
			}
			if len(songs) == 0 {
				s.sceneSongsState = stateEmpty
				return
			}
			s.sceneSongs = songs
			s.sceneSongsState = stateLoaded
		})
	}()
}

// homeScenesSection 画「概念场景」区块；未接入时整块省略。
func (s *Shell) homeScenesSection(c *ui.Context, t *ui.Theme) {
	if s.deps.FreeListenScenes == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "概念场景")
		switch s.scenesState {
		case stateLoading, stateIdle:
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 2, "场景加载中…")
			return
		}
		if stateView(c, s.scenesState, s.scenesErr,
			"暂无可用场景：稍后点刷新重试", stateViewText{
				loading: "场景加载中…", errorMsg: "场景加载失败：" + s.scenesErr,
				unavailable: s.scenesErr,
			}) {
			return
		}
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for i, scene := range s.scenes {
				bg := t.SurfaceHover
				if i == s.sceneSel {
					bg = t.Accent
				}
				if pillButton(c, nil, scene.Name, bg, t.Text).Clicked() {
					s.sceneSel = i
					s.loadSceneSongs(scene)
				}
			}
		})
		// 推荐流三态。
		switch s.sceneSongsState {
		case stateLoading, stateIdle:
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 4, "该场景歌曲加载中…")
			return
		}
		if stateView(c, s.sceneSongsState, s.sceneSongsErr,
			"这个场景暂时没有推荐歌曲：换个场景看看", stateViewText{
				loading: "场景歌曲加载中…", errorMsg: "场景推荐加载失败：" + s.sceneSongsErr,
				unavailable: s.sceneSongsErr,
			}) {
			return
		}
		cloudyCard(c, func() {
			for _, song := range s.sceneSongs {
				names := make([]string, 0, len(song.Artists))
				for _, a := range song.Artists {
					if a.Name != "" {
						names = append(names, a.Name)
					}
				}
				line := song.Title
				if len(names) > 0 {
					line += " · " + strings.Join(names, "、")
				}
				ui.Text(c, line).FontSize(13).TextColor(t.TextMuted).Padding(5, 0).MaxLines(1)
			}
		})
	})
}
