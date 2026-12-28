package ui

import (
	"context"
	"testing"
)

// 账号重置后，旧账号的每日推荐历史目录请求迟到返回时必须丢弃。
func TestDailyHistoryIgnoresStaleResponseAfterAccountReset(t *testing.T) {
	release := make(chan struct{})
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		DailyHistory: func(ctx context.Context) ([]DailyHistoryDay, error) {
			<-release
			return []DailyHistoryDay{{Title: "旧账号日期"}}, nil
		},
	})
	s.loadDailyHistory()
	s.resetAccountScopedCaches() // 账号切换/登出：递增代际并清空 dailyDays
	close(release)
	up.flush(t, 1)
	if len(s.dailyDays) != 0 {
		t.Fatalf("旧账号的每日历史目录不应回填：%+v", s.dailyDays)
	}
}
