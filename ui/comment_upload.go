package ui

// 评论配图：选图 → BSS 上传 → 预览/移除 → 随评论提交。评论只引用上传后的
// cmtimg URL，不上传原始图片字节到评论接口。上传在后台 goroutine 执行，
// 结果回帧线程；同一时刻只允许一张图片在传。

import (
	"context"
	"strconv"

	"github.com/egoist/mygo/ui"
)

const commentMaxImages = 9

// resetCommentAttach 清空已上传配图并作废在途上传（切评论目标时调用）。
func (s *Shell) resetCommentAttach() {
	s.commentAttach = nil
	s.commentAttachBusy = false
	s.commentAttachGen++
}

func (s *Shell) pickCommentImage() {
	if s.commentAttachBusy || s.deps.PickCommentImageFile == nil || s.deps.UploadCommentImage == nil {
		return
	}
	if len(s.commentAttach) >= commentMaxImages {
		s.notice = "评论最多附带 9 张图片"
		s.refresh()
		return
	}
	pick := s.deps.PickCommentImageFile
	gen := s.commentAttachGen
	go func() {
		path, err := pick()
		s.update(func() {
			if gen != s.commentAttachGen {
				return // 选图期间已切换评论目标
			}
			if err != nil {
				s.notice = "选择评论图片失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			if path == "" {
				return // 用户取消
			}
			s.uploadCommentImage(path)
		})
	}()
}

func (s *Shell) uploadCommentImage(path string) {
	if s.commentAttachBusy || s.deps.UploadCommentImage == nil {
		return
	}
	upload := s.deps.UploadCommentImage
	gen := s.commentAttachGen
	s.commentAttachBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		image, err := upload(context.Background(), path)
		s.update(func() {
			if gen != s.commentAttachGen {
				return // 目标已切换：旧图片不属于当前评论
			}
			s.commentAttachBusy = false
			if err != nil {
				s.notice = "评论图片上传失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			if image != nil && image.URL != "" {
				s.commentAttach = append(s.commentAttach, *image)
			}
			s.refresh()
		})
	}()
}

func (s *Shell) removeCommentImage(index int) {
	if index < 0 || index >= len(s.commentAttach) {
		return
	}
	s.commentAttach = append(s.commentAttach[:index], s.commentAttach[index+1:]...)
	s.refresh()
}

// commentAttachRow 画评论配图添加/预览行。
func (s *Shell) commentAttachRow(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		if s.commentAttachBusy {
			ui.Text(c, "图片上传中…").TextColor(t.TextMuted).FontSize(CaptionSize)
		} else if len(s.commentAttach) < commentMaxImages {
			if pillButton(c, nil, "添加图片", t.SurfaceHover, t.Text).Clicked() {
				s.pickCommentImage()
			}
		}
		for i, image := range s.commentAttach {
			index := i
			ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
				s.coverElem(c, image.URL, 52, 52, CoverMedia)
				if iconButton(c, iconClose, "移除图片", "移除评论图片 "+strconv.Itoa(index+1)).Clicked() {
					s.removeCommentImage(index)
				}
			})
		}
		if len(s.commentAttach) > 0 {
			ui.Text(c, strconv.Itoa(len(s.commentAttach))+"/9").
				TextColor(t.TextMuted).FontSize(CaptionSize)
		}
	})
}
