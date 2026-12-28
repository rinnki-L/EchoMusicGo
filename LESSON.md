# LESSON.md — echo-music-go 踩坑账本

> 随仓库走（入库，新机器 clone 即得）。只记**会再犯、犯了会痛**的具体坑；每条 ≤4 行：现象 / 为什么 / 怎么断。
> 条目末尾的 ✕ 是复发计数：**同一处错满 ✕✕✕ 就搬进 `AGENTS.md` 硬约束**，这里标「已晋升」。
> 不收：交付流水、commit 号、"某某已交付"、进度快照——那些 git 记得更准。
>
> **这份账本自己会改**：干活时发现某条已被修复或写错了，直接改——标 `~~已失效~~（日期：原因）` 或删除；踩到新坑就按格式补一条。改前先核对源码，只碰相关条目，改完在条目里留一行依据（见 `AGENTS.md`「这两份文档自己会改」）。
>
> **两种条目格式**：前面「现象 / 为什么 / 怎么断」记具体坑；第八节「决策记录（ADR）」用「背景 / Considered Options / Consequences」记已拍板的取舍——**决策一旦写进去就是结论，不要重开辩论**；要改须带新证据并注明取代了哪条。

---

## 一、解码与契约（jsonutil / domain）

### 反射填指针字段漏 .Addr()，uint64 → *uint64 当场 panic　复发：✕
**现象**：`domain` 的 TestSongSummaryDecode panic；多条并行线同时报告 `go test ./...` 不绿，各自以为是别人文件的问题。
**为什么**：`domain/jsonutil/decode.go:51` 给指针字段赋值时取了值而非地址；`reflect.Value.Set` 收到非地址值直接 panic。
**怎么断**：填指针字段走 `v.Addr()`；`api/search`、`api/playback` 曾各自写本地 `decodeFrom` 绕过（见下条），根因修复后应统一回 `jsonutil.Decode`。
（2026-11-29 依 `fe4b585` commit body 与 `decode.go:51` 修正记录；M0 已修）

### 用 map 值类型去取 Key 会 panic　复发：✕
**现象**：`assignMap` 解码时 panic，与指针字段那条独立。
**为什么**：取 map 的 key 类型应用 `dv.Type().Key()`，误用了值类型。
**怎么断**：map 解码取 key 类型固定用 `Type().Key()`；配一条 map 字段的表驱动测试。
（依 `fe4b585` commit body）

### 可选字段坏值吞成 nil，与数值越界混为一谈　复发：✕
**现象**：坏值静默变 nil，但真正越界的数也被吞，上游要求越界必须报错。
**为什么**：`strict=false` 的宽容逻辑盖住了所有错误，没区分「可选字段解析失败」与「数值溢出」。
**怎么断**：新增 `overflowError`，溢出走硬错误不被吞；可选字段坏值才落 nil。Text/Unsigned 支持原生整数类型，Float 检查 `ParseFloat` 错误（`'abc'` 不再当 0）。
（依 `fe4b585` commit body）

### strict 只约束当前节点，容器元素另算　复发：✕
**现象**：顶层放宽后，列表元素里的坏字段也被静默吞掉，与上游 `Vec` 语义不符。
**为什么**：`strict` 是节点级参数，不是全局开关；子节点的宽容性由其种类决定。
**怎么断**：顶层 `FromValue` 传 `strict=false`；结构体指针字段宽容（对应 `response::optional`），slice/map 元素严格（对应 `list/Vec`）。Envelope 类走自带严格校验，用 `decodeEnvelope` 标记接口避免与 DTO 的 `UnmarshalJSON` 递归。
（依 `fe4b585` commit body）

### 列表元素里的指针字段不能升级成严格（真机踩到）　复发：✕
**现象**：`ai_recommend_song` 真机 30 条一页时报 `decode`，10 条一页却正常；坏项是 `audio_info.filesize_dolby_448: ""`（上游 `optional` → None）。
**为什么**：`jsonutil.assignStruct` 在严格容器（列表元素）里把所有字段都升级成 strict，把"可选数值拿到空串"从 None 变成整条失败；上游 `from_value` 对 Vec 元素仍逐字段走 `deserialize_with`。
**怎么断**：只有指针字段永远宽容（Option/optional），其余字段在列表元素里保持严格；纯十进制整数超出 64 位范围按 overflow 硬失败，不能被 optional 吞掉。`domain/jsonutil/decode_test.go` 守这两条。
（2026-11-30 真机 livecheck 发现，依上游 `response.rs` optional 与 `response_properties` overflow 语义）

### wire 键与 DTO 键不同名时解码拿到空值　复发：✕
**现象**：`Page` 解码后分页字段为空——上游 wire 用 `pagesize`，Go DTO 用 `page_size`。
**为什么**：数组成员名按 DTO 直觉写，没对齐上游实际键名。
**怎么断**：解码兼容 wire 键与 DTO 键两套；新增 DTO 时逐个字段对照上游 `wire` 结构，不按直觉拼写。
（依 `fe4b585` commit body）

### M0 修完后，绕开 bug 的 `decodeFrom` 还留在各线　复发：✕
**现象**：`api/search/decode.go`、`api/playback/decode.go` 各有一份 `decodeFrom`，手动复用 `jsonutil.Parse/Unsigned/...` 再修正指针赋值；根因 `decode.go:51` 已在 `fe4b585` 修复，临时的 workaround 没删。
**为什么**：当时为"不触碰别人目录"的并行纪律，各线自行绕过；M0 修复后没人回头收口。
**怎么断**：清理时确认 `jsonutil.Decode` 已能正确处理指针字段，再逐步移除 `decodeFrom` 改回统一入口；别让两套解码路径长期并存。
（2026-11-30 实测 `grep decodeFrom` 仍有 13 处，源码佐证）

---

## 二、签名与请求装配（apiutil）

