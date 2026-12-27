# 15 · 插件系统（声明式插件 + 受控子进程）

> 对应待办：32134733（插件运行时与生命周期）、4f99a509（插件管理页与 SDK 扩展点）。
> 本文是插件模型的长期契约，源码见 `plugin/`（运行时与清单）、`ui/plugin.go`（管理页与
> 扩展点渲染）、`plugin_wire.go`（顶层接线）、`examples/plugins/hello-world/`（示例）。

---

## 1. 先说结论：为什么不加载进程内 Go 插件

本仓库是纯 Go + MyGo（无 cgo、无 webview），要跨 Linux/Windows/macOS 分发。Go 官方
的进程内插件机制 `plugin.Open`（`-buildmode=plugin`）对第三方插件**不可行**：

1. **平台受限**：只在 Linux/macOS/FreeBSD 支持，Windows 完全不支持；无法跨平台分发。
2. **工具链强绑定**：插件必须用与宿主**完全相同**的 Go 版本、完全相同的依赖版本和
   编译参数构建，否则 `plugin.Open` 直接失败。第三方作者无法保证。
3. **不可卸载**：`plugin` 打开后无法关闭/重载，插件升级必须重启整个应用；也无法做到
   「停用即释放」。
4. **崩溃不隔离**：插件 panic、死循环、`os.Exit` 会直接带崩宿主进程，等于把整个应用
   的稳定性交给任意第三方代码。
5. **符号冲突**：多个插件依赖不同版本的同名包会互相污染全局符号。

**因此本仓库不伪造「进程内安全加载任意第三方 Go 插件」的能力。** 插件默认是**声明式
数据**（`plugin.json` 清单），由宿主解释渲染，天然没有代码执行面。若插件确需携带代码，
唯一受控通道是**子进程**运行（§5），且必须显式授予高风险权限。

---

## 2. 三种可见的「扩展」形态与本仓库取舍

| 形态 | 代码执行 | 能力 | 本仓库采用 |
| --- | --- | --- | --- |
| 声明式插件（manifest 数据） | 无 | 设置项 / 播放栏按钮 / 帮助页 / 内置动作 | ✅ 默认，完整实现 |
| 受限脚本（内嵌解释器） | 有（沙箱内） | 复杂逻辑 | ❌ 需引入解释器依赖，违背无 cgo/精简依赖，暂不做 |
| 进程内 Go 插件（`plugin.Open`） | 有（同进程） | 任意能力 | ❌ 见 §1，不可行 |
| 子进程插件（外部可执行文件） | 有（独立进程） | 任意能力（受权限约束） | ⚠️ 仅作受控通道，默认不鼓励 |

---

## 3. 清单（manifest）与校验

插件是一个目录，根目录含 `plugin.json`。字段见 `plugin/manifest.go`：

```jsonc
{
  "schema": 1,                 // 必须等于 plugin.SchemaVersion
  "id": "com.example.hello",   // 1–64 位小写字母/数字/._-，以字母数字开头
  "name": "示例插件",
  "version": "1.0.0",          // 必填，形如 1.2.3
  "author": "作者",             // 可选
  "description": "说明",        // 可选
  "homepage": "https://...",    // 可选，http(s)
  "permissions": ["read:library", "process.execute"],
  "settings":  [ { "id": "show_tip", "label": "显示提示", "description": "…", "default": true } ],
  "playbar":   [ { "id": "open", "label": "插件示例", "action": "open_plugins" } ],
  "pages":     [ { "id": "about", "title": "关于", "sections": [ { "heading": "…", "body": "…" } ] } ],
  "actions":   [ { "id": "run", "label": "运行", "kind": "command",
                   "command": { "path": "run.sh", "args": [], "timeout_ms": 3000 } } ]
}
```

校验（`Manifest.Validate`，纯函数、聚合返回 `ValidationErrors`）覆盖：schema 版本、
id 形态、版本号、各列表项上限（≤64）与字符串长度、权限必须已知且不重复、动作
kind ∈ {builtin, command}、builtin 必须在白名单、command 路径必须是插件目录内的
相对路径（拒绝绝对路径、盘符、`..` 穿越、反斜杠）、超时区间 [100, 60000] ms、
播放栏/设置/页面的 id 唯一性、播放栏 action 必须引用已声明动作或内置动作。

**内置动作白名单**（不携代码，由宿主解释）：`open_plugins`（打开插件管理页）、`none`。

---

## 4. 生命周期与权限模型

`plugin.Manager` 管理一个根目录（默认 `<配置目录>/plugins/`），状态持久化到
`<root>/state.json`（原子写；含每个插件的 enabled / 已授权权限 / 设置值）。**清单以各
子目录的 `plugin.json` 为准**，改清单重开即生效。

- **安装** `InstallDir(srcDir)`：读源目录 `plugin.json` → 校验 → 复制到 `<root>/<id>`。
  复制时**跳过符号链接**（防越界读/写）、限制总大小（10 MiB）/单文件（5 MiB）/文件数
  （512）。安装后默认**停用、未授权**。
- **卸载** `Uninstall(id)`：校验目录确在 root 内后 `RemoveAll`。
- **启停** `SetEnabled(id, bool)`：**启用前要求全部声明权限已授权**，否则返回
  `*AuthRequiredError`（列出缺失项），驱动 UI 打开授权区。
