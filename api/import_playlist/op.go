// Package import_playlist 实现外部歌单导入端点（上游 module/import_playlist.rs）：
// 分享链接 / 截图上传统一入口，多变体 action，import 在 JSON body 里鉴权。
package import_playlist

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpImportPlaylist,
		SnakeName:  "import_playlist",
		Upstream:   "module/import_playlist.rs",
		OriginHint: "gateway.kugou.com /assetservice/import/v1/* + /pubsongs/v1/query_task",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "import_playlist 查询类型不匹配")
			}
			client, ok := c.(Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "import_playlist 传输客户端不支持指定请求模式")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Action 对齐 import_playlist.rs:11-35 的 tagged enum Query。
type Action string

const (
	ActionLink        Action = "link"
	ActionSubmitImage Action = "submit_image"
	ActionScreenshot  Action = "screenshot"
	ActionStatus      Action = "status"
	ActionResult      Action = "result"
	ActionCount       Action = "count"
)

// Query 对齐 import_playlist.rs:11-35：一个 action 一套字段。
type Query struct {
	Action      Action
	URL         string
	TaskSN      string
	ImageBase64 string
	CloudListID uint64
	Title       string
	TaskIDs     []uint64
	Page        uint32
	PageSize    uint32
}

// Client 只声明本端点用到的传输模式 request_import = clear_defaults（保留 Android 签名）。
type Client interface {
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

var _ Client = (*apiutil.Client)(nil)

// importLimits 对齐 import_playlist.rs:275/290/307/319/330 的边界。
const (
	maxImportURLBytes   = 8192
	maxTaskSNBytes      = 128
	maxImageBase64Bytes = 14 * 1024 * 1024
	maxStatusTaskIDs    = 100
	maxResultTitleBytes = 1024
	minResultPageSize   = 1
	maxResultPageSize   = 100
)

// Execute 对齐 import_playlist.rs:264-382：登录 → 组装 action body → 明文 JSON 请求
// （clear_defaults，身份在 body）→ 按 action 转换。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (any, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	body := map[string]any{
		"userid": strconv.FormatUint(id.UserID, 10),
		"token":  id.Token,
	}
	path, apiErr := fillBody(body, q)
	if apiErr != nil {
		return nil, apiErr
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Encoding()
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   path,
		Method: http.MethodPost,
		Params: map[string]string{
			"appid":      "3116",
			"clientver":  "11440",
			"clienttime": strconv.FormatInt(time.Now().Unix(), 10),
			"mid":        id.MID,
			"uuid":       "-",
			"dfid":       id.DFID,
		},
		Body: payload,
	}
	raw, reqErr := client.RequestClearDefaults(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return convertAction(raw, q)
}

// fillBody 按 action 校验字段并填充 body，返回请求路径。对齐 import_playlist.rs:273-343。
func fillBody(body map[string]any, q Query) (string, *apierr.ApiError) {
	switch q.Action {
	case ActionLink:
		if len(q.URL) > maxImportURLBytes || !strings.Contains(q.URL, "https://") {
			return "", apierr.New(apierr.KindInput, "请输入歌单分享链接")
		}
		body["source"] = 3
		body["task_type"] = 0
		body["url"] = q.URL
		return "/assetservice/import/v1/add_task", nil
	case ActionSubmitImage:
		if q.TaskSN == "" || len(q.TaskSN) > maxTaskSNBytes ||
			q.ImageBase64 == "" || len(q.ImageBase64) > maxImageBase64Bytes {
			return "", apierr.New(apierr.KindInput, "截图数据无效")
		}
		body["task_sn"] = q.TaskSN
		body["img_base64"] = q.ImageBase64
		return "/assetservice/import/v1/submit_img", nil
	case ActionScreenshot:
		if q.TaskSN == "" || len(q.TaskSN) > maxTaskSNBytes ||
			q.CloudListID == 0 || strings.TrimSpace(q.Title) == "" || len(q.Title) > maxResultTitleBytes {
			return "", apierr.New(apierr.KindInput, "请选择或创建目标歌单")
		}
		body["source"] = 3
		body["task_type"] = 1
		body["task_sn"] = q.TaskSN
		body["listid"] = q.CloudListID
		body["list_name"] = q.Title
		return "/assetservice/import/v1/add_task", nil
	case ActionStatus:
		if len(q.TaskIDs) == 0 || len(q.TaskIDs) > maxStatusTaskIDs || containsZero(q.TaskIDs) {
			return "", apierr.New(apierr.KindInput, "导入任务标识无效")
		}
		body["ids"] = q.TaskIDs
		return "/assetservice/import/v1/query_task_status", nil
	case ActionResult:
		if q.CloudListID == 0 || q.Page == 0 || q.PageSize < minResultPageSize || q.PageSize > maxResultPageSize {
			return "", apierr.New(apierr.KindInput, "导入明细分页无效")
		}
		body["listid"] = strconv.FormatUint(q.CloudListID, 10)
		body["page"] = q.Page
		body["pagesize"] = q.PageSize
		body["show_missed"] = 1
		return "/pubsongs/v1/query_task", nil
	case ActionCount:
		body["classify"] = 1
		return "/assetservice/import/v1/task_count", nil
	default:
		return "", apierr.New(apierr.KindInput, "未知导入动作")
	}
}

// convertAction 按 action 选择转换器。逐项显式判空，避免 typed-nil 陷阱。
func convertAction(raw []byte, q Query) (any, error) {
	switch q.Action {
	case ActionLink, ActionScreenshot:
		task, apiErr := convertCreated(raw)
		if apiErr != nil {
			return nil, apiErr
		}
		return task, nil
	case ActionSubmitImage:
		upload, apiErr := convertUpload(raw)
		if apiErr != nil {
			return nil, apiErr
		}
		return upload, nil
	case ActionStatus:
		tasks, apiErr := convertStatus(raw)
		if apiErr != nil {
			return nil, apiErr
		}
		return tasks, nil
	case ActionResult:
		result, apiErr := convertResult(raw, q.Page, q.PageSize)
		if apiErr != nil {
			return nil, apiErr
		}
		return result, nil
	case ActionCount:
		count, apiErr := convertCount(raw)
		if apiErr != nil {
			return nil, apiErr
		}
		return count, nil
	default:
		return nil, apierr.New(apierr.KindInput, "未知导入动作")
	}
}

func containsZero(ids []uint64) bool {
	for _, id := range ids {
		if id == 0 {
			return true
		}
	}
	return false
}