### Handler 直接 `return Execute(...)` 会把 typed-nil 变成非 nil error　复发：✕
**现象**：`Execute` 返回 `(*DTO, *apierr.ApiError)`，`api.Handler` 签名是 `(any, error)`；成功时第二个返回值是 typed-nil 指针，装进 `error` 接口后 `err != nil` 成立，注册表调用方把成功当成失败。
**为什么**：Go 的接口非 nil 只看动态类型；`(*apierr.ApiError)(nil)` 赋给 `error` 不是 nil。
**怎么断**：Handler 里显式接住再转：`dto, apiErr := Execute(...); if apiErr != nil { return nil, apiErr }; return dto, nil`。`api/registry_test.go` 的 `TestHandlerReturnsNilErrorOnSuccess` 用 user_playlist 当金丝雀。
（2026-11-30 S4b 发现，修复 playlist_detail / user_playlist / playlist_track_all / playlist_track_all_new / get_verify_info / user_verify）

### loopback 代理通过 ≠ 连上真实 Kugou 服务　复发：✕
**现象**：`apiutil` 的 18 个 origin→host、签名/验证全绿，但从未连过真实服务。
**为什么**：测试走本地回环代理，线上真实响应形态未实测。
**怎么断**：commit body 明确"未连真实 Kugou 服务，线上响应形态未经实测"；真实联调必须带登录态/签名，不冒充通过。
（依 `7ec16cf` commit body；2026-11-30 起 `tools/livecheck` 可带登录态跑 9 条关键链路，真网结论才算数）

### register_dev 会 `status=1` 却不给 DFID（风控），别当解码 bug 乱改　复发：✕
**现象**：真网上 `/risk/v3/r_register_dev` 返回 `{"status":1,"error_code":0,"data":[]}`，`device_registration_unassigned`；同一 GUID 稍后重试又能拿到 DFID。
**为什么**：风控按 IP/频率决定是否分配设备身份，上游 `register_dev.rs:1-2` 已明说"acknowledgement can omit the assigned identity even on status=1"。
**怎么断**：保持 unassigned 是失败语义（不伪造 DFID），调用方用临时身份（DFID `-`）继续并稍后重试；不要因此怀疑签名/加密——能解出明文信封就说明传输链路是对的。
（2026-11-30 livecheck 实测：首次 unassigned，重试同一 GUID 得到 DFID）

---

## 三、协议移植（api/search / api/playback）

### tracker_key 里的 hash 必须先转小写　复发：✕
**现象**：用原样 hash 算 `tracker_key`，结果对不上上游固定向量。
**为什么**：上游 `song_url_auth.rs:135-163` 明确要求小写化再拼盐。
**怎么断**：hash 先 `strings.ToLower` 再拼；用固定向量 `8f19054f7ee833dcf695433c4c6815c9` 钉住。
（依 `00-SHARED-CONTRACT.md` §4 与 `f0efe29` commit body）

### 业务成功判定与错误码不可自行预判　复发：✕
**现象**：匿名态 `user_verify` 返回 `business/35002`，展示层容易说成版权问题；上游只把 `35005` 单列 authentication。
**为什么**：端点层只给 `business`，没做错误码→语义的收敛映射。
**怎么断**：映射收敛在 `api/playback`：匿名 business → authentication，已登录保持 business（文案"该曲目暂不可播（错误码 N）"）；原始 code 留在异常里，UI 不裸暴露 code。
（依 mimao LESSON §十一的可迁移纪律 + 本项目 `f0efe29` 的 35002/35005 分支）

### 错误文本只给简要原因，签名/auth/URL 不进错误　复发：✕
**现象**：失败时把 msg/auth/URL 拼进错误文本，可能泄露凭证。
**为什么**：上游 `error.rs:39` 明确 `ApiError` 与日志不得含 URL/签名 query/token。
**怎么断**：`ApiError` 只带 kind/code/诊断；错误文本用固定模板，配一条"错误文本不含 msg/auth/URL/token"的断言。
（依 `00-SHARED-CONTRACT.md` §0 与 `f0efe29` commit body）

### 云歌单曲目端点对「收藏」歌单返回 count=0，别当成解码 bug　复发：✕
**现象**：`/v4/get_list_all_file_v3` 传收藏歌单（`kind=collected`）的 `listid`，返回 `count:0, list_ver:0, info:null`；同一账号的自建歌单（`kind=owned`）能拿到完整曲目。
**为什么**：服务端对该端点只放行自建歌单的曲目读取；收藏歌单要走公开/其它链路。
**怎么断**：冒烟与测试选 `owned` 歌单当样本（`tools/livecheck` 的 `playlistScore` 已按此排序）；收藏歌单 0 曲目不是 Go 解码错误，禁止据此改 convert。
（2026-11-30 livecheck 实测：listid=11 收藏 → count=0；listid=2 自建 → 213 首并成功解码）

---

## 四、播放器（MyGo audio）

### `audio.OpenStream` 要 `io.ReadSeeker`，`http.Response.Body` 不可 Seek　复发：✕
**现象**：想把带酷狗 header 的网络流直接喂给 MyGo 播放器，类型不匹配。
**为什么**：`audio/audio.go:225` 签名是 `io.ReadSeeker`，而 `http.Response.Body` 只有 Read。
**怎么断**：S1 起用 `player/stream.go` 的 Range 分块 `io.ReadSeeker`（256 KiB 块、LRU、Seek 到中间不从头下）；服务端不支持 Range/长度未知才退回全量 `bytes.NewReader`。两模式对 `Player.Open` 透明。
（依 2026-11-30 S1 实现与 `player/stream.go:1-24`，原写"第一刀选 C 全量下载"）

### `Player.Open` 的 ctx 贯穿整个读取期，调用方不能 `defer cancel()`　复发：✕
**现象**：照旧习惯 `ctx, cancel := context.WithTimeout(...); defer cancel(); p.Open(ctx, src)`，播到一半音源被取消。
**为什么**：流式模式下解码器持续从 `rangeReader` 读，`rangeReader` 用这个 ctx 发分块请求；取消即中止播放。
**怎么断**：播放用的 ctx 只随"切歌/关闭"取消（`player.Close` 会自己取消续播 ctx）；UI 用 `context.Background()` 或长生命周期 ctx，短超时只用于取址/加载。
（2026-11-30 S1 行为变化）