- **授权** `SetPermissions(id, granted)`：只接受清单声明过的权限；撤销后若不再满足
  启用条件则**自动停用**（避免半授权运行）。
- **设置** `SetSetting(id, key, value)`：只接受清单声明过的设置项。

**权限（`plugin/permission.go`，稳定字符串契约）**：

| 权限 | 含义 | 风险 |
| --- | --- | --- |
| `read:library` | 读本机歌单/曲目/历史 | 低 |
| `write:library` | 改本机/云端歌单、收藏等 | 中 |
| `playback` | 控制播放 | 低 |
| `network` | 发起网络请求 | 中 |
| `settings` | 读写应用设置 | 低 |
| `filesystem` | 读写插件目录以外文件 | 高 |
| `process.execute` | 运行插件自带可执行文件 | 高 |

`Entry.Active()`（= 已启用且全部权限已授权）是「插件扩展点与动作是否生效」的唯一判据。

---

## 5. 风险隔离：受控子进程（唯一代码通道）

`plugin/runtime.go` 的 `Runner` 以子进程运行 `command` 动作：

- **进程边界**隔离内存，插件代码看不到宿主堆；
- **不经 shell**：`exec.CommandContext(exe, args...)` 直接传 argv，无 shell 注入；
- **工作目录**限定为插件目录，命令路径必须在其内（`isSubdir` 二次校验）；
- **超时强杀整个进程组**（Unix 下 `Setpgid` + 负 pid `SIGKILL`），防止 `sh→sleep`
  之类 fork 出孤儿导致 Wait 卡死；
- **输出截断**（默认 64 KiB）；
- **环境变量白名单**（PATH/HOME/LANG/TMPDIR/XDG_RUNTIME_DIR… + `ECHO_PLUGIN=1`），
  不透传宿主全部环境，避免泄漏凭证。

`Manager.RunAction` 运行前要求：插件 `Active()`、动作 `kind==command`、已授予
`process.execute`。**builtin 动作不经此通道**（由 UI 解释）。

> 注意：子进程隔离不等于安全沙箱。它把「插件崩溃/越权写宿主内存」的风险降到底线，
> 但子进程仍以当前用户身份运行，可访问该用户能访问的文件。因此 `process.execute`
> 与 `filesystem` 都标为**高风险**，授权 UI 会显式提示；是否放行由用户决定。

---

## 6. 扩展点（页面 / 设置 / 播放栏）

`plugin/extension.go` 只聚合 `Active()` 插件的扩展点：

- **设置**：每个活动插件贡献一组布尔开关，渲染到「设置 → 插件」分组，值经
  `SetSetting` 持久化（`ui.pluginSettingsSection`）。
- **播放栏**：每个活动插件可贡献小组件按钮（上限展示 3 个），点击执行其 action；
  **无插件声明时整块不渲染，默认界面零变化**（`ui/playerbar.go`）。
- **页面**：插件的帮助页是声明式文本区块（`pages`），在插件卡片里点击「查看帮助」
  打开，不执行任何脚本（`ui.pluginPageView`）。

管理页本身（`ui.plugin.go` 的 `pluginsPage`）是插件系统的「页面」，三态齐备：
loading（骨架）/ empty（说明 + 安装引导）/ error（简要原因 + 重试）/ unavailable
（未接线）。插件卡片展示名称/版本/作者/状态、启停开关、展开后的权限授权（逐项开关 +
「授权全部」）、扩展点摘要、帮助入口、命令动作运行、卸载（二次确认）。

---

## 7. 安装 / 开发目录 / 在线源

- **开发目录**：`<配置目录>/plugins/`（管理页顶部显示其路径）。作者把含 `plugin.json`
  的文件夹放进去或从管理页「从目录安装」选择即可。
- **安装**：管理页「从目录安装」→ 系统目录选择框（`mygo.Dialog` Directory 模式）→
  `InstallDir`。
- **在线插件源**：本阶段**不做网络源**（会引入信任与供应链风险，且需签名校验/HTTPS
  拉取/版本解析）。预留方向见 §9。当前不伪造「在线安装」。

---

## 8. 已实现 / 未实现（诚实清单）

**已实现（离线可测）**：清单 schema 与校验、本地安装/卸载/启停、权限声明与逐项授权、
设置项持久化、三类声明式扩展点聚合、受控子进程运行 + 超时/输出/环境隔离、管理页三态
与授权 UI、示例插件、上述全部单测。

**未实现 / 待真机**：在线插件源（签名与供应链）、进程内原生 UI 插件、跨平台子进程行为
（Windows 下无进程组强杀，仅 kill 直接进程）、管理页在真窗口的交互手验（Wayland 目录
选择框、安装大目录的进度反馈）。

---

## 9. 后续方向

1. **在线源**：`plugin.json` 附作者签名（如 Ed25519），下载后先验签再 `InstallDir`；
   只允许 HTTPS；维护可撤销列表。
2. **子进程协议**：定义 stdin/stdout 的 JSON 请求-响应契约（当前只捕获输出，不交互），
   做成「受限逻辑插件」，仍受 `process.execute` 约束。
3. **能力网关**：把 `read:library` 等权限真正接到宿主能力的受限代理上（当前权限是
   「授权闸门 + 声明」，声明式插件不触达数据；子进程插件暂不直连资料库 API）。

> 本节是方向，不是承诺。落地前先对齐「决策规则」：观察 → 记录 → 三次晋升 → 机器固化。
