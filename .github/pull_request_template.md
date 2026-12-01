# 变更说明

<!-- 这个 PR 做了什么、为什么。关联 Issue / 批次（如 B2 / C / D）时请注明。 -->

## 类型

- [ ] feat（新功能 / 端点 / 模块）
- [ ] fix（缺陷修复）
- [ ] refactor / perf（重构 / 性能）
- [ ] docs（文档）
- [ ] ci / build（构建与流水线）

## 验证（提交前自查；CI 会再跑一遍）

- [ ] `go build ./...` 与 `go build -tags e2e ./...`
- [ ] `go test -race ./...`
- [ ] `go vet ./...`
- [ ] `gofmt -w .`（CI 要求 `gofmt -l .` 无输出）
- [ ] `go tool mygo vet .`（改动 `ui/` 或窗口生命周期时必跑）
- [ ] `staticcheck ./...`（CI：SA* + U1000 死代码门禁）

## UI 变更审核（改动 `ui/` 时必填）

请对照 [`docs/architecture/10-ui-review-checklist.md`](docs/architecture/10-ui-review-checklist.md) 自查：

- [ ] 三态齐全：加载中 / 空 / 错误 / 未接入（依赖为 nil 时不 panic）
- [ ] 请求代号（generation）防迟到覆盖；后台请求经 `update` 回主线程
- [ ] 交互有帧测试覆盖（点击 / 输入 / 二次确认等）
- [ ] 真窗口手验并记录：平台、显示器 DPI、窗口尺寸、操作步骤
- [ ] 视觉对照上游 QML（间距 / 字号 / 圆角 / 配色 / hover 态），差异已在说明中列出
- [ ] 未把凭证 / URL / token 写进界面提示或日志

## 未验证 / 待验

<!-- 如实列出：真机、线上接口、需要登录态/真实设备的项。不要冒充已验证。 -->

## 备注

<!-- 依赖变更需单独说明；AI 协作请署名。 -->