### 本地 httptest 假音源通过 ≠ 酷狗真流通过　复发：✕
**现象**：`player` 全绿（header 带达、回退、取消、播放控制），但真流没验过。
**为什么**：真流需登录态与真实签名，且多为 mp3/flac（需额外解码依赖）。
**怎么断**：commit body 写清"不能证明什么"；出声必须在登录态下真机复测，不拿假音源结果冒充。
（依 `d171a46` commit body）

### 换代时旧 player 必须 Close，否则泄漏　复发：✕
**现象**：切歌后旧播放器实例仍持有资源。
**为什么**：`Player` 持有 `mygoaudio.Player`，切歌时若只换 source 不 Close 旧的，实例泄漏。
**怎么断**：`Open` 内切歌先 `Close` 旧 player；配"切歌 Close 旧 player"的测试。

### MyGo 的拖窗判定要求「指针下第一个交互元素只负责拖动」　复发：✕
**现象**：给迷你播放器整块加 `DragWindow()`，又给标题/封面挂 `OnClick`，结果拖不动窗口。
**为什么**：`ui/input.go:642` 只在 `flagDragWindow` 且**不含其它交互标志**的元素上启动拖动；挂了 OnClick 就是 `flagClickable`，拖动被让给点击。
**怎么断**：拖动区里只放纯文本/空容器，可点元素（按钮、链接）单独放在拖动区外或作为独立子元素；回主界面这类动作给一个显式按钮，不要挂在标题上。
（2026-11-30 手验，依 MyGo v0.10.0 `ui/input.go:544-660`）

### 透明窗口的视图根节点必须自己设 Transparent　复发：✕
**现象**：窗口设了 `Transparent: true`，桌面歌词仍是一整块深色矩形。
**为什么**：`WindowOptions.Transparent` 只清窗口自身背景；`ui` 的根节点默认画主题 `Background`，视图会把窗口重新填实。
**怎么断**：透明窗口的视图首行 `c.Root().Background(ui.Transparent)`。
（2026-11-30 手验，依 MyGo v0.10.0 `window.go:655` 与 `ui/context.go:367`）

### Wayland 下 `AlwaysOnTop` 会被忽略，只有 overlay 层能置顶　复发：✕
**现象**：桌面歌词设了 `AlwaysOnTop: true`，一切换窗口就被盖住。
**为什么**：Wayland 不允许应用自己压窗口；MyGo 只有 `AlwaysOnTop && SkipTaskbar && Frameless` 的窗口才走 gtk-layer-shell 的 overlay 层（`internal/linux/layer.go:96-112`），且依赖本机装了 `libgtk-layer-shell.so.0`。
**怎么断**：桌面歌词/迷你窗同时给 `AlwaysOnTop + SkipTaskbar + Frameless`；启动时检测该库，缺了就提示用户装 `gtk-layer-shell`，不要声称"已置顶"。
（2026-11-30 手验，本机 CachyOS/Wayland 缺该库）
（依 `d171a46` commit body）

### Wayland layer 窗口不接受程序化 resize，「重置尺寸」要落盘后重建　复发：✕
**现象**：设置页把歌词窗重置写回 900×160，偏好已是 900×160，但窗口实际尺寸不动；`SetSize` / `SetBounds` 从主窗线程、浮窗视图帧调用都不落定，只有指针拖动缩放时合成器才认。
**为什么**：`AlwaysOnTop + SkipTaskbar + Frameless` 让窗口走 gtk-layer-shell 的 overlay surface，尺寸由合成器 configure 掌控；`internal/linux/layer.go` 的 `setLayerBounds` 只把请求交给 `gtkWindowResize`，没有指针拖拽上下文时不保证生效。
**怎么断**：重置窗口尺寸 = 先落盘目标宽高，再销毁并用新偏好**重建**浮窗（`d.lyricWin=nil` 后走创建路径），不要在 layer 窗上硬顶程序化 resize。重建后窗口 ID 会变，属正常。
（2026-12-07 手验，依 `0382376`；截图 `/tmp/opencode/verify/shots/locked-final.png`）

### 锁定后解锁靠「常驻 44×44 小锁窗」自身接收指针，不再只留浮窗外入口　复发：✕
**现象**：~~锁定后浮窗内任何点击都收不到，想"点浮窗里的解锁按钮"永远点不到。~~（旧设计与旧结论已被新设计推翻）
**为什么**：锁定走 `SetIgnoreMouseEvents(true)`，是**整扇窗**退出命中，不是只让歌词区穿透；再靠 Wayland 的 `SetInputRegion` 圈小区域也不可靠（区域看似对、点击仍整窗穿透）。旧版「锁定后只留浮窗之外入口、非 Wayland 才建 32×32 把手」已被新设计取代。
**怎么断**：锁定后锁窗**常驻**（不再计时销毁）：44×44 独立小窗画在锁定按钮原位、窗口本身**不穿透**、能收到真实 enter/leave；视图不悬停时图标透明度 0（不画东西），由它自己的 `Hovered()` 驱动 140ms 淡入/淡出，点它解锁。歌词窗其余整窗穿透，只有这 44×44 一块始终接收指针；浮窗内不要再画解锁控件。
（2026-12-07 手验，依 `9a8dda7`（改常驻 + `Hovered()`，删除全局指针轮询）/ `0382376`；旧「穿透入口在窗外」证据见同批 `/tmp/opencode/clicktest.log`）

### Wayland 下 `Screen.CursorScreenPoint()` 不可靠，悬停别靠全局指针　复发：✕
**现象**：按全局指针位置判断「鼠标是否悬停在小锁上」，锁定后鼠标移到原位也不再显现、只能去托盘解锁；或位置判定总是偏。
**为什么**：Wayland 一般不给应用全局指针坐标，`Screen.CursorScreenPoint()` 无窗口时返回 0,0、有窗口也有偏差，做不了可靠悬停命中；`SetInputRegion` 在这类 layer 窗上也实测不可靠。
**怎么断**：悬停判定用「常驻且**不穿透**的小窗自身 `Hovered()`」——窗口接收真实 enter/leave，视图按 `Hovered()` 改透明度；不轮询全局指针，也别指望 `SetInputRegion` 圈小区域（`9a8dda7` 已删 `desktopLyricGlobalPointer` 轮询）。
（2026-12-07 手验，依 `9a8dda7`）

