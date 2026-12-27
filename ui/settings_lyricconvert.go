package ui

// 歌词简繁转换设置：把 internal/opencc 的档位映射成设置页分段控件，并在歌词
// 显示管线里按当前档位转换每行正文/译文/音译。实际转换由接线层注入的
// deps.ConvertLyricText（= services.ConvertText）完成，ui 不直接 import services。

import (
	"log"

	"github.com/egoist/mygo/ui"
)

// lyricConvertValues 与 lyricConvertLabels 一一对应。值必须与 opencc 的 profile
// 字符串一致（见 internal/opencc.Profiles）：空串=关，其余为四档转换。
var (
	lyricConvertValues = []string{"", "t2s", "s2t", "s2tw", "s2hk"}
	lyricConvertLabels = []string{"关", "繁→简", "简→繁", "繁→台", "繁→港"}
)

// normalizeLyricConvert 收敛到受支持档位；空串/未知值回落关闭。
func normalizeLyricConvert(profile string) string {
	for _, v := range lyricConvertValues {
		if v == profile {
			return v
		}
	}
	return ""
}

// lyricConvertIndex 返回档位在分段控件里的下标；未知回落 0（关）。
func lyricConvertIndex(profile string) int {
	profile = normalizeLyricConvert(profile)
	for i, v := range lyricConvertValues {
		if v == profile {
			return i
		}
	}
	return 0
}

// lyricConvertSection 是「歌词简繁转换」档位：选中即保存并立即重建当前歌词。
func (s *Shell) lyricConvertSection(c *ui.Context, k *settingsKit) {
	k.row(c, "歌词简繁转换", "按需转换歌词正文、译文与音译的简繁字形", func() {
		if k.pick(c, "歌词简繁转换", &s.lyricConvertPick, lyricConvertLabels...) {
			s.chooseLyricConvert(lyricConvertValues[s.lyricConvertPick])
		}
	})
}

// chooseLyricConvert 应用并保存简繁档位，然后重建已加载的歌词（无需重新下载，
// 当前句立即按新档位显示）。
func (s *Shell) chooseLyricConvert(profile string) {
	profile = normalizeLyricConvert(profile)
	s.lyricConvert = profile
	s.lyricConvertPick = lyricConvertIndex(profile)
	if save := s.deps.SaveLyricConvert; save != nil {
		if err := save(profile); err != nil {
			log.Printf("ui: 保存歌词简繁转换失败: %v", err)
			s.notice = "保存歌词简繁转换失败：" + s.briefReason(err)
		}
	}
	// 从原始文档按新档位重建显示文档（内含偏移与转换），当前歌词立即变化。
	s.rebuildLyricDoc()
	s.refresh()
}
