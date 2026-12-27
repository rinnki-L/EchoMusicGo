package services

// 后台任务编排：把具体的长任务包装成 taskcenter.Runner 交给通用 Manager，
// 界面只读取快照渲染。Manager 本身与后端无关（见 internal/taskcenter），本
// 文件只负责三件事：
//  1. 定义任务种类与人类可读标题；
//  2. 把歌单导入端点（ImportLink / ImportStatus）串成「提交 → 轮询进度 → 结束」
//     的 Runner；
//  3. 用 apierr.Coerce 归一错误，保证任务失败文案里不出现 URL / 签名 / token。
//
// 云盘上传、插件安装等其它长任务今后只需在此新增一个 StartXxx 复用 Manager
// 与界面面板即可；本仓库暂无这两个后端，故未接入，也不伪造任务。
//
// 依赖方向：services → api/import_playlist / apierr / internal/taskcenter，
// 不 import ui。

import (
	"context"
	"fmt"
	"strings"
	"time"

	"probe/api/import_playlist"
	"probe/apierr"
	"probe/internal/taskcenter"
)

// 歌单导入轮询节奏：默认每 2 秒查一次状态，最多 60 次（约 2 分钟）。
// 到达上限后按「已提交、服务端继续处理」结束，避免任务中心里挂着永不结束
// 的任务；两个值都可在测试里改写。导入一旦开始，服务端会继续处理，取消/停止
// 轮询只影响本地跟踪，不会回滚服务端已提交的导入。
const (
	defaultImportPollInterval = 2 * time.Second
	defaultImportMaxPolls     = 60
)

// ImportTaskOps 是歌单导入任务需要的两个端点，*PlaylistWriteService 满足。
// 抽成接口便于单测注入假实现，不必构造真实加密/明文响应与登录态。
type ImportTaskOps interface {
	ImportLink(ctx context.Context, url string) (*import_playlist.ImportTask, error)
	ImportStatus(ctx context.Context, taskIDs []uint64) ([]import_playlist.ImportTask, error)
}

// TaskService 是后台任务中心的服务入口。零值不可用，必须用 NewTaskService。
type TaskService struct {
	manager      *taskcenter.Manager
	ops          ImportTaskOps
	pollInterval time.Duration
	maxPolls     int
}

// NewTaskService 构造任务服务。ops 为 nil 时歌单导入任务会明确失败（诚实提示）。
func NewTaskService(ops ImportTaskOps) *TaskService {
	return &TaskService{
		manager:      taskcenter.New(),
		ops:          ops,
		pollInterval: defaultImportPollInterval,
		maxPolls:     defaultImportMaxPolls,
	}
}

// OnChange 注册任务变化回调；接线层接 UI 重绘。
func (s *TaskService) OnChange(fn func()) { s.manager.OnChange(fn) }

// Snapshot 返回当前全部任务快照。
func (s *TaskService) Snapshot() []taskcenter.Task { return s.manager.Snapshot() }

// Cancel 请求取消一个进行中的任务。
func (s *TaskService) Cancel(id uint64) { s.manager.Cancel(id) }

// Retry 重试一个失败 / 已取消的任务。
func (s *TaskService) Retry(id uint64) { s.manager.Retry(id) }

// Remove 从列表移除一个已结束的任务。
func (s *TaskService) Remove(id uint64) { s.manager.Remove(id) }

// StartImport 用分享链接创建一个歌单导入后台任务，返回任务 ID。
// 参数校验放到 Runner 里做，这样链接非法的错误也以「失败任务」呈现给用户，
// 可直接在任务中心重试/移除。
func (s *TaskService) StartImport(url string) uint64 {
	url = strings.TrimSpace(url)
	return s.manager.Add(taskcenter.Spec{
		Kind:       "playlist_import",
		Title:      "导入歌单",
		Subtitle:   url,
		Cancelable: true,
		Retryable:  true,
		Make: func() taskcenter.Runner {
			return taskcenter.RunnerFunc(func(ctx context.Context, rep taskcenter.Reporter) error {
				return s.runImport(ctx, url, rep)
			})
		},
	})
}

