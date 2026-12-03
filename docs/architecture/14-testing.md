# 14 · 测试分层、覆盖率与安全/性能断言

> 本文是测试与覆盖率门禁的长期规范。机器项由 CI `verify` 执行；本地只需 `gofmt -w .` 与真机手验（`09-manual-checklist.md`）。
>
> **数字口径**：测试文件数、测试函数数、包数、operation 数只认 `bash scripts/ci-stats.sh`，不在本文抄快照。

## 1. 包分层与测试期望

| 层 | 包 | 期望 |
| --- | --- | --- |
| 协议/解析/加密/存储 | `apiutil`、`apierr`、`domain`、`domain/jsonutil`、`store`、`api/*` 共享 helper 与端点包 | 每端点至少 `convert_test.go` / `op_test.go`；协议常量用固定向量钉住；解码覆盖 null/数字字符串/溢出/可选字段 |
| 业务编排 | `services`、`player` | 用 fake client / 合成 PCM 测编排分支、回退链、取消与资源释放；不碰真实网络 |
| UI / 装配 | `ui`、根包 `probe`、`internal/*` | 帧测试覆盖三态/点击/输入/二次确认；装配层只测纯函数与可注入部分，不追求高覆盖率 |

## 2. 按包覆盖率门禁

- 阈值文件：`scripts/coverage-thresholds.txt`（每个有测试的包一行：`包路径 阈值`）。
- 校验脚本：`scripts/coverage-gate.sh <go test 输出>`；CI 在 `go test -race` 后直接解析同一次输出，不重复跑测试。
- 分层余量（由实测推导，留小幅余量）：
  - 协议/解析/加密/存储层：实测 − 2pp
  - 业务层：实测 − 3pp
  - UI / 装配层：实测 − 8pp
- 共享核心层的基线 → 补强契约测试后实测：`apiutil` 35.9% → 77.2%，`domain/jsonutil` 28.8% → 78.9%，`store` 67.3% → 73.8%，`domain` 68.9% → 70.5%，`apierr` 84.2%，`ui` 75.7%。因此阈值表中核心共享层为 68.5–82.2，**高于 `ui` 的 67.7**；薄端点 wrapper（如 `comment_*_send`）主要是注册 + 一行转发，按各自实测 − 2pp，不为数字堆测试。
- 新增有测试的包必须登记；未登记直接失败。无测试文件的包不产生 coverage 行，按 §3 豁免。
- 调整阈值用 `scripts/coverage-gate.sh --suggest <输出>` 打印建议值，**人工确认后**再写入阈值文件；不要手写一个“看起来合理”的数。
- 总覆盖率另有 68.8% 的兜底门禁（只防整体倒退）。`ui` 覆盖丢失会让总量跌破门禁，风险见 §5。

## 3. 无测试文件的包：逐个结论

2026-12-03 盘点时全仓有 7 个包没有 `_test.go`。处理结论：

| 包 | 结论 | 理由 / 防的回归 |
| --- | --- | --- |
| `api/comment_album_send` | 补契约测试 | 薄 wrapper 容易误用 music 的 resource code 或 reply 路由；断言 album code、`commentsv3/add`、childrenid/name |
| `api/comment_floor_send` | 补契约测试 | 楼层回复容易走成主评论；断言 `commentsv2/reply`、tid/pid、music code |
| `api/comment_playlist_send` | 补契约测试 | 断言 playlist code 与歌单资源解析，避免混用 album/music |
| `api/mv_collect` | 补契约测试 | 收藏/取消收藏共用 `videocollect`，容易把 `/v1/collect` 与 `/v1/cancel_collect` 写反；断言路径与 User-Agent |
| `api/mv_collect_del` | 补契约测试 | 同上，断言 cancel 路径与 UnCare UA |
| `api/user_video_collect` | 补契约测试 | convert 有真实映射（video_id 回退、provider 覆盖艺人、`{size}` 封面、清晰度、关联歌曲）；补成功/20017/业务失败/分页校验/请求装配 |
| `tools/livecheck` | **书面豁免** | 这是对真实酷狗账号/网络的手工探测工具（设备注册、登录态、真实签名、线上响应形态），没有确定性离线断言；用假响应测试只会重复 api 层单测，无法证明 live 链路。正确性由 `go run ./tools/livecheck -smoke/-full/-write` 在登录态下人工验收，结论写进 commit/验收记录 |

## 4. 关键路径 benchmark 与内存断言

