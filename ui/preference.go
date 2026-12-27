package ui

// 听歌偏好 / 去重设置（t6b item2）。数据来自 user_preference，保存走
// user_preference_update 的差分子段。设置页里以「听歌偏好」分组呈现。
//
// 三个可编辑标量字段（推荐模式 / 性别 / 年龄）用文本输入，保存时只提交发生
// 变化的字段（空补丁由服务层拒绝）；语言/风格/推荐权重是服务端定义的 JSON
// 权重串，这里只读展示摘要，避免篡改未知结构。

import (
	"context"
	"log"

	"github.com/egoist/mygo/ui"
)

// ensurePreference 登录后第一次进入设置页时加载；未登录不请求。
func (s *Shell) ensurePreference() {
	if !s.loggedIn {
		s.pref = nil
		s.prefState = stateIdle
		return
	}
	if s.prefState != stateIdle {
		return
	}
	s.loadPreference()
}

func (s *Shell) loadPreference() {
	s.prefGen++
	gen := s.prefGen
	s.prefErr = ""
	if s.deps.LoadPreference == nil {
		s.prefState = stateUnavailable
		s.prefErr = "未接入听歌偏好服务"
		return
	}
	s.prefState = stateLoading
	fetch := s.deps.LoadPreference
	go func() {
		view, err := fetch(context.Background())
		s.update(func() { s.applyPreference(gen, view, err) })
	}()
}

func (s *Shell) applyPreference(gen uint64, view *PreferenceView, err error) {
	if gen != s.prefGen {
		return
	}
	if err != nil {
		log.Printf("ui: 听歌偏好加载失败: %v", err)
		s.pref = nil
		s.prefState = stateError
		s.prefErr = s.briefReason(err)
		return
	}
	if view == nil {
		s.pref = nil
		s.prefState = stateEmpty
		return
	}
	s.pref = view
	s.prefModeInput = view.RecommendationMode
	s.prefGenderInput = view.Gender
	s.prefAgeInput = view.Age
	s.prefBaseMode = view.RecommendationMode
	s.prefBaseGender = view.Gender
	s.prefBaseAge = view.Age
	s.prefState = stateLoaded
}

// savePreference 只提交有变化的标量字段。
func (s *Shell) savePreference() {
	if s.prefBusy {
		return
	}
	if s.deps.SavePreference == nil {
		s.notice = "未接入听歌偏好服务：修改只在本次运行生效"
		s.refresh()
		return
	}
	patch := PreferencePatch{}
	changed := false
	if s.prefModeInput != s.prefBaseMode {
		v := s.prefModeInput
		patch.RecommendationMode = &v
		changed = true
	}
	if s.prefGenderInput != s.prefBaseGender {
		v := s.prefGenderInput
		patch.Gender = &v
		changed = true
	}
	if s.prefAgeInput != s.prefBaseAge {
		v := s.prefAgeInput
		patch.Age = &v
		changed = true
	}
	if !changed {
		s.notice = "偏好没有变化"
		s.refresh()
		return
	}
	s.prefBusy = true
	save := s.deps.SavePreference
	go func() {
		err := save(context.Background(), patch)
		s.update(func() {
			s.prefBusy = false
			if err != nil {
				log.Printf("ui: 保存听歌偏好失败: %v", err)
				s.notice = "保存听歌偏好失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			s.prefBaseMode = s.prefModeInput
			s.prefBaseGender = s.prefGenderInput
			s.prefBaseAge = s.prefAgeInput
			s.notice = "听歌偏好已保存"
			s.refresh()
		})
	}()
}

// preferenceSection 是设置页的「听歌偏好」分组。
func (s *Shell) preferenceSection(c *ui.Context, k *settingsKit) {
	if s.deps.LoadPreference == nil {
		return
	}
	s.ensurePreference()
	k.group(c, "听歌偏好", func() {
		if !s.loggedIn {
			k.row(c, "账号", "听歌偏好需要酷狗账号", func() {
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}
		if s.prefState == stateLoading {
			k.stateRow(c, "加载中", "正在读取偏好…")
			return
		}
		if stateView(c, s.prefState, s.prefErr, "服务端没有返回听歌偏好", stateViewText{
			loading:     "正在读取偏好…",
			errorMsg:    "偏好加载失败：" + s.prefErr,
			unavailable: s.prefErr,
			idle:        "尚未加载",
		}) {
			return
		}
		k.row(c, "推荐模式", "服务端定义的推荐模式串", func() {
			ui.TextInput(c, &s.prefModeInput).Label("推荐模式").Width(160)
		})
		k.row(c, "性别", "用于个性化推荐", func() {
			ui.TextInput(c, &s.prefGenderInput).Label("性别").Placeholder("male / female / 空").Width(160)
		})
		k.row(c, "年龄", "用于个性化推荐", func() {
			ui.TextInput(c, &s.prefAgeInput).Label("年龄").Width(160)
		})
		k.row(c, "语言权重", "只读：服务端定义的权重串", func() {
			ui.Text(c, weightSummary(s.pref.Languages)).TextColor(k.t.TextMuted).FontSize(13).SingleLine()
		})
		k.row(c, "风格权重", "只读：服务端定义的权重串", func() {
			ui.Text(c, weightSummary(s.pref.Styles)).TextColor(k.t.TextMuted).FontSize(13).SingleLine()
		})
		k.row(c, "推荐权重", "只读：服务端定义的权重串", func() {
			ui.Text(c, weightSummary(s.pref.Recommendation)).TextColor(k.t.TextMuted).FontSize(13).SingleLine()
		})
		k.row(c, "保存", "只提交发生变化的字段", func() {
			if s.prefBusy {
				ui.Text(c, "保存中…").TextColor(k.t.TextMuted).FontSize(13)
				return
			}
			if pillButton(c, nil, "保存偏好", k.t.SurfaceHover, k.t.Text).Clicked() {
				s.savePreference()
			}
		})
	})
}

func weightSummary(w PreferenceWeightView) string {
	if w.Summary != "" {
		return w.Summary
	}
	if w.Encoded != "" {
		return w.Encoded
	}
	return "未设置"
}