### 桌面歌词透明度必须由液态玻璃滑杆派生，写死 alpha 会让滑杆失效　复发：✕
**现象**：拖设置页「液态玻璃透明度」滑杆，桌面歌词五种背景的底色/描边纹丝不动。
**为什么**：`desktopLyricLookOf` 曾把每种样式胶囊底的 alpha 写死（浅色 `0.94`、深色 `0.80`），根本没读 `glassOpacity`，滑杆改的值到不了浮窗。
**怎么断**：所有样式透明度都经 `desktopLyricGlassAlpha(s.glassOpacity, floor)` 派生（`floor` 是该样式可读性下限，0=实色、100=最透）；新增样式/颜色一律走它，不写死 alpha。
（2026-12-07 手验，依 `06aaa88`；旧值 `ui.RGBA(250,250,252,0.94)` 与 `ui.RGBA(16,16,20,0.80)` 见其 diff）

### 桌面歌词的 chrome 不能放进拖动区　复发：✕
**现象**：工具条或缩放命中区若作为歌词拖动区的子元素，指针落在它们上面就拖不动窗口；它们若盖满拖区，则整窗都拖不动。
**为什么**：MyGo 只在「指针下第一个可交互元素只负责拖动」时启动 `DragWindow`（见上一条拖窗判定）。工具条按钮是 clickable，8/16px 缩放命中区是 draggable+cursor，都会抢在歌词拖动区前面。
**怎么断**：歌词区整块 `DragWindow()` 且只放纯文本；工具条与四边四角命中区做成绝对定位的**兄弟 chrome**，位于拖动区之上、按 hover/锁定状态显隐；锁定后两者一起撤掉。
（2026-12-07 手验，依 `307ed7c` / `9ebfba9` / `0382376`）

### 日志 `bound no keys to X` 不等于全局快捷键坏了，先查 Portal/桌面分配　复发：✕
**现象**：全局快捷键注册调用没报错，但日志出现 `mygo: global shortcuts: the desktop bound no keys to Ctrl+Shift+…`，设置页显示冲突/未绑定，按虚拟键盘也没反应。
**为什么**：KDE Wayland 走 xdg-desktop-portal 的 GlobalShortcuts；Portal 或桌面策略可能不分配按键，调用本身成功、回传的 keys 为空，MyGo 把它写成「桌面未绑定」。这是平台限制，不是映射表或注册代码坏了。
**怎么断**：判断是否真的可用，用虚拟键盘**实际按一次**，不要只看注册成功；看到 `bound no keys` 就按 Portal 未分配处理，不追 Wayland 专有 workaround。锁定桌面歌词等操作有托盘菜单/设置页兜底，Windows/macOS/X11 另在真机验证（代码路径不依赖 Wayland 专有特性）。
（2026-12-07 本机 KDE Wayland 观察；依 `0382376` 的托盘/设置页兜底）

---

## 五、UI 与状态机（ui）

### `ui.Slider` 没有 `Dragging()`，别拿它判断「松手」　复发：✕
**现象**：拖进度条时声音卡在拖动点、发刺；音量每次拖动都写一遍偏好。
**为什么**：MyGo 的 `Slider` 走 value input，不是 `Draggable()` 元素；`Element.Dragging()` 要求 `dragRec`（只有 `Draggable()` 才建），对普通 `Slider` 恒为 `false`，而拖动时 `Changed()` 每帧都为真。`if changed || dragging` + `if seeking && !dragging` 的写法等于每帧 seek。
**怎么断**：用 `HandleInput` 跟踪 `InputPointerDown/Up`（滑杆取到按下后，Move/Up 会一直送回它，指针移出窗口坐标也算），按住期间只改显示不 seek，松手才 seek 一次；`InputPointerUp.Canceled` 不提交落点。共用 `scrubState`（`ui/scrub.go`），别再写回 `Dragging()` 的判法。
（2026-12-04 探针测试证实 `Dragging()` 恒 false；依 MyGo v0.11.1 `ui/dragdrop.go:92`、`ui/base.go:182`）

### 歌词自动跟随会吞掉用户滚动，要按「用户动手」暂停　复发：✕
**现象**：歌词页滚不动，一滚就被拽回当前播放行。
**为什么**：跟随逻辑每帧把 `ScrollState.Y` 推向当前行，且带动画时每 16ms 重建，用户滚轮/拖动改的 Y 立刻被覆盖。
**怎么断**：每帧比较 `ScrollState.Y` 与上一帧自己写回的位置，不一致即用户动手 → 暂停跟随数秒（`npLyricFollowHold`）；新歌词载入、点某句跳转时解除暂停。不要只看输入事件，滚轮与惯性不会走 HandleInput。
（2026-12-04 单测 `TestLyricsScrollStaysWhereUserPutIt`）

### NewWindow 返回时窗口已显示，切换逻辑别再判 IsVisible 立刻隐藏　复发：✕
**现象**：托盘第一次点「迷你播放器」什么都不出现，第二次才出现。
**为什么**：`mygo.NewWindow` 创建即显示；随后的 `if w.IsVisible() { w.Hide() }` 把刚建的窗口藏了。
**怎么断**：切换函数里记录"本次是否刚创建"，创建分支直接返回，只有已存在的窗口才走显示/隐藏翻转。
（2026-11-30 手验，依 MyGo v0.10.0 `window.go` 的 `NewWindow` 行为）

### 关主窗留托盘不能靠「销毁后重建」，要拦 OnClose　复发：✕
**现象**：`main.go` 只在 `WhenReady` 建一次主窗并 `mainWin.Store`；主窗一旦被销毁，`showMain` 里 `w.IsDestroyed()` 成立就静默空转。迷你窗/歌词窗都是顶层窗（全仓无 `Parent`），主窗关掉后 `len(Windows()) != 0`，进程不退，用户被困在迷你窗里。
**为什么**：MyGo 的关闭按钮走 `Window.OnClose` → 不拦就 `destroy()`（`window.go:924-936`）；`mainWin` 是快照指针，销毁后无法复原。且 `App.lastWindowClosed` 在**没有** `OnWindowAllClosed` 监听器时直接 `a.Quit()`（`app.go:343-352`），所以「只剩迷你窗」和「最后一个窗口关了」两种情况都会误退出/误留。
**怎么断**：`OnClose` 里按设置 `PreventDefault()+Hide()`；必须注册 `OnWindowAllClosed` 接管「窗口数归零」（有监听器才不自动退）；退出前先置 `quitting` 标记解除拦截，`OnWillQuit` 里再停播放器/销毁托盘（`OnBeforeQuit` 只置标记，否则退出被取消时音乐已被停掉）。`closepolicy.go` 的 `decideClose`/`effectiveCloseToTray` 把决策做成纯函数并单测；没有托盘时偏好必须降级为「关闭即退出」。
（2026-11-30 依 `mygo@v0.10.0/app.go:343-352`、`window.go:924-936` 与 main.go 原实现）

