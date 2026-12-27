package services

// 登录验证码（CAPTCHA）确认编排：本地生成 SID/EDT 指纹 + 提交 /v4/verify_user_info。
//
// 端点契约见 api/verify_user_info（对齐上游 module/verify_user_info.rs）与
// api/sidedt（对齐上游 module/sidedt.rs:6-14）。这条链路只确认验证码，
// 不改变登录态：账号授权仍由 login/login_token 决定，确认成功也不代表已登录。
//
// 身份口径：指纹里的 mid/userid/dfid/webgl 全部取自当前设备/账号快照
// （services.Identity），没有快照时生成一次性随机渲染指纹（apiutil 内处理）。
//
// 依赖方向：services → api/apiutil/store，不碰 ui/main.go。

import (
	"context"
	"errors"
	"fmt"

	"probe/api/sidedt"
	"probe/api/verify_user_info"
	"probe/apiutil"
	"probe/store"
)

// VerificationService 是验证码确认的编排入口。零值不可用，必须用 NewVerification。
type VerificationService struct {
	st     *store.Store
	client EndpointCaller
}

// NewVerification 构造验证码服务。st 用于合成当前设备/账号快照，client 是端点传输。
func NewVerification(st *store.Store, client EndpointCaller) *VerificationService {
	return &VerificationService{st: st, client: client}
}

func (s *VerificationService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Fingerprint 用当前快照生成一轮 SID/EDT。SID/EDT 是一次性会话材料，
// 调用方不要持久化、不要写日志（apiutil/fingerprint.go 包注释）。
func (s *VerificationService) Fingerprint() (apiutil.Fingerprint, error) {
	if err := s.ready(); err != nil {
		return apiutil.Fingerprint{}, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return apiutil.Fingerprint{}, err
	}
	return apiutil.GenerateFingerprint(id)
}

// Submit 提交验证码：verifyType 只允许 23/32（api 层校验，其余类型返回 input）。
// 返回的 Acknowledgement 只表示服务端确认了这次提交，不是登录凭证。
func (s *VerificationService) Submit(ctx context.Context, eventID string, verifyType uint32, proof string) (*verify_user_info.Acknowledgement, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	acknowledgement, apiErr := verify_user_info.Execute(ctx, s.client, id, verify_user_info.Query{
		EventID:    eventID,
		VerifyType: verifyType,
		Proof:      proof,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return acknowledgement, nil
}

// SubmitSideDT 走 QML 侧 operation "sidedt"：同一份快照里生成指纹并提交，
// 返回 JSON 字节（{"acknowledged":true}）。与 Submit 的差别只是返回形态。
func (s *VerificationService) SubmitSideDT(ctx context.Context, eventID string, verifyType uint32, proof string) ([]byte, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	payload, apiErr := sidedt.Execute(ctx, s.client, id, verify_user_info.Query{
		EventID:    eventID,
		VerifyType: verifyType,
		Proof:      proof,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return payload, nil
}

// SubmitLoginChallenge 提交登录挑战回执。登录请求本身用 DeviceOnly 身份
// （login.Execute 会清空账号字段），验证与指纹必须与那次请求同源；不能
// 复用当前登录账号的快照，否则重登/换号时 userid 会错位。
func (s *VerificationService) SubmitLoginChallenge(ctx context.Context, eventID string, verifyType uint32, proof string) error {
	if err := s.ready(); err != nil {
		return err
	}
	id, err := Identity(s.st)
	if err != nil {
		return err
	}
	id = id.Apply(apiutil.DeviceOnly)
	if _, apiErr := verify_user_info.Execute(ctx, s.client, id, verify_user_info.Query{
		EventID:    eventID,
		VerifyType: verifyType,
		Proof:      proof,
	}); apiErr != nil {
		return apiErr
	}
	return nil
}

// RunBrowserVerification 启动本机回环验证页，交给 open 打开系统浏览器，
// 然后等待回执/取消/超时。回执通过 SubmitLoginChallenge 提交；
// 返回 nil 只代表服务端确认了回执，不代表登录成功——原登录仍需调用方重试。
func (s *VerificationService) RunBrowserVerification(ctx context.Context, eventID, appID string, open func(string) error) error {
	if err := s.ready(); err != nil {
		return err
	}
	if open == nil {
		return errors.New("services: 缺少浏览器打开器")
	}
	session := NewBrowserVerification(eventID, appID, func(ctx context.Context, id string, verifyType uint32, proof string) error {
		return s.SubmitLoginChallenge(ctx, id, verifyType, proof)
	})
	url, err := session.Begin()
	if err != nil {
		return err
	}
	defer session.Close()
	if err := open(url); err != nil {
		return errors.New("services: 无法打开默认浏览器，请检查系统设置后重试")
	}
	return session.Wait(ctx)
}
