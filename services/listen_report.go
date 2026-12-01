package services

// 听歌事件上报（CSCC）：把播放开始/结束上报给内容分析服务（user_listen_report）。
// 与 ListeningReporter（等级时长账本）相互独立：本服务只发 start/end 事件。
// 未登录时静默跳过（端点需要账号），不当作错误。

import (
	"context"
	"fmt"

	"probe/api/user_listen_report"
	"probe/store"
)

// ListenReportClient 需要 CSCC 上报传输（*apiutil.Client 天然满足）。
type ListenReportClient interface {
	RequestCSCC(ctx context.Context, path, method string, params map[string]string, body []byte) ([]byte, error)
}

// ListenReportService 是听歌事件上报入口。
type ListenReportService struct {
	st     *store.Store
	client ListenReportClient
}

// NewListenReport 构造服务。
func NewListenReport(st *store.Store, client ListenReportClient) *ListenReportService {
	return &ListenReportService{st: st, client: client}
}

// Start 上报「开始播放」。
func (s *ListenReportService) Start(ctx context.Context, mixsongID uint64) error {
	return s.report(ctx, user_listen_report.Query{Event: user_listen_report.EventStart, MixSongID: mixsongID})
}

// End 上报「结束播放」；durationMS 是本次播放时长，completed 表示是否完整播放。
func (s *ListenReportService) End(ctx context.Context, mixsongID, durationMS uint64, completed bool) error {
	d := durationMS
	return s.report(ctx, user_listen_report.Query{Event: user_listen_report.EventEnd, MixSongID: mixsongID, DurationMS: &d, Completed: completed})
}

func (s *ListenReportService) report(ctx context.Context, q user_listen_report.Query) error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	if q.MixSongID == 0 {
		return nil
	}
	id, err := Identity(s.st)
	if err != nil {
		return err
	}
	if id.UserID == 0 || id.Token == "" {
		return nil // 未登录：不报，不算错误
	}
	_, apiErr := user_listen_report.Execute(ctx, s.client, id, q)
	return apiErr
}