### 用空 slice 推断"加载完成"，空结果与未加载混淆　复发：✕**现象**：搜索无结果时界面分不清"还没搜 / 搜索中 / 加载完为空 / 出错"。
**为什么**：`nil`/空 slice 没有区分能力。
**怎么断**：显式五态 `idle/loading/loaded/empty/error`（`ui/ui.go:33-40`），不靠空 slice；空态文案含原因+下一步，不写"暂无数据"。
（依 `fb53d15` commit body 与 `ui/ui.go`）

### 后台回调直接改 UI 状态不安全　复发：✕
**现象**：搜索/播放的后台 goroutine 回调里更新界面状态，真窗口可能出问题。
**为什么**：MyGo 的 UI 状态需在 UI 线程改。
**怎么断**：`update` 钩子由接线层传 `win.Update`，后台回调走它。
**补充（2026-12-08）**：`NewShell` 没拿到 `Update` 时**不再**退回 `func(fn func()){ fn() }`（那等于让后台 goroutine 在测试线程建帧时改状态，`-race ./ui` 一次报 21 处），改为与 `win.Update` 同构的「入队 + 下一帧开头执行」（`ui/update_gate.go`，`Shell.updateGate`）。四个视图入口都 `defer s.updateGate.frame()()`。所以 386 个 `newTestShell` 站点都不用各自加 channel；仍显式传 `Update: func(fn func()){ fn() }` 的只剩 build-tag/manual 文件。
**补充（2026-12-01）**：Tester 里**不要**用默认的直接执行回调去测「后台加载」——goroutine 会在 `Tester.Frame()` 布局途中改 `ListState`，表现为 `ui.(*node).layoutList` 的空指针 panic（没有 race 报告，容易被误判成列表 bug）。这类测试必须注入 `Update: func(fn func()) { ch <- fn }`，由测试线程逐个取出执行，与真实窗口的 `win.Update` 同构。
（依 `fb53d15` commit body 与 `ui/ui.go`；2026-12-01 依 `ui/album_artist_test.go` 的 `updates` 收集器补充）

### 依赖注入用接口，便于 Tester 注入假实现　复发：✕
**现象**：UI 直接依赖 `*player.Player`，测试要碰真实播放器。
**为什么**：具体类型无法替换为假实现。
**怎么断**：定义本地 `MusicPlayer` 接口，`*player.Player` 满足；search/resolve/player 全由构造函数注入，`go test ./ui/` 不碰网络与真实播放器。
（依 `fb53d15` commit body）

### 不在 List 里的元素用 `RowClicked()` 永远不触发　复发：✕
**现象**：搜索页热搜/历史/联想词用 `ui.Text(...).RowClicked()`，Tester 点击无反应，点击后既没写输入也没发起搜索。
**为什么**：`RowClicked` 只在 `List`/`Table` 的 row 上下文里有效（`mygo@v0.10.0/ui/rowclick.go:41`：`e.c.row == nil` 直接返回 false）；普通元素上它永远为 false，且没有编译期提示。
**怎么断**：列表外的可点元素一律用 `OnClick(fn)`；只有 `ui.List`/`ui.Table` 的 row 内才用 `RowClicked()`。新增可点区块时用 Tester 点一次验证。
（2026-12-01 搜索页三区块手测踩到，依 `ui/rowclick.go:41-45`）
**复发（2026-12-01）**：发现页「每日推荐」行也是同一种写法（区块在 `ui.Scroll` 里，没有 `ui.List`），点行不播。新歌区块一开始照抄这个写法，测试当场点不动。`OnClick` 要挂在行容器上、文本保持纯展示；`pages.go` 的每日推荐与新歌都已改。

### Tester 测试里后台回调直接执行会和帧构建抢状态　复发：✕
**现象**：`Update: func(fn func()) { fn() }` 时 `go test -race ./ui/` 报 data race：后台 goroutine 在 `applySearch` 写 `s.searchState`，同时帧构建在读。
**为什么**：真实窗口的 `win.Update` 会把回调排到 UI 线程；测试里直接执行等于在后台 goroutine 上改状态，与测试线程的 `tt.Frame()` 并发。
**怎么断**：Tester 测试用 `Update: q.update` 把回调投进 channel，由测试线程 `q.wait(t, n)` 取出来执行；断言前后都从测试线程跑。别图省事写 `fn()`。
（2026-12-01 搜索页测试踩到，`go test -race ./ui/` 实测）

### KDE Wayland 上「隐藏标题栏 + HideWindowButtons」会和 KWin 标题栏重复　复发：✕
**现象**：`TitleBarStyle: TitleBarHiddenInset` + `HideWindowButtons: true` 在 KDE Wayland 起窗后，KWin 自己的服务端标题栏仍在，自绘标题栏成了第二条。
**为什么**：KWin 是「偏好服务端装饰」的合成器（`gdk_wayland_display_prefers_ssd` 为真），MyGo 对非 `Frameless` 窗口不会调 `announceCSD`，`HideWindowButtons` 只藏 GTK 的按钮、藏不掉 KWin 的装饰层（`internal/linux/window.go:302/1125-1155`）。
**怎么断**：Linux 用 `Frameless: true`（MyGo 在 Wayland 上声明 CSD，GTK 负责阴影/边框/缩放边缘），Windows/macOS 继续用隐藏标题栏 + 隐藏按钮（保留系统阴影、圆角、缩放边缘）；两条分支都只用 `mygo.WindowOptions` 公开字段。改窗口 chrome 必须真窗截图，别只看字段文档。
（2026-12-01 本机 KDE Wayland 实测，证据 `/tmp/opencode/ui-phase2-duplicate.png`；阶段二 `main.go` 的 `mainWindowOptions`）
**上游已修待发版**：MyGo v0.10.0 里这是真限制；PR #2154（https://github.com/egoist/mygo/pull/2154，修 issue #2153）已合入主干、未发版。发版后重估 Linux 的 Frameless 分支：可改回 `TitleBarHiddenInset` + `HideWindowButtons` + GTK 原生按钮（`Theme.SetGTKCSS`），换回系统阴影、圆角与四边缩放边缘。

