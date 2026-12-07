# 13 · api/ 耦合审计与定向去重

> 背景：`api/` 一度被记为「129 子包 · 402 文件 · 27k 行，需要定向拆」。
> 本次先做审计（真耦合点在哪里、DTO/convert 重复到什么程度），再据此做
> **定向** 改动，而不是无差别拆包。审计口径以当前源码为准（`find`/`grep`/
> 脚本实测，2026-12-03）。

## 1. 盘点

| 项目 | 实测 |
| --- | --- |
| 端点子包 | 128（`api/*/`） |
| 生产文件（非 `_test.go`） | 402 |
| 测试文件 | 197（合计 599 个 `.go`） |
| 生产代码行数 | 27 606 |
| 最大的单个生产文件 | `api/search/search.go` 637 行；其后 `playlist_song.go` 500、`comment/dto.go` 506、`playback/playback.go` 423 |
| 每个端点的文件骨架 | `op.go`（Execute + init 注册）、`convert.go`（响应转换）、`wire.go`（查询/请求装配）、`dto.go`（稳定 DTO）、`*_test.go` |

结论：`api/` **在包粒度上已经拆得足够细**——一个 operation 一个包，包内
再按 op/convert/wire/dto 分文件。**没有需要继续切分的单体**（最大文件 637 行，
且是单一端点的内聚实现）。因此本轮的「拆」不是继续切包，而是处理**跨包
重复**与**登记耦合**。

## 2. 真耦合点（哪里真正把它们连在一起）

### 2.1 中央登记表（唯一的全局耦合）
- `api/contract.go`：当前已注册与保留的 `Operation` 常量集 + `Client` /
  `ExtendedClient` / `Handler` / `Entry` 契约类型。
- `api/registry.go`：进程级 `registry map[Operation]Entry`，`Register` /
  `Lookup` / `All`（`sync.RWMutex`）。
- **每个端点包**在自己的 `init()`（或包级 `register.go`）里调用
  `api.Register(api.Entry{...})`。实测 **113 个包** import `probe/api` 只为登记。
- 方向：`op 包 → probe/api`（单向）。`api` 核心（`contract.go`/`registry.go`）
  **不 import 任何 op 包**（`grep` 确认），无环。
- `api/registry_test.go` 通过空导入（`_ "probe/api/xxx"`）把全部 op 包链进来，
  机检 registration 完整、无重复、`Op==SnakeName`。这是**有意为之的耦合**：
  集中登记换掉上游「枚举 + match + 路由白名单」三处手工同步。

这是设计上的耦合，不去动它。

### 2.2 共享辅助包（有意提取的共享层）
这些不是「操作」，是多个端点共用的能力/类型，按 import 频次：

| 共享包 | 生产行数 | 被 import 次数 |
| --- | --- | --- |
| `api/cloudlist` | 178 | 24（playlist_* 与 user_cloud*） |
| `api/comment` | — | 14 |
| `api/commentwrite` | 267 | 12 |
| ~~`api/barrage`~~ | — | ~~12~~（2026-12-08 随 song_barrage* 删除） |
| `api/apivalidate` | 56 | 11 |
| `api/catalog` | 260 | 9 |
| ~~`api/discoverycards`~~ | 732 | ~~7~~（2026-12-08 随发现卡片+ai_recommend_song 删除） |
| `api/playlistsong` | 500 | 7 |
| `api/songfacts` | 37 | 6 |
| `api/recommend` | 330 | 4 |
| `api/userkit` | 34 | 4 |
| `api/rankcatalog` / `api/playlistcard` / `api/videocollect` | 65 / 34 / 102 | 各若干 |

### 2.3 兄弟 operation 之间的直接 import（同域，良性）
少数端点直接复用同域兄弟包的 DTO/转换，均为单向、同业务域：

