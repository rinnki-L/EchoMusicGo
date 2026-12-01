# 04 · 跟进上游更新的机制

> 本文定义"上游改了，Go 版怎么知道要跟什么"的制度化流程。核心是三件事：
> **固化 baseline** → **增量检查** → **按最小对照面同步**。上游 `SOURCE.json` 机制是灵感来源。

---

## 1. 固化 baseline（已完成，见 `api/API_BASELINE.json`）

Go 版记录基准快照的精确坐标：

```json
{
  "upstream_repo": "https://github.com/hoowhoami/EchoMusicNext.git",
  "baseline_commit": "470c938694f85168c43f5e038469e4ef6b214e76",
  "baseline_version": "0.1.10",
  "sampled_at": "2026-11-29",
  "watch_files": {
    "crates/echo-api/src/lib.rs":            "<sha256>",
    "crates/echo-api/src/util/request.rs":   "<sha256>",
    "crates/echo-api/src/util/signature.rs": "<sha256>",
    "crates/echo-api/src/util/crypto.rs":    "<sha256>",
    "crates/echo-api/src/util/response.rs":  "<sha256>",
    "crates/echo-api/src/domain.rs":         "<sha256>",
    "crates/echo-api/src/module/mod.rs":     "<sha256>"
  },
  "counts_at_baseline": {
    "request_operations": 134,
    "module_rs_files": 136,
    "endpoint_modules": 135
  }
}
```

**注意**（依 2026-12-01 实测修正，原写「shallow clone（深度 1）…需 `git fetch --unshallow`」）：
本地 `../EchoMusicNext` 实测**已非 shallow clone**（`git rev-parse --is-shallow-repository`
返回 false），基线 `470c938` 与 `origin/main`（当前 `6635fda`）之间的历史对象均在本地，
无需补齐历史，直接只读比较即可：

```bash
cd /home/rinnki/项目/EchoMusicNext
git diff 470c938..origin/main -- <watch_files>   # 上游协议增量（只读）
```

---

## 2. 最小对照面（上游改了盯这些）

按"改动概率 × 影响面"排序，这是跟进更新时唯一需要盯的少数文件：

| 优先级 | 上游文件 | 盯什么 | 对应 Go 侧 |
| --- | --- | --- | --- |
| **P0** | `util/signature.rs`（64 行） | 5 个签名常量/函数 | `apiutil/signature.go` |
| **P0** | `util/request.rs` | `Origin` 枚举、Origin→host 表、默认 baseURL、签名/query 组装顺序 | `apiutil/request.go` |
| **P0** | `lib.rs` | `Request` 枚举（134 operation）总清单；FFI 预算 | `api/registry.go` + `api/contract.go` |
| **P1** | `module/*.rs`（135 个）+ `module/mod.rs` | 单端点 Query/wire/convert 变化；新增/删除端点 | `api/<op>/` 四件套 |
| **P1** | `tests/*.rs`（13 个） | 测试注释里的上游 JS 语义路标（如 `tests/protocol.rs:32,39,71`） | `api/<op>/*_test.go` 固定向量 |
| **P1** | `VERSION` + `CHANGELOG.md` | 版本节奏（约 11 版/26 天）；候选变更清单 | 本仓库 `VERSION` / CHANGELOG |
| **P2** | `util/crypto.rs`、`util/verification.rs` | 加解密/挑战校验 | `apiutil/crypto.go`、`verification.go` |
| **P2** | `docs/lyrics-ttml.md`、`docs/plugin-sdk.md` | 歌词 TTML profile、插件 SDK 1.0.0 协议 | 歌词/插件模块 |
| **P2** | `crates/*/SOURCE.json`、`docs/third-party-notices.md` | 上游来源 revision、逐文件 SHA-256 | `api/API_BASELINE.json`（照抄机制） |

**CHANGELOG 的局限**：它按 `### 新增/优化/修复` 三段，但没有"协议变更"标准标记，
只能当候选清单；协议真相必须看代码（上表 P0/P1 文件）。

---

## 3. 增量检查脚本（`tools/check-upstream.sh`）

用法：

```bash
bash tools/check-upstream.sh            # 用 baseline 的哈希对照当前上游快照
bash tools/check-upstream.sh --diff     # 输出 470c938..HEAD 的协议增量（历史对象已在本地）
```

行为：

1. 读 `api/API_BASELINE.json`；
2. 对每个 `watch_files` 计算当前 SHA-256，与记录比对；
3. 列出 `module/` 当前文件数与 baseline 的差异（新增/删除端点）；
4. `--diff` 模式额外输出 git diff 的文件列表（只列 `crates/echo-api/` 与 `docs/`）；
5. 退出码：0 = 无变化；1 = 有变化需人工评估；2 = 上游副本缺失/不可用。

**输出示例**：

```
[check-upstream] baseline 470c938 (0.1.10)
  CHANGED  util/signature.rs      (协议签名变更 → 同步 apiutil/signature.go)
  CHANGED  module/lyric.rs        (单端点 → 重建 api/lyric/)
  ADDED    module/new_endpoint.rs (新端点 → 新建 api/new_endpoint/ 四件套)
  module count: 135 → 137
[check-upstream] 1 changed, 1 added → 需人工评估
```

---

## 4. 同步流程（发现变化后）

```
1. 跑 check-upstream.sh --diff → 拿到变更文件清单
2. 分类：
   - 签名/Origin 变（P0 底座） → 改 apiutil/，跑全端点测试回归
   - 某端点 wire/convert 变（P1） → 只改 api/<op>/，跑该端点测试
   - 新增端点 → 按 02-endpoint-template.md 建四件套 + 注册
3. 更新 api/API_BASELINE.json 的 commit/哈希（单独一个 chore commit）
4. commit body 写清：上游 commit 范围、改了什么、验证了什么
5. 若上游新增端点影响 UI → 才动 ui/（正常情况下"90% 更新只落 api/"）
```

---

## 5. 防止自己漂移的护栏

- `api/registry_test.go`：注册表与端点目录一一对应，防"加了端点没注册/注册了没实现"。
- `api/<op>/convert_test.go`：每端点必须有解码测试，防"改了 wire 没测"。
- `tools/check-upstream.sh`：baseline 哈希漂移告警，防"上游变了不知道"。
- **`CHANGELOG.md` 里的协议相关条目**（少数几条，如插件 websocket、HLS）作为人工复核清单，
  不作为自动信号。

---

## 6. 已知限制与待办

- [x] 历史对象已在本地，可直接只读比较；2026-12-01 已用只读 `git log`/`git show` 核实
      `470c938..origin/main` 的两个 commit（`0efa311` 非协议、`6635fda` 协议字段变更）。
      （依 2026-12-01 `git rev-parse --is-shallow-repository` = false 实测修正，
      原写「上游 shallow clone 需 unshallow 才能做历史 diff（本次未做）」）
- [ ] `api/API_BASELINE.json` 的哈希由本次实测填入；后续每次跟进更新都要同步刷新。
- [x] `tools/check-upstream.sh` 已实现（哈希对照 + `--diff` 增量），baseline 无变化时退出 0。
- [x] `--diff` 无前置条件（历史对象已在本地），可直接跑；本轮已用只读方式核实增量，
      未改上游副本。（依 2026-12-01 实测修正，原写「unshallow 后跑一次真实增量（本次未做）」）