### automation 注入测不了窗口拖动与边缘缩放　复发：✕
**现象**：用 `plugins/automation` 的 `pointer down/move/up` 拖标题栏，窗口坐标不变（Wayland 与 X11 都试过）；拖边缘也不改尺寸。但同一坐标 `click --clicks 2` 能正常最大化/还原。
**为什么**：拖动走 `startDrag` → GTK `begin_move_drag`，缩放走 GTK 的画在页面之外的 CSD 边缘，两者都要系统里「真的有一个按下的指针」和合法 serial；automation 的 `input` 是合成事件，直接送进 MyGo 内容，拿不到 grab。双击最大化和键盘/文本输入是内容内的直接调用，所以不受影响。
**怎么断**：窗口 chrome 的验收里，双击最大化、键盘/IME、截图用 automation（见 `tools/e2e/README.md`）；拖动与边缘缩放仍需真人手验，别拿 automation 跑不出变化当「功能坏了」。
（2026-12-01 本机 KDE Wayland + XWayland 实测；截图 `/tmp/opencode/ui-e2e-*.png`）

### 只抄颜色 token 不会得到上游的 UI　复发：✕
**现象**：S12 把上游的 `#171718` / `#29292b` / `#0071e3` 语义 token 抄齐后，真窗既不像上游，也不像自己的设计。
**为什么**：上游的辨识度在构图、字号层级、面板比例和动效里，颜色只是底；Cloudy 的观感同样来自它的 pane/glass/type/motion 一整套，而不是一组色值。
**怎么断**：要么整套复用（连组件、间距、动效一起搬），要么别声称对齐；只换色板等于换外套，骨架没变。真窗截图比 token 对照更能判断像不像。
（依 2026-12-02 用户判断；后续决定直接复用 Cloudy 的 UI/UX）

### 自定义 `ui.Effect` 包住整个滚动内容，-race 下慢十几倍　复发：✕
**现象**：把 Cloudy 的 `scrollEdgeFade`（`PaintEffect` + `ImageRegion` 分 24 条带）套到页面/侧栏 Scroll 后，`go test ./ui/` 从 ~5.6s 涨到 37.8s；`-race` 下单个渲染测试 1.3s→19.5s，整包 81s→600s 超时。`Effect` 里只画一次 `ImageRegion` 也还要 14.4s，慢在离屏内容位图本身，不是循环。
**为什么**：`ui.Effect` 要求渲染器把子树先画进离屏 `Bitmap` 再回调，每次重绘都要拷一份滚动内容；测试每帧都重建，`-race` 给像素拷贝加检查后放大成主要开销。Cloudy 的页面并没有用这个 Effect 做滚动边缘：它用 `glass.ScrollEdge` 材质（线性渐变叠层）盖在内容上。
**怎么断**：滚动边缘用 `glass.ScrollEdge{Background: bg, Bottom: ...}` 叠一个 `PassThrough()` 的 Box，不拦指针、不碰内容位图；只有确实需要改内容 alpha 时才用 Effect。改完 `go test -race ./ui/` 回到 ~81s（整包 `./...` ~87s），非 race 5.6s。
（2026-12-02 本机实测：`TestShellButtonsOpenDrawerLyricsAndLogin` 1.3s / 19.5s / 3.1s 三档；整包非 race 37.8s→6.2s）

### 像素断言的测试不能依赖中文等 CJK 字体　复发：✕
**现象**：`go test -race ./ui` 在 CI 上 3 个纯断言失败（`TestDesktopLyricAlternateAnimatesLineChange` 的 `start=900 mid=900 end=900`、`TestDesktopLyricAlignmentMovesText` 的 `left=900..-1 mid=900..-1`、`TestLyricFadeBlurTransitionMidpoint` 的 `luma start=46.42 mid=48.02 end=48.15`），本机全过。
**为什么**：CI 的 ubuntu runner 只装 `fonts-noto-color-emoji`，没有中文字体，中文歌词一个字形都画不出来，墨迹恒空：左右边界 `900..-1`、亮度只剩底色。本机有 CJK 字体所以从没暴露。用只含 Liberation 的 fontconfig（`FONTCONFIG_FILE=...`）可 1:1 复现 CI 的数字。
**怎么断**：量「字形墨迹」的测试（边界、亮度、高亮像素数、过渡中点）样本文字用 ASCII，断言一律不动；文字内容与要验的几何性质无关。别去注册内置字体（要新依赖），也别改阈值把空墨迹放过。
（2026-12-08 CI 失败 + 本机 `fontconfig` 隔离复现，`ui/desktoplyric_controls_test.go`、`ui/motion_transition_test.go`）

### 过渡采样用整页 Tester，-race 下 200 秒　复发：✕
**现象**：`TestLyricFadeBlurTransitionMidpoint` 在 `-race` 下单跑 197–205 秒（CI 40 秒），`-count=3` 就吃掉 600 秒，是全套最贵的单测。
**为什么**：不是等真实时间，也不是轮询超时，而是**每帧重画整页**：Tester 用 `ShellView(s)` 建 1200×800 全壳（侧栏+首页+播放页叠层），每次状态变更 `Tester.Frame()` 的 settle 循环会连画 20 帧（动画在请求下一帧），`Advance(900ms)` 又按 16ms 刷新画 48 帧，整测约 130 帧 × 全壳渲染。`-race` 给每帧的位图/布局加检查后放大成 200 秒。
**怎么断**：把 Tester 的视图收敛到被测那一块——只渲染 `s.npLyricColumn`（600×600，带深底），不建整页；`lyricDimAt` 等在窄视图里过渡更快，半程采样点由 150ms 调到 50ms（断言不变）。降到约 14 秒（本机负载 70 时），反证：把 `lyricDimAt` 的默认值改回 1.0（不变淡），测试立刻 FAIL，仍能抓回归。
（2026-12-08 `-race` 实测；`ui/motion_transition_test.go`、`ui/lyrics_scroll_test.go` 的既有 `npLyricColumn` 视图写法）

