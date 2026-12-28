# 15 · 插件系统（声明式插件 + 受控子进程）

> 对应待办：32134733（插件运行时与生命周期）、4f99a509（插件管理页与 SDK 扩展点）、
> W4 插件生态（依赖图 / 安装事务 / 插件数据 / 声明式边界）、W6 插件自绘 SDK
> Phase 1（声明式渲染，见 §6.1）。
> 本文是插件模型的长期契约，源码见 `plugin/`（清单 `manifest.go`/`version.go`、依赖
> `dependency.go`、安装事务 `install.go`、数据 `storage.go`、运行时与权限、渲染
> schema `render.go`）、`ui/plugin.go` 与 `ui/plugin_render.go`（管理页与声明式
> 渲染器）、`plugin_wire.go`（顶层接线）、`examples/plugins/hello-world/`（示例）。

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
| 声明式插件（manifest 数据） | 无 | 设置项 / 播放栏按钮 / 帮助页 / 声明式渲染页 / 内置动作 | ✅ 默认，完整实现（渲染为 Phase 1 原语） |
| 受限脚本（内嵌解释器） | 有（沙箱内） | 复杂逻辑 | ❌ 需引入解释器依赖，违背无 cgo/精简依赖，暂不做 |
| 进程内 Go 插件（`plugin.Open`） | 有（同进程） | 任意能力 | ❌ 见 §1，不可行 |
| 子进程插件（外部可执行文件） | 有（独立进程） | 任意能力（受权限约束） | ⚠️ 仅作受控通道，默认不鼓励 |

### 2.1 能力边界：声明式渲染 Phase 1，不是 QML/JS 自绘 SDK

上游 EchoMusicNext 的插件是 QML/JS 运行时，插件可以声明 `windows`、`component`、
`graphics.*` 能力并在宿主窗口里自绘。本仓库**不提供等价能力**，这是有意的边界，不是
漏做：

- 本机是 MyGo 原生 UI（无 QML、无 webview、无 JS 引擎）。插件没有可以注入的渲染树；
- 进程内 Go 插件不可行（§1）；受控子进程只能读写自己的 stdin/stdout 与数据目录，
  无法直接触碰宿主窗口或 MyGo 的 `ui` 绘制 API；
- 要实现「任意自绘」只能新增一套场景图/绘制 DSL + 解释器 + 资源与输入事件协议，
  这是一块全新的、需要单独威胁建模的攻击面（任意坐标绘制、资源耗尽、事件欺骗），
  远超当前插件系统的边界，风险高，不做；
- 本仓库提供的是更窄的**声明式渲染 Phase 1**（`render.pages`，见 §6.1）：插件用
  受严格校验的 JSON 组件树描述页面，宿主用 MyGo 原生控件逐项绘制。组件只有
  `Stack` / `Row` / `Text` / `Image` / `Rect` / `Button` / `Scroll`，没有脚本、
  事件系统、网络资源或任意坐标绘制；
- 清单里出现 `windows` / `qml` / `component` / `graphics.*` 等未知字段仍会被
  `DisallowUnknownFields` 直接拒绝，避免作者误以为写了就能生效。