基准用于观察趋势，内存断言用于拦“突然多分配数倍”的回归。阈值先实测再固定，留约 1.5–3.5 倍余量；只锁行为级上界，不断言具体实现。

| 路径 | benchmark（本机 2026-12-03） | 内存断言 | 防的回归 |
| --- | --- | --- | --- |
| Android 签名 | `BenchmarkSignatureAndroid` 1304 ns/op、144 B/op、3 allocs | `TestSignatureAllocationsBounded`：≤8 allocs、≤512 B | 每次签名构建大字符串/复制 body |
| JSON 解码 | `BenchmarkDecodePage` 40.2 µs/op、7306 B/op、184 allocs | `TestDecodePageAllocationsBounded`：≤256 allocs、≤16 KiB | 解码前深拷贝/反复反射建表 |
| KRC 歌词 | `BenchmarkDecodeKRC` 252.6 µs/op、113539 B/op、927 allocs | `TestDecodeKRCLargePayloadMemoryBounded`：2000 行 ≤8 MiB | 保留整份原始字节/每行重复解压 |
| 封面取色 | `BenchmarkDominantColorOf` 715.9 µs/op、16384 B/op、4096 allocs | `TestDominantColorAllocationsBounded`：≤5000 allocs、≤64 KiB | 从固定 64×64 网格退化成逐像素 |
| SQLite 批量写 | `BenchmarkUpsertSongs200` 11.7 ms/op、188208 B/op、4210 allocs | `TestLibraryBulkUpsertMemoryBounded`：500 首 ≤8 MiB | 单事务退化成逐条开事务 |

CI 的 benchmark 冒烟只编译并运行这些基准（`-benchtime=200ms`），结果写 step summary，不设回归阈值；真正的回归由上面的内存断言拦。

## 5. 耗时基线与已知风险

- 改动前同机基线（2026-12-03，非 `-race`）：`go test -count=1 -cover ./...` 约 **125s**（`ui` 占大部分）。
- 改动后同机实测：**102s**（暖缓存，`ui` 仍占大部分），未超过基线；新增测试都是毫秒级，benchmark 不在普通 `go test` 中运行。若新增测试明显抬高耗时应拆分/去掉无意义用例。
- **已知风险**：`ui` 包 `TestDeckBookmarkClicksDoNotJump` 单跑约 54s；2026-12-03 本机 `go test -race ./ui` 实测 **599s**（测试二进制 589.5s），距 Go 默认 10m 上限不到 11s，CI 已把该步 `-timeout` 放宽到 15m 防偶发超时。本轮**未改 `ui` 测试逻辑**，修复慢测试是后续独立任务。若 `ui` 覆盖丢失，总覆盖率会跌破 68.8% 兜底门禁；CI 记录每包耗时，便于定位慢包。

## 6. 安全测试覆盖

| 主题 | 测试 | 防的回归 |
| --- | --- | --- |
| 错误文本不含凭证 | `apierr.TestErrorTextNeverCarriesCredentials`、`TestCoerceSanitizesForeignErrors` | 把底层 URL/签名 query/token 拼进错误 |
| 日志/诊断脱敏 | `internal/diag.TestLoggerWritesStructuredJSONL`、`TestRedactCoversCredentials` | 日志/诊断包导出 token、URL、授权头 |
| 凭证文件权限 | `store.TestCredentialsArePrivate`、`services.TestAuthCredentialsFileIsPrivate` | 凭证被写成 0644 或世界可读 |
| 目录权限 | `store.TestOpenCreatesDirWith0700` | 配置目录被放宽到 0755 |
| 路径穿越/文件名 | `store.TestNameValidation`、`TestDatasetNamesRejectTraversalVariants`、`internal/diag.TestSafeTarget` | `../`、反斜杠、绝对路径、NUL 把文件写出目录 |
| 输入边界 | `api/apivalidate.TestHash32`、`TestDecimalID`、`TestDecimalIDRejectsNonASCIIDigits`、`TestPageExactBoundaries`、各端点 `op_test.go` 的校验分支 | 非 ASCII 数字、0 页、越界 page_size、非法 hash 被放过 |

## 7. 写新测试的纪律

每条新测试必须能说明“防的是什么回归”。禁止：

- 断言实现细节（私有字段布局、具体调用次数之外的无意义计数）；
- 只覆盖 getter/trivial 分支；
- 重复已有断言（除非新增了不同输入类别，如 unicode/边界值）；
- 为凑覆盖率写“调用一下不 panic”的测试。

发现某个包覆盖率低但确实没有可测行为，优先写进 §3 的豁免表，而不是造测试。