// runImport 提交导入任务并轮询进度直到完成。
//
// 完成判定只用服务端返回的数字（Imported + Missed >= Total），不猜测状态码
// 语义（上游 status 取值本仓库无法确证）。没有 Total 时无法判定完成，按轮询
// 上限收尾并如实说明「服务端继续处理」。
func (s *TaskService) runImport(ctx context.Context, url string, rep taskcenter.Reporter) error {
	if s.ops == nil {
		return apierr.New(apierr.KindUnsupported, "未接入歌单导入服务")
	}
	if url == "" {
		return apierr.New(apierr.KindInput, "请输入歌单分享链接")
	}
	if !strings.Contains(url, "https://") {
		return apierr.New(apierr.KindInput, "歌单分享链接需以 https:// 开头")
	}
	created, err := s.ops.ImportLink(ctx, url)
	if err != nil {
		return apierr.Coerce(err)
	}
	if created == nil || created.TaskID == nil || *created.TaskID == 0 {
		return apierr.New(apierr.KindInternal, "导入任务标识为空")
	}
	if title := strings.TrimSpace(created.Title); title != "" {
		rep.Title(title)
	}
	rep.Message("已提交导入任务，等待服务端处理…")
	ids := []uint64{*created.TaskID}
	rep.Progress(importDone(created), importTotal(created))

	for poll := 0; poll < s.maxPolls; poll++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.pollInterval):
		}
		rows, err := s.ops.ImportStatus(ctx, ids)
		if err != nil {
			return apierr.Coerce(err)
		}
		if len(rows) == 0 {
			rep.Message("服务端暂未返回任务状态，继续等待…")
			continue
		}
		cur := rows[0]
		rep.Progress(importDone(&cur), importTotal(&cur))
		if msg := strings.TrimSpace(cur.Message); msg != "" {
			rep.Message(msg)
		}
		if importComplete(&cur) {
			rep.Message(importSummary(&cur))
			return nil
		}
	}
	rep.Message("已提交，服务端继续导入；可稍后在歌单里查看结果")
	return nil
}

// importDone 是已完成数：已导入 + 缺失（失败匹配也算处理完），缺字段按 0。
func importDone(t *import_playlist.ImportTask) uint64 {
	if t == nil {
		return 0
	}
	var done uint64
	if t.Imported != nil {
		done += *t.Imported
	}
	if t.Missed != nil {
		done += *t.Missed
	}
	return done
}

// importTotal 是服务端给出的总曲目数；缺失返回 0（表示总量未知）。
func importTotal(t *import_playlist.ImportTask) uint64 {
	if t == nil || t.Total == nil {
		return 0
	}
	return *t.Total
}

// importComplete 判定任务是否已处理完全部曲目。只在总数已知且大于 0 时才判完成，
// 避免把「服务端还没给出总数」误当成完成。
func importComplete(t *import_playlist.ImportTask) bool {
	total := importTotal(t)
	if total == 0 {
		return false
	}
	return importDone(t) >= total
}

// importSummary 把最终数字拼成一行可读结果，缺字段跳过。
func importSummary(t *import_playlist.ImportTask) string {
	parts := make([]string, 0, 3)
	if t.Total != nil {
		parts = append(parts, fmt.Sprintf("共 %d 首", *t.Total))
	}
	if t.Imported != nil {
		parts = append(parts, fmt.Sprintf("已导入 %d", *t.Imported))
	}
	if t.Missed != nil {
		parts = append(parts, fmt.Sprintf("缺失 %d", *t.Missed))
	}
	if len(parts) == 0 {
		return "导入完成"
	}
	return "导入完成：" + strings.Join(parts, " · ")
}