**Phase 1 明确不是**：QML/JS SDK、内嵌解释器、point-mesh/shader 绘制、任意
插件自绘。后续阶段若要引入 JS 运行时或 GPU 场景图，必须单独立项、单独威胁建模，
不能把本节的声明式原语偷换成通用 UI 运行时。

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
  "capabilities": ["settings", "playbar", "pages", "render", "actions", "process"],
  "platforms": ["linux", "windows", "macos"],
  "dependencies":          { "com.example.base": ">=1.0.0 <2.0.0" },
  "optionalDependencies":  { "com.example.extra": ">=0.5.0" },
  "conflicts":             { "com.example.old": "<0.9.0" },
  "loadAfter":             ["com.example.base"],
  "loadBefore":            ["com.example.extra"],
  "settings":  [ { "id": "show_tip", "label": "显示提示", "description": "…", "default": true } ],
  "playbar":   [ { "id": "open", "label": "插件示例", "action": "open_plugins" } ],
  "pages":     [ { "id": "about", "title": "关于", "sections": [ { "heading": "…", "body": "…" } ] } ],
  "render": {
    "pages": [{
      "id": "dashboard", "title": "示例面板", "subtitle": "声明式渲染 Phase 1",
      "root": {
        "type": "stack", "gap": 8, "padding": 12, "background": "surface", "radius": 10,
        "children": [
          { "type": "text", "text": "Hello", "fontSize": 16, "fontWeight": "semibold" },
          { "type": "rect", "width": 320, "height": 2, "color": "border" },
          { "type": "button", "label": "运行", "action": "run", "variant": "primary" }
        ]
      }
    }]
  },
  "actions":   [ { "id": "run", "label": "运行", "kind": "command",
                   "command": { "path": "run.sh", "args": [], "timeout_ms": 3000 } } ]
}
```

校验（`Manifest.Validate`，纯函数、聚合返回 `ValidationErrors`）覆盖：schema 版本、
id 形态、版本号、各列表项上限（≤64）与字符串长度、权限必须已知且不重复、动作
kind ∈ {builtin, command}、builtin 必须在白名单、command 路径必须是插件目录内的
相对路径（拒绝绝对路径、盘符、`..` 穿越、反斜杠）、超时区间 [100, 60000] ms、
播放栏/设置/页面的 id 唯一性、播放栏 action 必须引用已声明动作或内置动作。

W4 新增字段：

- **`dependencies` / `optionalDependencies` / `conflicts`**：键是插件 id，值是版本
  约束（空格分隔比较式，如 `>=1.0.0 <2.0.0`；只支持 `>`/`>=`/`<`/`<=`/`=`，不支持
  `^`/`~`/`||`，未知语法 fail closed）。同一个 id 不能同时出现在互斥的依赖/冲突表里；
- **`loadAfter` / `loadBefore`**：只影响启用顺序，不授予能力；目标 id 必须合法、
  不重复、不能指向自身，也不能同时前后矛盾；
- **`capabilities`**：只能是宿主实际支持的能力
  （`settings` / `playbar` / `pages` / `render` / `actions` / `process` / `storage`）。
  声明 `process` 必须同时声明 `process.execute` 权限；声明 `storage` 必须同时声明
  `storage` 权限；未知能力直接拒绝；
- **`platforms`**：只能是 `windows` / `macos` / `linux`，空表示全平台。安装时若当前
  系统不在列表内直接拒绝；
- 清单严格解码：未知字段（包括上游 QML 的 `windows` / `qml` / `graphics`）直接报错，
  不再被 `encoding/json` 静默忽略；`render` 是 W6 Phase 1 明确支持的字段，但其内部
  组件与属性同样逐层白名单校验（见 §6.1）。

**内置动作白名单**（不携代码，由宿主解释）：`open_plugins`（打开插件管理页）、
`open_settings`（打开设置页）、`none`（无操作）。

---

## 4. 生命周期与权限模型

`plugin.Manager` 管理一个根目录（默认 `<配置目录>/plugins/`），状态持久化到
`<root>/state.json`（原子写；含每个插件的 enabled / 已授权权限 / 设置值）。**清单以各
子目录的 `plugin.json` 为准**，改清单重开即生效。重载/更新时授权集合按当前清单重建：
清单删掉的权限旧授权立即失效，`RunAction`/`Data` 只认当前清单声明且已授予的权限，
避免插件更新删掉 `process.execute`/`storage` 后旧授权仍可用。

- **安装** `InstallDir(srcDir)`：读源目录 `plugin.json` → 校验平台/依赖预检 →
  复制到 `<root>/.install-<id>-*` 暂存 → 计算源/副本内容摘要并严格重读副本清单 →
  **同文件系统 `os.Rename` 原子发布**到 `<root>/<id>`。任一步失败只清暂存，不会留下
  半装目录；`OpenManager` 启动时清理崩溃遗留的 `.install-*`，并处理更新事务的
  `.update-*` 旧目录备份（目标目录缺失则恢复，已发布则删除）。复制时**跳过符号链接**
  （防越界读/写）、限制总大小（10 MiB）/单文件（5 MiB）/文件数（512）。安装后默认
  **停用、未授权**。
- **依赖预检（安装）**：必需依赖必须已安装且版本匹配，不能与已安装插件冲突或形成
  **必需依赖环**；可选依赖缺失放行。错误返回 `*DependencyError`，明确列出缺哪个插件、
  要求什么版本、和谁冲突。
- **卸载** `Uninstall(id)`：若仍有已启用插件依赖它，返回 `*DependentsError` 并列出
  依赖者；否则校验目录确在 root 内后 `RemoveAll`，同时清理 `.data/<id>/`。
- **启停** `SetEnabled(id, bool)`：**启用前要求平台兼容**（`platforms` 不含当前
  系统时返回明确错误）且**全部声明权限已授权**，否则返回 `*AuthRequiredError`（列出
  缺失项），驱动 UI 打开授权区；随后做依赖图解析，缺依赖/版本不符/冲突/循环返回
  `*DependencyError`。停用被其他已启用插件依赖的插件会被 `*DependentsError` 拒绝。
- **授权** `SetPermissions(id, granted)`：只接受清单声明过的权限；撤销后若不再满足
  启用条件则**自动停用**（避免半授权运行），依赖它的插件也会随依赖图失效自动停用。
- **设置** `SetSetting(id, key, value)`：只接受清单声明过的设置项。
- **启用顺序**：`ActiveEntries()` 按依赖图拓扑序返回（`loadAfter`/`loadBefore` 参与
  排序），设置分组/播放栏组件/帮助页都按这个顺序聚合，结果稳定可复现。

**权限（`plugin/permission.go`，稳定字符串契约）**：

| 权限 | 含义 | 风险 |
| --- | --- | --- |
| `read:library` | 读本机歌单/曲目/历史 | 低 |
| `write:library` | 改本机/云端歌单、收藏等 | 中 |
| `playback` | 控制播放 | 低 |
| `network` | 发起网络请求 | 中 |
| `settings` | 读写应用设置 | 低 |
| `filesystem` | 读写插件目录以外文件 | 高 |
| `storage` | 读写插件自己的私有数据目录 | 低 |
| `process.execute` | 运行插件自带可执行文件 | 高 |

`Entry.Active()`（= 已启用、平台兼容且全部权限已授权）是「插件扩展点与动作是否
生效」的唯一判据；`ActiveEntries()` 还会排除依赖图报错的插件。

### 4.1 插件私有数据 API（W4）

每个插件有独立存储：`<root>/.data/<id>/values.json`，与插件代码目录分离，升级/重装
代码不会碰数据，卸载时整体删除。`Manager.Data(id)` 的权限门控：插件必须 **已启用**
且 **已授权 `storage`**（否则 `*PermissionRequiredError` / `ErrPluginInactive`）。

`plugin.DataStore` 暴露受控 KV：

- `Get(key) (json.RawMessage, bool, error)` / `Set(key, any)` / `SetRaw(key, json.RawMessage)`
  / `Delete(key)` / `Keys()` / `Clear()`；
- 键 1–128 位字母/数字/`.`/`_`/`-`；单值 ≤64 KiB、全部值 ≤1 MiB、最多 512 键；
- 写入走临时文件 + 原子 rename，文件 0600、目录 0700；
- 损坏的 `values.json` 报错，不静默清空（用户数据优先）；读取/校验失败不会把空
  缓存标记为已加载，后续 `Get` 仍报错、`Set` 拒绝覆盖原文件；
- 授予 `storage` 的 `command` 动作子进程会拿到 `ECHO_PLUGIN_DATA=<数据目录>`，
  仍受环境变量白名单约束。

数据 API 不暴露宿主资料库或其他插件的数据；跨插件隔离由目录与 id 校验保证。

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

## 6. 扩展点（页面 / 渲染页 / 设置 / 播放栏）

`plugin/extension.go` 只聚合 `Active()` 插件的扩展点：

- **设置**：每个活动插件贡献一组布尔开关，渲染到「设置 → 插件」分组，值经
  `SetSetting` 持久化（`ui.pluginSettingsSection`）。
- **播放栏**：每个活动插件可贡献小组件按钮（上限展示 3 个），点击执行其 action；
  **无插件声明时整块不渲染，默认界面零变化**（`ui/playerbar.go`）。
- **页面**：插件的帮助页是声明式文本区块（`pages`），在插件卡片里点击「查看帮助」
  打开，不执行任何脚本（`ui.pluginPageView`）。
- **渲染页面**：活动插件可在 `render.pages` 声明自定义页面，按启用拓扑序进入
  侧栏主导航与 `Ctrl+K` 命令面板，也可从插件卡片「打开页面」进入；停用/卸载后
  条目自动消失（`ui/plugin_render.go`、`ui/sidebar_nav.go`）。

管理页本身（`ui/plugin.go` 的 `pluginsPage`）是插件系统的「页面」，三态齐备：
loading（骨架）/ empty（说明 + 安装引导）/ error（简要原因 + 重试）/ unavailable
（未接线）。插件卡片展示名称/版本/作者/状态、启停开关、展开后的权限授权（逐项开关 +
「授权全部」）、扩展点摘要、帮助入口、命令动作运行、卸载（二次确认）。

### 6.1 声明式渲染页面（`render.pages`，W6 Phase 1）

这是「宿主定义的受限原语」的实现，不是 QML/JS SDK（见 §2.1）。插件只描述数据，
宿主用 MyGo 的 `ui.Column` / `ui.Row` / `ui.Text` / `ui.Image` / `ui.Box` /
`ui.ButtonBase` / `ui.Scroll` 绘制。页面本身由宿主套上标准页头与滚动容器。

**页面**：最多 16 个；`id` 必须匹配插件 id 形态且唯一；`title` 非空；可选
`subtitle`；`root` 是一棵渲染树。

**组件与允许字段**（JSON 键大小写敏感，未知键直接报错）：

| 组件 `type` | 允许字段 | 语义 / 约束 |
| --- | --- | --- |
| `stack` | `children` `gap` `padding` `width` `height` `background` `radius` `borderColor` `borderWidth` | 纵向排列 |
| `row` | 同 `stack` | 横向排列 |
| `scroll` | 同 `stack` + `direction` | `direction` ∈ {`vertical`, `horizontal`}，默认纵向；建议给 `height` |
| `text` | `text` `fontSize` `fontWeight` `color` `wrap` `align` `width` | `text` 必填 ≤2000 字符；`fontSize` 8–48；`fontWeight` ∈ {regular, medium, semibold, bold}；`align` ∈ {left, center, right}；`wrap` 默认 true |
| `image` | `src` `width` `height` `fit` `radius` | `src` 必须是插件目录内的相对路径；宽高必填 1–4096；`fit` ∈ {cover, contain, fill} |
| `rect` | `width` `height` `color` `radius` `borderColor` `borderWidth` | 宽高必填 1–4096；`color` 必填 |
| `button` | `label` `action` `variant` `width` | `label` 必填 ≤100 字符；`action` 必须是清单 `actions` 里的 id 或内置动作；`variant` ∈ {primary, secondary, danger}；`width` 0–512 |

**通用数值边界**：`gap` / `padding` 0–64；`radius` 0–256；`borderWidth` 0–8；
`width` / `height` 0–4096（0 表示自适应，`rect`/`image` 必须显式给正数）。树深
≤12 层、单页 ≤256 个节点、每个容器 ≤32 个子节点、单页图片节点 ≤16。超出任一限制
即拒绝清单。

**颜色**：只接受主题 token（`text` / `muted` / `accent` / `accentText` / `surface` /
`surfaceHover` / `border` / `danger` / `background` / `transparent`）或
`#RGB` / `#RGBA` / `#RRGGBB` / `#RRGGBBAA` 十六进制。不接受颜色名、`rgb()`、
`url()` 等任意 CSS。

