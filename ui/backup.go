package ui

// 设置与数据备份恢复 UI（t6b item5）。设置页「数据备份」分组。
//
// 导出/导入走系统文件对话框（goroutine 里阻塞，结果经 s.update 回主线程），
// 默认不含账号凭证；可选口令加密。版本校验与失败回滚由服务层负责，这里只
// 把失败原因（apierr 不含 URL/token）显示出来。

import (
	"fmt"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// maxBackupImportFileBytes 是导入对话框读入内存前的文件大小上限。服务层
// Import 还有同样的 768 MiB 信封校验；这里先按文件尺寸挡住超大文件，避免
// os.ReadFile 直接把内存打爆。变量仅为单测注入小上限。
var maxBackupImportFileBytes int64 = 768 << 20

func readBackupImportFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxBackupImportFileBytes {
		return nil, fmt.Errorf("备份文件过大（上限 %d MiB）", maxBackupImportFileBytes>>20)
	}
	return os.ReadFile(path)
}

// backupImportFailureNotice 统一导入失败文案：服务层（含插件事务）失败时已经
// 回滚设置、搜索历史、播放现场与插件目录，界面不能再说“未改动现有数据”。
func backupImportFailureNotice(reason string) string {
	return "导入备份失败：" + reason + "（已回滚设置与插件目录到导入前）"
}

func (s *Shell) backupSection(c *ui.Context, k *settingsKit) {
	if s.deps.ExportBackup == nil && s.deps.ImportBackup == nil {
		return
	}
	k.group(c, "数据备份", func() {
		k.row(c, "备份口令", "留空=不加密；导入加密备份需输入相同口令", func() {
			ui.TextInput(c, &s.backupPass).Label("备份口令").Placeholder("可选").Width(180)
		})
		if s.deps.ExportBackup != nil {
			k.row(c, "导出备份", "偏好 + 搜索历史 + 播放现场（不含账号凭证）", func() {
				if s.backupBusy {
					ui.Text(c, "处理中…").TextColor(k.t.TextMuted).FontSize(13)
					return
				}
				if pillButton(c, nil, "导出", k.t.SurfaceHover, k.t.Text).Clicked() {
					s.exportBackup()
				}
			})
		}
		if s.deps.ImportBackup != nil {
			k.row(c, "导入备份", "校验版本，写入失败自动回滚到导入前", func() {
				if s.backupBusy {
					ui.Text(c, "处理中…").TextColor(k.t.TextMuted).FontSize(13)
					return
				}
				if dangerButton(c, "导入").Clicked() {
					s.importBackup()
				}
			})
		}
	})
}

func (s *Shell) exportBackup() {
	if s.backupBusy || s.deps.ExportBackup == nil {
		return
	}
	s.backupBusy = true
	s.notice = ""
	pass := s.backupPass
	export := s.deps.ExportBackup
	go func() {
		data, err := export(pass)
		path := ""
		if err == nil {
			path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{
				Title:       "导出备份",
				DefaultPath: "echo-music-go-backup.json",
				ButtonLabel: "导出",
			})
			if err == nil && path != "" {
				if werr := os.WriteFile(path, data, 0o600); werr != nil {
					err = werr
				}
			}
		}
		s.update(func() {
			s.backupBusy = false
			switch {
			case err != nil:
				s.notice = "导出备份失败：" + s.briefReason(err)
			case path == "":
				s.notice = "已取消导出备份"
			default:
				s.notice = "备份已导出：" + path
			}
			s.refresh()
		})
	}()
}

func (s *Shell) importBackup() {
	if s.backupBusy || s.deps.ImportBackup == nil {
		return
	}
	s.backupBusy = true
	s.notice = ""
	pass := s.backupPass
	imp := s.deps.ImportBackup
	go func() {
		path, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:       "导入备份",
			ButtonLabel: "导入",
			Filters: []mygo.FileFilter{{
				Name:       "备份文件",
				Extensions: []string{"json"},
				MIMETypes:  []string{"application/json"},
			}},
		})
		cancelled := false
		if err != nil {
			// 打开对话框失败
		} else if len(path) == 0 {
			cancelled = true
		} else {
			var data []byte
			data, err = readBackupImportFile(path[0])
			if err == nil {
				err = imp(data, pass)
			}
		}
		s.update(func() {
			s.backupBusy = false
			switch {
			case cancelled:
				s.notice = "已取消导入备份"
			case err != nil:
				s.notice = backupImportFailureNotice(s.briefReason(err))
			default:
				// 插件根可能被整体替换：作废插件列表与首帧扩展点缓存，按新
				// 管理器重新聚合设置区/播放栏/声明式页面，无需重启。
				s.pluginState = stateIdle
				s.pluginMarketLoaded = false
				s.pluginMarketState = stateIdle
				s.refreshPluginContribs()
				s.notice = "备份已导入；偏好等设置下次启动完整生效"
			}
			s.refresh()
		})
	}()
}