### `Draw` 回调按窗口绝对坐标画，别把轨道局部坐标直接交给 Painter　复发：✕（2026-12-13）
**现象**：登录遮罩顶部的「酷狗二维码 / QQ / 微信」分段控件，白色选中胶囊不在选项上，而是整块漂到窗口最左边（x≈3..288），盖在左侧栏上。
**为什么**：`cloudySegmentedNamed` 在 `Draw(func(p *ui.Painter, r ui.Rect))` 里用 `x := capX`（`3 + 选中下标*段宽`，轨道局部坐标）直接 `p.Fill`。MyGo v0.11.1 的 `Draw` 回调用窗口 DIP 绝对坐标，`r` 是元素自己的绝对矩形，Painter 不按元素原点平移；纵向写了 `r.Y+inset` 所以看起来只错在横向。
**怎么断**：回调里所有落笔坐标先加 `r.X`/`r.Y`（`x := r.X + capX`）；`Shadow` 跟着同一个 `rect` 走。回归测试 `TestSegmentedCapsuleStaysInTrack` 在暗色轨道上检查选中分段两端像素是不是胶囊色，横向错位会直接失败。登录卡片的二维码图/占位块另需 `AlignSelf(ui.Center)`，Column 默认不居中固定宽度子元素。
（依 MyGo v0.11.1 `ui/element.go:2370-2375` 的 Draw 文档与 `ui/paint.go` 的绝对矩形绘制；2026-12-13 用户真窗反馈）

### 在 `HandleInput` 回调里碰 `Element`（如 `Cursor`）会 panic：element from pass N used in pass N　复发：✕（2026-12-28）
**现象**：镜台皮肤在 `InputPointerMove` 里调 `area.Cursor(ui.CursorPointer)`，Tester 移动指针即 panic `ui: element from pass 40 used in pass 40; keep a ui.Handle instead`。
**为什么**：`HandleInput` 回调在输入分发阶段执行，元素属于上一构建 pass；`Element.Cursor` 会走 `node()` 的过期校验。鼠标样式不是 Draw 内容，不能在这个时机改。同一坑也会出现在回调里改 Background/Bounds 等 Element 方法。
**怎么断**：`HandleInput` 只改普通 Go 状态（hover 下标、按下/拖动标志），需要视觉反馈时让下一次构建读状态；必须动态改样式时用 MyGo 的 `ui.Handle`，不要把 `Element` 捕获进回调。镜台的回归测试 `TestDioramaClickLyricSeeks` 走真实 `Tester` 按下/抬起链路。

---

## 六、工程与仓库卫生

### 本地不装 staticcheck 后，门禁只靠 CI 兜底　复发：✕（2026-12-07）
**现象**：`feat(ui)` 那批提交留下 2 处死代码（`windowRegistry.toggleFullscreen`、`cloudyColumns`）和 1 处无效赋值（`sidebar_nav.go` 的 `cover = cover.Border(...)`），CI `verify` 的 staticcheck 步直接红（run 47497697725），本地 `go build`/`go vet`/`go test` 全绿，看不出来。
**为什么**：用户明确本地不装 staticcheck，提交前自查清单里没有能覆盖 `SA*` + `U1000` 的工具；死代码和无效赋值都不影响编译与测试。
**怎么断**：接受 staticcheck 为「CI-only 门禁」，提交后看 `gh run list` 的 verify 结果，红了先修再继续；确需本地复现时临时 `GOBIN=/tmp/scbin go install honnef.co/go/tools/cmd/staticcheck@v0.8.2 && /tmp/scbin/staticcheck ./...`，用完即弃，不常驻 PATH。`Border` 这类方法原地改节点并返回同一 Element，不要 `x = x.Method()` 造成无效赋值。
（依 2026-12-07 run 47497697725 与 `.github/workflows/build.yml` staticcheck 步）

### `go vet` 覆盖不到 staticcheck 的 SA6003（`[]rune(string)`），本地只跑 vet 会漏　复发：✕（2026-12-08）
**现象**：本地 `go build`/`go vet`/`go test` 全绿，CI `verify` 的 staticcheck 步报 SA6003（如 `for _, r := range []rune(s)` 可优化成直接 `range s`），推上去才被 CI 抓（`0fdfc42` 修）。
**为什么**：`go vet` 不实现 staticcheck 的 `SA*` 规则集，本地又不常驻 staticcheck，所以这类惯用法/性能告警只能靠 CI 兜底。
**怎么断**：改 `ui/`（尤其字符串/字符遍历）前后本地临时跑一次 staticcheck v0.8.2：`GOBIN=/tmp/scbin go install honnef.co/go/tools/cmd/staticcheck@v0.8.2 && /tmp/scbin/staticcheck ./ui/`，把 `[]rune(s)` 直接写成 `range s`；用完即弃，不常驻 PATH。
（依 `0fdfc42` commit body）

### `store.Write` 改紧凑 JSON 后，"含缩进"的字符串断言会红　复发：✕（2026-12-08）
**现象**：存档紧凑化（去掉缩进、内容未变跳过写）后，偏好/存档测试里形如 `strings.Contains(raw, "\"close_to_tray\": false")`（带一个空格缩进）的断言失败，本机才暴露。
**为什么**：此前用 `json.MarshalIndent` 写文件，测试顺手断言了字面排版；紧凑化后同一 JSON 语义不变，只是没有空格/换行。
**怎么断**：断言键存在或反序列化后的字段值，不要断言字面缩进；要确认“显式 false 也写进文件”就 `json.Unmarshal` 后看字段，或断言无空格的 `"key":false` 结构。
（依 `00ba181` commit body）