**图片是唯一受控资源**：`src` 只能是插件目录内的相对路径，反斜杠、盘符、绝对路径、
`..` 穿越一律拒绝；扩展名限 png/jpg/jpeg/gif/webp/bmp。`Manager.ResolveAsset`
解析时还要 `EvalSymlinks` 确认仍在插件目录内、拒绝越界的符号链接与非普通文件、限制
5 MiB；渲染器解码前再检查文件 ≤8 MiB、单边 ≤2048、总像素 ≤4M，解码缩到 ≤768。
没有网络 URL，没有 `file://`，没有宿主任意资源。

**动作**：`button.action` 引用清单 `actions[].id` 或内置动作名。`command` 动作走
§5 的受控子进程（要求插件活动且已授予 `process.execute`）；`builtin` 由 UI 解释
（`open_plugins` / `open_settings` / `none`），不执行插件代码。按钮没有其他事件
（悬停/输入/拖拽/定时器都不存在）。

**安全立场**：渲染器对已校验值再做一次范围收敛；未知组件/字段/颜色/路径在解析
清单时拒绝，不静默忽略；单页大小与嵌套深度有上限，防止恶意清单拖垮布局。这个
攻击面仍然只是「画静态控件 + 点击触发已有动作」，没有脚本或任意绘制。

