package services

// 更新检查服务：包装 internal/updater，查询 GitHub Releases 并给出是否可更新 + 下载页。
// 只做检查，不做自动下载/安装（安装平台相关且高风险，见 README 的更新流程说明）。

import (
	"context"

	"probe/internal/updater"
	"probe/internal/version"
)

// 发布仓库（与 git remote / mygo.json 一致）。
const (
	updateOwner = "rinnki-L"
	updateRepo  = "EchoMusicGo"
)

// UpdateInfo 是一次检查的结果。
type UpdateInfo struct {
	Current   string
	Latest    string
	PageURL   string
	Notes     string
	Available bool
}

// UpdateService 是更新检查入口。
type UpdateService struct {
	checker updater.Checker
}

// NewUpdate 使用默认 GitHub 仓库与默认 HTTP 客户端。
func NewUpdate() *UpdateService {
	return &UpdateService{checker: updater.Checker{Owner: updateOwner, Repo: updateRepo}}
}

// NewUpdateWith 注入 checker（测试/自定义仓库用）。
func NewUpdateWith(checker updater.Checker) *UpdateService {
	return &UpdateService{checker: checker}
}

// Check 查询最新版本并与当前版本比较。
func (s *UpdateService) Check(ctx context.Context) (*UpdateInfo, error) {
	rel, err := s.checker.Latest(ctx)
	if err != nil {
		return nil, err
	}
	cur := version.String()
	return &UpdateInfo{
		Current:   cur,
		Latest:    rel.Version,
		PageURL:   rel.PageURL,
		Notes:     rel.Notes,
		Available: updater.IsNewer(cur, rel.Version),
	}, nil
}