- `user_update_avatar → user_update`
- ~~`user_preference_update → user_preference`~~（两者 2026-12-08 删除）
- `login_qq_qr_check → login_qq_qr_create`
- `user_grade_progress → user_grade_info`（上游本就共用 `module/user_grade_info.rs`）
- ~~`user_cloud_match → user_cloud_upload`~~（两者 2026-12-08 删除）
- `user_cloud → playlistsong`
- `sidedt → verify_user_info`（`sidedt` 复用 `verify_user_info` 的指纹构造）
- ~~`ai_recommend_song → discoverycards`~~（两者 2026-12-08 删除）
- `commentwrite → comment`

> 2026-12-08 死代码清理删除了上述横线项及 §2.2 的 `barrage`/`discoverycards`，
> 详见 `03-api-catalog.md` 文首清理说明。本节其余数字是 2026-12-03 的审计快照，
> 当前包数以 `bash scripts/ci-stats.sh` 为准。

这些是「同模块多 operation」的自然结果（对齐上游一个 `module/*.rs` 出多个
Request），**建议保留**，不强行拉平。

## 3. DTO / convert 重复（实测）

脚本按「顶层函数名 + 归一化函数体」比对 402 个生产文件，跨 ≥3 个包且**函数体
逐字相同**的重复如下：

| 函数名 | 副本数 | 函数体完全相同的副本 |
| --- | --- | --- |
| `asApiError` | 19 | 19（同一份） |
| `asAPIError` | 6 | 6（同一份） |
| `asTransportError` | 3 | 3（同一份） |
| `asDecodeError` | 4 | 4（同一份） |
| `strPtr` | 9 | 8 |
| `boolean` | 5 | 4 |
| `nowMilliseconds` / `multiplyChecked` / `contains` / `upperASCII` / `md5Hex` / `encodeValues` / `providerURL` | 各 3 | 全部相同 |
| `requireAccount` | 6 | 6 |

关键发现：**`asApiError` / `asAPIError` / `asTransportError` 三种拼写其实是
同一个函数**——「把任意 error 归一为 `*apierr.ApiError`，非 `*ApiError` 时回落
`apierr.New(KindTransport, "网络请求失败")`」，合计 **28 份逐字相同的拷贝**；
`asDecodeError`（4 份）是同一逻辑、仅回落改 `apierr.Decode()`。这是本轮唯一
**低风险、高收益**的去重点。

## 4. 本轮定向改动：错误归一 helper 收敛到 apierr

- 新增 `apierr.Coerce(err) *ApiError`（transport 回落）与
  `apierr.CoerceDecode(err) *ApiError`（decode 回落），函数体与该 helper 逐字一致。
- 删除 32 个端点包里的 `asApiError`/`asAPIError`/`asTransportError`/`asDecodeError`
  本地定义，全部调用点改为 `apierr.Coerce(...)` / `apierr.CoerceDecode(...)`。
- 行为不变（函数体逐字搬移），各包既有 `op_test.go`/`convert_test.go` 覆盖。

## 5. 未处理 / 建议后续（先记录，不本轮做）

指针/小工具重复（`strPtr`/`uint32Ptr`/`u64Ptr`/`boolean`/`contains`/`upperASCII`/
`md5Hex`/`nowMilliseconds`/`multiplyChecked`/`encodeValues`/`providerURL`/
`requireAccount`）**本轮不动**，原因：

1. 每条 1–3 行，抽成共享包等于给几十个协议包加一个新的 import 边，收益远小于
   import 图变复杂与「逐字移植」审计成本；
2. 这些 helper 语义相近但可能承载端点特有的语义（如 `requireAccount` 的报错
   文案、`strPtr` 的指针逃逸），统一前需逐个核对，属「顺手优化」范畴，按
   `AGENTS.md` 纪律不主动做；
3. 真正影响可维护性的是**端点包数量**，而它已按上游 `module` 一一对应，是
   「对齐上游」的产物，不该为了数字合并。

如未来确要收敛，建议走同一条路：先补一组「逐字相同」的机检测试把候选钉死，
再按 2–3 个一组小步搬移，不一次性扫。

## 6. 验证

- `gofmt -l api apierr` 空。
- `go build ./...` 通过。
- `go test ./api/... ./apierr/...` 全绿（含各端点 op/convert 单测与
  `api/registry_test.go` 的 registration 机检）。