### `go tool mygo vet ./...` 在 Windows 假绿、Linux 直接失败　复发：✕（2026-11-30）
**现象**：CI `verify` 在 ubuntu 报 `chdir ./...: no such file or directory`；同一命令在 Windows 上退出码 0 且无输出。
**为什么**：`mygo vet` 的参数是「一个 app 目录」，内部才执行 `go vet ./...`；Windows 会把路径末尾的点归一化，`./...` 意外落到当前目录，Linux 不会。
**怎么断**：统一写 `go tool mygo vet .`（仓库根），不要传 `./...`；跨平台命令以 CI 的 Linux 结果为准。
（依 2026-11-30 Actions run 46359926552 与 mygo `cmd/mygo/vet_ui.go:32-40` 修正）

### 设计文档移出仓库后只剩外部备份　复发：✕（2026-11-29）
**现象**：`PROMPT.md` 与 `docs/` 被移除（`03dbbb8`），新 clone 拿不到契约与提示词。
**为什么**：这些是写代码时的本地工作文档，不属于交付内容；用户要求仅保留代码与构建文件。
**怎么断**：备份在 `/home/rinnki/项目/EchoMusicGo-devdocs-backup/`；需要契约时去备份查。
**现状（2026-11-30）**：`docs/architecture/01~14`、`AGENTS.md`、`LESSON.md` 均已入库，随 clone 走
（`.gitignore` 只挡 `/docs/*` 并放行 `/docs/architecture/`）。原“入库”表述已按此修正。
（依 `03dbbb8` commit body）
（2026-12-08 文档清理后，`docs/architecture/` 现存 01/02/03/05/09/11/14，不再连续编号）

### ~~图标从 PNG 换 WebP 别改文件名引用~~　已失效（2026-12-08：MyGo 打包与托盘只接受 PNG）
**现象**：曾把 `resources/icon.png` 换成 `resources/icon.webp`，以为改名引用即可。
**为什么**：MyGo 打包自动选 `resources/icon.png`（`cmd/mygo/config.go`），`deb.go`/`icon.go`/`android.go` 用 `png.Decode`；托盘后端 `internal/linux/menu.go`、`internal/windows/tray.go` 也只解码 PNG。WebP 会在这两处直接失败，Go 标准库也没有 WebP 解码器。
**怎么断**：`resources/icon.png` 是打包母版，`resources/tray-icon.png` 是 `main.go` 内嵌的 32×32 托盘图标，两张 PNG 各司其职；换图按同样规格重出，跑 `go build ./...` 与打包命令验一遍。
（依 `d9980a1` 与 2026-12-08 删除 `icon.webp` 修正，原写“换成 WebP 只改文件名引用”）

---

## 七、并行线与协作

### 一条线的 bug 会让所有线误判"全仓不绿"　复发：✕
**现象**：M0 的 `domain` panic + `value_test.go:57` 常量溢出，导致 M1~M5 每条线的 commit body 都写"go test ./... 仍不绿（非本线文件，未改）"。
**为什么**：并行线共享同一棵工作树，全量测试被一处失败拖垮，单线无法独立证明自己绿。
**怎么断**：单线验证用 `go test ./<本线包>/` + `go vet ./<本线包>/`；commit body 写明"本线全绿、全仓因 X 不绿（非本线）"，不把别人的失败背到自己账上，也不擅自改别人目录。
（依 `7ec16cf`/`a6bec98`/`f0efe29`/`d171a46`/`fb53d15` 五条 commit body）

### 逐字移植与"顺手优化"冲突时，以 src 为准　复发：✕
**现象**：Rust 端参数名、默认值、回退链看着别扭，容易顺手改"更合理"的写法。
**怎么断**：照 EchoMusicNext 一行一行对，不优化参数/默认值/校验/回退；读不懂的 trait/error 层次只理解行为不照搬架构。契约与源码冲突时按源码，并指出差异。
（依 `PROMPT.md` 工程纪律 §1/§3 与 `00-SHARED-CONTRACT.md` §7）

---

## 八、决策记录（ADR）

> 格式借自上游 `ffmpeg-audio/docs/adr/`：背景 → Considered Options（含否决理由）→ Consequences。
> 这里记的是**已拍板的取舍**，不是坑；写进来就是为了不再重开同一个辩论。

### ADR-002 · `main.go` 的最终接线只由用户做，各线不得抢改
**背景**：六条并行线共享一棵工作树，M0~M5 各自产出，`main.go` 是所有线的汇合点。
**Considered Options**：
- **各线各自接线**：同时改 `main.go` 必然冲突，且谁都无法独立证明自己那块可用。
- **用户统一接线**（采用）：各线只交付自己的包 + 注入接口，`main.go` 由用户在所有线完成后一次接好。
**Consequences**：`main.go` 已于 `57c806e` 接线（当时 `Content` 指向 `ui.AppView`），S3 起换成 `ui.ShellView`（`main.go` 当前即此）；ADR 的协作约束继续有效：后续需要接线/改接线时报告用户，别自行改 `main.go`、`go.mod`、契约文档或 `../EchoMusicNext/`。
（依 `57c806e`、S3 的 `ShellView` 接线与当前 `main.go` 修正，原写"`Content` 指向 `ui.AppView`"）

### ADR-004 · 逐字移植上游，不"顺手优化"
**背景**：EchoMusicNext 的 Rust 实现里有些参数名、默认值、回退链看着别扭；契约文档也由上游实测提取，可能与源码有出入。
**Considered Options**：
- **按 Go 习惯优化可读性**：短期看着干净，但与上游固定向量、错误码、解码语义对不上，联调时无法定位差异。
- **逐字对齐上游**（采用）：参数/默认值/校验/回退/错误码/签名盐逐项照抄；读不懂的 trait/error 层次只理解行为，不照搬架构。
**Consequences**：契约与源码冲突时按源码做并指出差异，绝不为迎合过期文档改代码；需要偏离时必须在 commit body 与代码注释里标注"与上游该处不一致"（`song_auth.rs:38` 的 `authorization` 即 `data.auth`，Go 侧一致，不在此列）。
（依 `PROMPT.md` 工程纪律 §1/§3、`00-SHARED-CONTRACT.md` §7 与 `f0efe29` commit body）
