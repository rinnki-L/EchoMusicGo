package services

// 「设置 → 账号与安全」编排：登录设备列表 / 踢下线 / 资料编辑 / 头像上传与更新。
//
// 五个端点都要求登录态（见各 op.go 的 requireAccount），本层未登录直接返回
// 「请先登录」，不发请求。错误文案只保留首行，不含 URL/query/token
// （apierr 本身不嵌凭证，见 apierr 包注释）。
//
// 头像上传（user_avatar_upload）走 apiutil.UploadAvatar 的固定图片服务；
// 本层只负责读文件与映射，传输/校验错误原样上抛。设置页头像入口此前按用户
// 要求移除（见 ui/account_security.go），本层 API/service 保留供后续入口复用。

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"time"

	"probe/api/login_device"
	"probe/api/login_device_kick"
	"probe/api/user_avatar_upload"
	"probe/api/user_update"
	"probe/api/user_update_avatar"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// AccountSecurityService 是账号安全编排入口。零值不可用，必须用 NewAccountSecurity。
type AccountSecurityService struct {
	st     *store.Store
	client AccountWriteClient
}

// AccountWriteClient 是账号写操作需要的传输面：
// 普通 RequestEndpoint（设备列表/踢线/其它读）与 request_grade 模式化写。
// *apiutil.Client 天然满足。
type AccountWriteClient interface {
	EndpointCaller
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// ProfilePatch 是资料差分补丁：nil 字段表示不变，生日/个性签名的空串表示清空
// （对齐 user_update.rs:12-21）。
type ProfilePatch struct {
	Nickname  *string
	Gender    *uint32
	Birthday  *string
	Signature *string
	Province  *string
	City      *string
}

// AvatarUpdate 是更新头像的结果：AvatarURL 是服务端 CDN 地址；
// ReviewPending 表示「已提交待审核」，此时头像可能还没生效。
type AvatarUpdate struct {
	AvatarURL     string
	ReviewPending bool
}

// nowLocalDate 返回本地日期 YYYYMMDD（上传 checksum 的入参）；测试可替换。
var nowLocalDate = func() string { return time.Now().Format("20060102") }

// NewAccountSecurity 构造账号安全服务。
func NewAccountSecurity(st *store.Store, client AccountWriteClient) *AccountSecurityService {
	return &AccountSecurityService{st: st, client: client}
}

func (s *AccountSecurityService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Devices 拉取当前账号的登录设备列表（当前设备优先，其次最近活跃）。
func (s *AccountSecurityService) Devices(ctx context.Context) ([]domain.LoginDevice, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := authenticatedIdentity(s.st)
	if err != nil {
		return nil, err
	}
	return login_device.Execute(ctx, s.client, id)
}

// KickDevice 显式登出一台已列出的设备。设备行里的活跃时间/AppID/客户端版本/
// 传输指纹是服务端登出的必需参数；缺失时由 api 层统一给出「请选择可移除的
// 其它登录设备」（不在这里另造一套校验）。
func (s *AccountSecurityService) KickDevice(ctx context.Context, device domain.LoginDevice) error {
	if err := s.ready(); err != nil {
		return err
	}
	id, err := authenticatedIdentity(s.st)
	if err != nil {
		return err
	}
	ack, apiErr := login_device_kick.Execute(ctx, s.client, id, login_device_kick.Query{
		TargetMID:            device.ID,
		ActiveAtSeconds:      valueOrZero(device.ActiveAtSeconds),
		AppID:                uint32ValueOrZero(device.AppID),
		ClientVersion:        uint32ValueOrZero(device.ClientVersion),
		TransportFingerprint: device.TransportFingerprint,
	})
	if apiErr != nil {
		return apiErr
	}
	if ack == nil || !ack.Removed {
		return apierr.New(apierr.KindBusiness, "登出设备未生效")
	}
	return nil
}

// UpdateProfile 提交资料差分补丁。字段语义与校验在 api/user_update：
// 性别 >2、必填字段空串、签名超 120 码元、空补丁都会返回 input 错误。
func (s *AccountSecurityService) UpdateProfile(ctx context.Context, patch ProfilePatch) error {
	if err := s.ready(); err != nil {
		return err
	}
	id, err := authenticatedIdentity(s.st)
	if err != nil {
		return err
	}
	ack, apiErr := user_update.Execute(ctx, s.client, id, user_update.Query{
		Nickname:  patch.Nickname,
		Gender:    patch.Gender,
		Birthday:  patch.Birthday,
		Signature: patch.Signature,
		Province:  patch.Province,
		City:      patch.City,
	})
	if apiErr != nil {
		return apiErr
	}
	if ack == nil || !ack.Updated {
		return apierr.New(apierr.KindBusiness, "资料更新未生效")
	}
	return nil
}

// UploadAvatar 读取本地图片并上传，返回服务端文件名（供 UpdateAvatar 使用）。
// 传输缺失（测试替身）时返回 KindUnsupported；调用方不应把 unsupported
// 当成上传成功。
func (s *AccountSecurityService) UploadAvatar(ctx context.Context, imagePath string) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	id, err := authenticatedIdentity(s.st)
	if err != nil {
		return "", err
	}
	info, statErr := os.Stat(imagePath)
	if statErr != nil || !info.Mode().IsRegular() {
		// 不回显路径（可能含用户名/目录结构）。
		return "", apierr.New(apierr.KindInput, "读取头像图片失败")
	}
	if info.Size() <= 0 || info.Size() > user_avatar_upload.MaxImageBytes {
		return "", apierr.New(apierr.KindInput, "头像图片不能超过 8 MB")
	}
	image, readErr := os.ReadFile(imagePath)
	if readErr != nil {
		// 不回显路径（可能含用户名/目录结构）。
		return "", apierr.New(apierr.KindInput, "读取头像图片失败")
	}
	upload, apiErr := user_avatar_upload.Execute(ctx, s.client, id, user_avatar_upload.Query{
		ImageBase64: base64.StdEncoding.EncodeToString(image),
		LocalDate:   nowLocalDate(),
	})
	if apiErr != nil {
		return "", apiErr
	}
	if upload == nil || upload.FileName == "" {
		return "", apierr.New(apierr.KindDecode, "头像上传未返回文件名")
	}
	return upload.FileName, nil
}

// UpdateAvatar 用已上传的文件名更新账号头像。
func (s *AccountSecurityService) UpdateAvatar(ctx context.Context, fileName string) (*AvatarUpdate, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := authenticatedIdentity(s.st)
	if err != nil {
		return nil, err
	}
	update, apiErr := user_update_avatar.Execute(ctx, s.client, id, user_update_avatar.Query{FileName: fileName})
	if apiErr != nil {
		return nil, apiErr
	}
	if update == nil {
		return nil, apierr.New(apierr.KindDecode, "更新头像未返回结果")
	}
	return &AvatarUpdate{AvatarURL: update.AvatarURL, ReviewPending: update.ReviewPending}, nil
}

// valueOrZero 把可选 u64 转成上游 Query 要求的必填值（缺失即 0，由 api 层判无效）。
func valueOrZero(value *uint64) uint64 {
	if value == nil {
		return 0
	}
	return *value
}

// uint32ValueOrZero 同上，针对 u32。
func uint32ValueOrZero(value *uint32) uint32 {
	if value == nil {
		return 0
	}
	return *value
}