---

## 7. 安装 / 开发目录 / 在线源

- **开发目录**：`<配置目录>/plugins/`（管理页顶部显示其路径）。作者把含 `plugin.json`
  的文件夹放进去或从管理页「从目录安装」选择即可。
- **安装**：管理页「从目录安装」→ 系统目录选择框（`mygo.Dialog` Directory 模式）→
  `InstallDir`。
- **在线插件源 / 插件市场**：客户端接入 EchoMusicNext 官方公开索引
  `https://raw.githubusercontent.com/hoowhoami/EchoMusicNextPlugins/main/echo-plugins.json`
  与公开热度统计
  `https://echomusic-plugin-marketplace.hoowhoami.dpdns.org/v1/plugins/stats`。
  市场页只把含本应用 `plugin.json`（schema 1）的条目列为可安装；EchoMusicNext 的
  QML/JS `.echomod` 插件如实标「不兼容」，不伪造运行能力。安装/更新走本仓库既有
  暂存校验 + 原子发布事务（更新保留启停/授权/设置），包下载用 GitHub codeload
  tar.gz 子目录提取；无网络时界面显示可重试错误，不内置离线假目录。市场服务端
  不自建，也不把第三方插件目录当作本应用能力背书。

---

## 8. 已实现 / 未实现（诚实清单）

