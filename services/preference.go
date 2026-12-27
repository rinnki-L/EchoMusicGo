package services

// 听歌偏好编排：user_preference（读）+ user_preference_update（差分写）。
// 端点走 request_grade（cloud+clear_defaults），依赖 preferencekit 的传输能力。
// 未登录时直接返回「请先登录」，不发请求。

import (
	"context"
	"fmt"

	"probe/api/user_preference"
	"probe/api/user_preference_update"
	"probe/apierr"
	"probe/apiutil"
	"probe/store"
)

// PreferenceClient 是偏好端点需要的模式化传输（apiutil.Client 天然满足）。
type PreferenceClient interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// PreferenceService 是听歌偏好的编排入口。
type PreferenceService struct {
	st     *store.Store
	client PreferenceClient
}

// NewPreference 构造服务。
func NewPreference(st *store.Store, client PreferenceClient) *PreferenceService {
	return &PreferenceService{st: st, client: client}
}

func (s *PreferenceService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Load 读取当前账号偏好。
func (s *PreferenceService) Load(ctx context.Context) (*user_preference.Preferences, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	prefs, apiErr := user_preference.Execute(ctx, s.client, id)
	if apiErr != nil {
		return nil, apiErr
	}
	return prefs, nil
}

// Update 提交差分偏好（只改传入的字段）。
func (s *PreferenceService) Update(ctx context.Context, q user_preference_update.Query) error {
	if err := s.ready(); err != nil {
		return err
	}
	id, err := Identity(s.st)
	if err != nil {
		return err
	}
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	_, apiErr := user_preference_update.Execute(ctx, s.client, id, q)
	if apiErr != nil {
		return apiErr
	}
	return nil
}
