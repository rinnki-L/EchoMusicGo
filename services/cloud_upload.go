package services

// 云盘上传编排（user_cloud_upload 五阶段）。
//
// 传输边界：auth/initiate/part/complete 需向 BSS 端点直传，当前 apiutil 未实现
// request_cloud_upload；服务层据此显式返回 KindUnsupported（不伪造、不引依赖）。
// add 阶段走 mcloud 加密信封（已具备），可独立工作。
//
// UI 侧：CloudUploadSupported() 返回 false 时应显示「当前版本不支持云盘上传」，
// 而不是发起一个必然失败的流程。

import (
	"context"
	"fmt"

	"probe/api/user_cloud_upload"
	"probe/apierr"
	"probe/apiutil"
	"probe/store"
)

// CloudUploadService 是云盘上传的编排入口。
type CloudUploadService struct {
	st     *store.Store
	client uploadModeClient
}

// uploadModeClient 是模式化传输（apiutil.Client 天然满足）。
type uploadModeClient interface {
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// NewCloudUpload 构造服务。
func NewCloudUpload(st *store.Store, client uploadModeClient) *CloudUploadService {
	return &CloudUploadService{st: st, client: client}
}

// CloudUploadSupported 报告当前版本是否具备 BSS 直传能力。
func (s *CloudUploadService) CloudUploadSupported() bool { return false }

func (s *CloudUploadService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

func (s *CloudUploadService) run(ctx context.Context, q user_cloud_upload.Query) (*user_cloud_upload.BssData, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	dto, apiErr := user_cloud_upload.Execute(ctx, s.client, nil, id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	data, ok := dto.(*user_cloud_upload.BssData)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "云盘上传返回类型不符")
	}
	return data, nil
}

// Auth 申请上传授权。
func (s *CloudUploadService) Auth(ctx context.Context, hash string) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StageAuth, Hash: hash})
}

// Initiate 初始化分片上传。
func (s *CloudUploadService) Initiate(ctx context.Context, hash, ext, authorization string) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StageInitiate, Hash: hash, Ext: ext, Authorization: authorization})
}

// Part 上传一个分片（data 为 base64）。
func (s *CloudUploadService) Part(ctx context.Context, hash string, transfer user_cloud_upload.Transfer, data string, part uint32) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StagePart, Hash: hash, Transfer: transfer, Data: data, Part: part})
}

// Complete 合并分片。
func (s *CloudUploadService) Complete(ctx context.Context, hash string, transfer user_cloud_upload.Transfer, parts uint32) (*user_cloud_upload.BssData, error) {
	return s.run(ctx, user_cloud_upload.Query{Stage: user_cloud_upload.StageComplete, Hash: hash, Transfer: transfer, Parts: parts})
}

// Add 把已上传的文件登记进云盘（mcloud 加密信封，独立于 BSS 传输）。
func (s *CloudUploadService) Add(ctx context.Context, file user_cloud_upload.CloudFile) (*user_cloud_upload.AddData, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	add, apiErr := user_cloud_upload.ExecuteAdd(ctx, s.client, id, file)
	if apiErr != nil {
		return nil, apiErr
	}
	return add, nil
}