**已实现（离线可测）**：清单 schema 与校验（含依赖/能力/平台/版本约束）、依赖图解析
与启用拓扑排序（缺失/循环/冲突检测，可选依赖放行）、本地安装事务（暂存校验 + 原子
发布 + 失败回滚）、本地安装/卸载/启停、权限声明与逐项授权、设置项持久化、每插件私有
KV 数据存储（权限门控 + 子进程数据目录）、四类声明式扩展点聚合、受控子进程运行 +
超时/输出/环境隔离、管理页三态与授权 UI、示例插件、官方市场目录/热度浏览与兼容条目
安装/更新、**声明式渲染 Phase 1**（`render.pages` schema、七种受限原语、宿主 MyGo
渲染器、侧栏/命令面板导航、受控图片解析、按钮动作触发、越界/恶意输入拒绝）、上述
全部单测。

**未实现 / 待真机**：QML/JS 自绘 SDK（JS 运行时、point-mesh/shader 均未做，见
§2.1 与 §9）、在线插件公式签名与撤销列表（市场仅读取公开索引/统计，不信任未校验包）、
进程内原生 UI 插件、跨平台子进程行为（Windows 下无进程组强杀，仅 kill 直接进程）、
声明式渲染页在真窗口的视觉/交互手验（图片缩放、横向滚动、侧栏窄窗折叠）、管理页在
真窗口的交互手验（Wayland 目录选择框、安装大目录的进度反馈、依赖启用顺序、数据目录
权限）。

---

## 9. 后续方向

1. **声明式渲染 Phase 2**（未实现，需单独立项）：在 Phase 1 原语之外增加列表/表格
   等数据绑定、条件显隐与更细的布局，仍坚持「宿主枚举原语 + 清单逐项校验」，
   不引入脚本或任意绘制。
2. **JS 运行时 / point-mesh / shader**（未实现，明确不是 Phase 1）：若要做，需要
   引入可沙箱化的 JS 引擎、资源配额、事件与绘制协议，并单独做威胁建模与真机验证；
   当前仓库没有这些能力，不应在文档或界面里宣称支持。
3. **在线源 / 市场**：当前已接官方公开索引（只读）与公开热度统计；后续若要支持作者
   签名/撤销列表，需要服务端与包格式一起升级——下载后先验签再安装，只允许 HTTPS。
   市场服务端不由本仓库自建。
4. **子进程协议**：定义 stdin/stdout 的 JSON 请求-响应契约（当前只捕获输出，不交互），
   做成「受限逻辑插件」，仍受 `process.execute` 约束。
5. **能力网关**：把 `read:library` 等权限真正接到宿主能力的受限代理上（当前权限是
   「授权闸门 + 声明」，声明式插件不触达数据；子进程插件暂不直连资料库 API）。

> 本节是方向，不是承诺。落地前先对齐「决策规则」：观察 → 记录 → 三次晋升 → 机器固化。
