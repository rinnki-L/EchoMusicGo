package ui

// 云盘上传 UI（t6b item6）。云盘页标题栏「上传」入口。
//
// 外部 BSS 直传当前未接入（services.CloudUploadService.CloudUploadSupported()
// 返回 false）：点击时明确提示「该能力当前不可用」，绝不假装可用或伪造进度。

import "github.com/egoist/mygo/ui"

// cloudUploadAvailable 报告当前是否具备云盘上传能力（外部传输可用）。
func (s *Shell) cloudUploadAvailable() bool {
	return s.deps.CloudUploadSupported != nil && s.deps.CloudUploadSupported()
}

// cloudUploadAction 画云盘页的「上传」按钮并处理点击。
func (s *Shell) cloudUploadAction(c *ui.Context) {
	if s.deps.CloudUploadSupported == nil {
		return
	}
	if !iconButton(c, iconPlus, "上传到云盘", "上传到音乐云盘").Clicked() {
		return
	}
	if !s.cloudUploadAvailable() {
		s.notice = "云盘上传当前不可用：缺少外部 BSS 传输能力"
		s.refresh()
		return
	}
	// 传输可用但本版本未接上传流程时，也如实提示，不伪造。
	s.notice = "云盘上传流程尚未接入"
	s.refresh()
}
