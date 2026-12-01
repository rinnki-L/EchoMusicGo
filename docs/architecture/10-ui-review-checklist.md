# 10 · UI 打磨可执行清单（对照上游 QML）

> 目的：把「UI 相对薄弱」拆成可逐条勾选、可评审、可测的任务；改 `ui/` 的 PR 按
> [`.github/pull_request_template.md`](../../.github/pull_request_template.md) 的 UI 段自查。
>
> 上游只读副本：`../EchoMusicNext/modules/EchoMusic/`（QML/C++）。本文引用的路径都相对
> 于该目录。**只读参考，不改上游。**

## 0. 参考基准（先对齐这套，再逐页打磨）

| 维度 | 本仓库 | 上游参考 |
| --- | --- | --- |
| 主题色 / 语义 token | `ui/theme.go`（shell/sidebar/main/card、accent、text/surface） | `Theme/ThemeColors.qml`、`Theme/Theme.qml`、`Theme/AccentPalette.cpp` |
| 卡片 / 封面 | `ui/cards.go`、`ui/cover.go`、`ui/covercolor.go` | `Controls/EchoCover.qml`、`Music/ContentCard.qml`、`Discovery/DiscoveryThemedCover.qml` |
| 页面骨架 | `ui/pagechrome.go`（pageHeading/pageHeader/pageScroll） | `Controls/EchoPageStickyHeader.qml`、`EchoPageScrollContainer.qml`、`EchoPageScrollBar.qml` |
| 按钮 / 图标 | `ui/glyphs.go`（iconButton/roundIconButton） | `Controls/EchoButton.qml`、`EchoIconButton.qml`、`EchoPlaybackButton.qml` |
| 播放栏 / 侧栏 / 标题栏 | `ui/playerbar.go`、`ui/nav.go`、`ui/titlebar.go` | `Shell/PlayerBar.qml`、`Shell/Sidebar*.qml`、`Shell/TitleBar.qml` |
| 歌词 | `ui/lyrics.go`、`ui/desktoplyrics.go` | `Playback/LyricLine*.qml`、`Playback/FloatingLyric*.qml`、`Shell/DesktopLyricWindow.qml` |

> 说明：本仓库是「原生自绘 + token 近似」，不追求逐像素复刻 QML 动效；目标是**结构/层级/
> 间距/字号/配色/交互一致、观感接近**，差异在 PR 里写明。

## 1. 全局设计系统（所有页面共同）

- [ ] 深/浅色模式与主题色切换即时生效（`ui/theme.go`，参考 `Theme/Appearance*.cpp`）
- [ ] 间距/圆角/字号只用 `theme.go` 的 token，不散落魔法数（`CardRadius/MediaRadius/PageInset/TitleSize/...`）
- [ ] hover / pressed / selected / disabled 四态齐全，颜色取 token 的派生色
- [ ] 图标统一 `ui/glyphs.go`（24×24 viewBox、描边风格），不混用 emoji/字形
- [ ] 长文本 `Wrap()+MaxLines`，溢出不撑破布局；列表行高一致
- [ ] 键盘可达：按钮有可读 label；Tab/Enter/Esc 行为合理
- [ ] 无凭证/URL/token 进入界面提示或日志

## 2. 通用交互纪律（每个异步区块）

- [ ] 三态齐全：`stateLoading / stateEmpty / stateError / stateUnavailable`（用 `stateView`）
- [ ] 依赖为 nil → 显示「未接入」，**不 panic、不空转**
- [ ] 每个请求带 generation，迟到响应被丢弃；后台 goroutine 经 `update` 回主线程
- [ ] 写操作 `busy` 防重复提交；危险操作（删除等）二次确认
- [ ] 有对应帧测试（`ui.Tester`：点击/输入/三态/二次确认）

## 3. 逐页 / 逐功能清单

> 优先级：**P0** = 观感/可用性硬伤；**P1** = 与上游差距明显；**P2** = 锦上添花。
> 「现状」是 2026-12-02 的粗略评估，实施时以实际代码为准。

### 3.1 标题栏 / 窗口（`ui/titlebar.go`，上游 `Shell/TitleBar.qml`、`WindowCaptionControls.qml`）
- [ ] P1 后退/前进/刷新 + 全局搜索的布局与命中优先级对齐上游
- [ ] P2 窗口按钮 hover 态、最大化/还原图标切换动效
- [ ] P0 Linux 双标题栏限制已在注释说明（Wayland/KWin Frameless，待 MyGo 新版）

### 3.2 侧栏（`ui/nav.go`、`ui/shell.go`，上游 `Shell/Sidebar.qml`、`SidebarNavigation.qml`、`SidebarPlaylistRow.qml`）
> 2026-12-02 本轮：导航区改为 `ui.Scroll(Grow 1)`，**底部登录/账号区固定不被挤出**（歌单多、窗口矮也可滚动，
> 上游 `SidebarNavigation` 同样是可滚动列表）；新增**「我的歌单」侧栏子列表**（登录后任意页预加载一次，
> 列出歌单、点击进详情、当前歌单高亮），标题行带**刷新/导入/新建**（对照上游 `SidebarPlaylistHeader` 工具栏，
> 标签用「刷新歌单 / 导入外部歌单 / 新建空歌单」避免与「我的」页同名按钮冲突）。图标 + 3px accent 指示条此前已在位。
> 新增测试：`TestSidebarShowsPlaylistsAndOpens`、`TestSidebarScrollKeepsAccountVisible`、`TestSidebarAnonymousShowsLoginNotPlaylists`、`TestSidebarPlaylistHeaderActions`。
- [x] P1 侧栏项顺序/分组、图标与 3px accent 指示条对齐上游
- [x] P1 「我的歌单」在侧栏可展开子列表（登录后列出，点击进详情）
- [x] P0 条目较多/窗口较小时不把底部登录区挤出（导航区已改可滚动，账号区固定）
- [ ] P2 折叠/展开动画、自定义侧栏布局（上游 `SidebarLayout*.qml`，可延后）

### 3.3 播放栏（`ui/playerbar.go`，上游 `Shell/PlayerBar.qml`、`PlayerSongText.qml`、`PlayerVolumeWheelArea`）
> 2026-12-02 本轮：P0 与按钮 tooltip 已对齐——单行「标题 - 歌手」（14 bold / 13 secondary）、
> 40 圆形 accent 播放键、36 动作按钮（图标 20）、两侧 mm:ss 补零时间、外边距 18/上下 10/段间距 12、
> 进度滑杆 480 上限。拖拽预览气泡 / 音量弹出面板 / 滚轮调音量仍待做。
- [x] P0 左/中/右三段比例、封面尺寸、accent 圆形播放键对齐上游
- [ ] P1 进度条 hover 才显示、拖拽预览时间；音量按钮/弹出面板（未做，当前音量滑杆常显）
- [x] P1 播放模式/队列/歌词/资料按钮的 tooltip 与状态色
- [ ] P2 滚轮调音量、双击标题栏等细节

### 3.4 发现（`ui/pages.go`、`ui/discovery_extra.go`，上游 `Discovery/`）
> 2026-12-02 本轮：区块顺序改为对齐上游——先「歌曲推荐」（每日推荐 / 为你推荐 / 风格推荐），
> 再 Explore 的「推荐歌单 → 编辑精选 → 新碟 → 新歌」，最后「排行榜」；区块间距 32 与上游
> `HomePage.qml`/`ExplorePage.qml` 的 `spacing:32` 一致，各区块内 Gap 统一为 8。
> 卡片 hover 上浮 -4px / `SurfaceHover` / 圆角 / 两行标题 + 一行副文本此前已在 `contentCard` 实现并有 `TestContentCardHoverChangesSurface`。
> 新增 `TestDiscoverySectionOrder` 用 Y 坐标钉住八区块顺序。
- [x] P0 HomePage 区块顺序与间距（歌曲推荐 → 推荐歌单/编辑精选/新碟/新歌 → 榜单）对齐 `Discovery/HomePage.qml`、`ExplorePage.qml`
- [x] P1 卡片 hover 上浮、封面圆角、两行标题/一行副文本（`Music/ContentCard.qml`）
- [x] P1 每日推荐/榜单曲目跳转与返回栈正确（`TestOpenRankEntersLoadingThenLoaded`、`TestDiscoverDailyRowPlays`、`TestTracksPageBackButton`）
- [x] P1 新歌/新碟地区分组 Segmented 与上游 `ExploreService.cpp:352-355` 一致（`TestNewAlbumsStatesRegionsAndOpen`）
- [ ] P2 首页骨架屏（上游 `SearchResultsSkeleton.qml` 风格）
- [ ] P1 私人 FM 大封面/推荐理由/相似度/上一首/不喜欢/下一首对齐 `Discovery/PersonalFm*.qml`

### 3.5 搜索（`ui/search.go`、`ui/pages.go`，上游 `Search/SearchPage.qml`、`SearchBox.qml`、`SearchHeader.qml`）
> 2026-12-02 本轮：搜索框加**清除按钮**（有输入时显示，`iconClose`，「清除搜索」），回车/「搜索歌曲」提交此前已在；
> 结果**分页**：新增 `ShellDeps.SearchPage`（page/pageSize + hasMore），`doSearch` 优先走分页，
> 结果底部「加载更多」追加下一页（`loadMoreSearch/applyMoreSearch`，同 `searchMoreGen` 丢弃过期响应），
> `services.SearchPageFunc` 按 `total` 计算 hasMore。热搜/联想/历史三块与 250ms 防抖此前已实现；
> 结果行内歌手/专辑可点跳转此前已实现（`searchArtistLinks/searchAlbumLink`）。
> 新增测试：`TestSearchLoadMorePagination`、`TestSearchClearButtonResets`、`TestSearchPageFunc_*`。
- [x] P0 搜索框样式、聚焦态、清除按钮、回车提交（清除按钮本轮加；聚焦/圆角沿用 TextInput 默认）
- [x] P1 热搜/联想/历史三块的布局与三态；250ms 防抖联想
- [x] P1 结果行内 歌手/专辑 可点跳转；结果分页/加载更多（`SearchPage` + 「加载更多」）
- [ ] P2 搜索建议高亮、最近搜索删除

### 3.6 我的歌单 / 歌单详情（`ui/pages.go`、`ui/playlist_dialogs.go`，上游 `Library/`、`Playlists/`）
> 2026-12-02 本轮：详情头部对齐上游（150 大封面 / 24 标题 / 「类型 · N 首歌曲」统计 / 播放全部 +
> 重命名 + 删除），并把 **新建 / 重命名 / 删除确认 / 导入 / 排序** 改为居中卡片模态对话框
> （`ui/playlist_dialogs.go`，复用原 submit/cancel）。上移/下移/移出保持行内。
> **歌单封面**本轮接通：详情头「更换封面」→ 系统文件选择框（PNG）→ `PlaylistWriteService.UploadCoverFromFile`
> → `SetCover`（`playlist_update` 的 pic）→ 更新 `detailRow.CoverURL` 并刷新；文件选择在后台 goroutine 调用
> `mygo.Dialog.Open`（避免阻塞 UI 主线程）。新增 `UploadPlaylistCover`/`PickImageFile` 依赖与 `SetCover` 方法。
> 测试：`TestPlaylistCoverUpload`、`TestPlaylistCoverUploadCanceled`、`TestSetCoverMapsQuery`。
- [ ] P0 我的歌单行：封面/标题/类型/歌曲数排版对齐 `Library/SidebarPlaylistRow.qml`
- [x] P0 歌单详情头部：返回 + 大封面 + 标题/统计 + 改名/删除 + 播放全部（`Playlists/PlaylistDetailHeader.qml`）
- [x] P1 新建/改名/导入/删除/排序的对话框式交互（`Library/Playlist*Dialog.qml`）
- [x] P1 歌单封面设置：文件选择 + 上传 + 更新封面（`UploadPlaylistCover`/`PickImageFile`/`SetCover`）
- [ ] P1 曲目行上移/下移/移出的交互与禁用态（行内已有，视觉待打磨）
- [ ] P2 多选批量移出、拖拽排序

### 3.7 歌单分类标签（`ui/playlist_extras.go`，上游 `Discovery/PlaylistCategoriesPage.qml`）
- [ ] P1 标签分组/子标签 chips 的布局与选中态
- [ ] P1 选中标签后按分类加载推荐歌单（卡片网格）
- [ ] P2 标签滚动容器与「全部」重置

### 3.8 专辑 / 歌手（`ui/pages_album_artist.go`、`ui/artistdirectory.go`，上游 `Albums/`、`Artists/`）
> 2026-12-02 本轮：歌手「专辑」Tab 由列表改为 **ContentCard 网格** + 「共 N 张」总数行
> （对照 `ArtistDetailPage.qml` 的 `artistAlbumGrid`）；专辑/歌手详情头（封面 + 标题/艺人/发行 + 播放全部）、
> 曲目表、艺人互跳返回栈、歌手目录（性别/曲风 Segmented + 分组卡片）此前已实现。
> **收藏/分享未做**：无专辑收藏端点（仅 `mv_collect`，无 album/song favorite 写），不假装可收藏。
> 新增测试 `TestArtistAlbumsGridRendersCards`。
- [x] P0 详情头：封面 + 标题/艺人/发行 + 播放全部（收藏/分享无端点，未做）
- [x] P1 曲目表 / 专辑网格（歌手专辑 Tab 改 ContentCard 网格）/ 艺人互跳返回栈
- [x] P1 歌手目录筛选（性别/曲风）Segmented 与分组渲染（`Artists/ArtistDirectoryPage.qml`）

### 3.9 最近播放 / 云盘（`ui/recent.go`、`ui/cloudhistory.go`、`ui/cloud.go`，上游 `History/`、`Cloud/`）
- [ ] P1 最近播放：本机/云端页签、行元数据（歌名/歌手/时间）、清空二次确认
- [ ] P1 云盘：列表/取址/删除三态与空态；云盘播放不进主队列（已有逻辑）
- [ ] P2 云盘上传入口（依赖 BSS 传输，未接入 → 保持「暂不支持」）

### 3.10 MV / 视频（`ui/mv.go`，上游 `Details/MvDetailPage.qml`、`MvVideoSurface.qml`）
> 2026-12-02 本轮：播放页加标题/艺人块 + 黑底圆角视频面（Contain）+ 播放/暂停 + 两侧 mm:ss 时间 +
> 进度滑杆 + 收藏；**全屏已接**——MyGo 公开 `Window.ToggleFullScreen()`（此前误判为仅 internal），
> main 里用窗口注册表切换。列表三态 + 点播放已在位。
> 未做：播放量/简介（user_video_collect 的数据未映射）、相关推荐、画质切换、缓冲进度细节。
- [x] P0 列表三态 + `ui.Video` 渲染；播放/暂停/进度/收藏
- [x] P0 全屏（MyGo 公开 `Window.ToggleFullScreen()`）
- [ ] P1 详情头（标题/作者已有；播放量/简介）与相关推荐列表（数据未映射，待补）
- [ ] P1 视频画质选择（`video_detail` 多 source 已有，UI 未做切换）
- [ ] P2 缓冲/错误态、进度条拖拽预览

### 3.11 歌曲资料 / 评论（`ui/songinfo.go`、`ui/comments.go`，上游 `Details/SongDetailPage.qml`、`CommentsView.qml`、`CommentRow.qml`、`CommentComposer.qml`、`FloorReplyComposer.qml`）
> 2026-12-02 本轮：评论行改为「头像 + 昵称/时间 + 点赞数 + 内容 + 楼层引用 + 回复/删除」卡片布局；
> 回复 composer 带引用行；删除二次确认；新增「加载更多评论」分页（services.Comments 支持分页）。
> 点赞仅展示计数（无点赞端点，不可点）；回复二级展开、@/表情未做。
- [x] P0 评论列表：头像/昵称/时间/内容/点赞；空/错/加载态
- [x] P0 评论输入框 + 发送；楼层回复引用 + 取消；自己评论可删除（二次确认）
- [x] P1 分页/加载更多（回复二级展开未做）
- [ ] P2 富文本 @、表情、点赞/反对（需对应端点，未做）

### 3.12 歌词（`ui/lyrics.go`、`ui/desktoplyrics.go`，上游 `Playback/LyricLine*.qml`、`FloatingLyric*.qml`、`Shell/DesktopLyricWindow.qml`）
> 2026-12-02 情况：**逐字高亮**主面板与桌面歌词均已实现（RichText 已唱/未唱分段，`TestDesktopLyricsWordProgress` 覆盖）；
> 简繁转换已覆盖两处。**Wayland 置顶**：已安装 `gtk-layer-shell 0.10.1`（cachyos-extra-v3），启动验证无缺库提示、
> 桌面歌词窗口成功创建，overlay 置顶链路打通；启动提示改为仅 Wayland 且缺库时给出 Arch/Debian 安装命令
> （纯函数 `overlaySupportHint` 有测试）。置顶最终观感由合成器决定，可在真机肉眼确认。
- [x] P0 主歌词面板：KRC 逐字高亮、当前行加粗/其它行变暗、随进度滚动
- [x] P0 桌面歌词：Wayland 置顶（已装 `gtk-layer-shell`，启动无缺库提示、窗口创建成功）+ 逐字高亮
- [x] P1 简繁转换作用于歌词（主面板与桌面歌词逐字分段）
- [ ] P2 歌词颜色/字号/皮肤设置（上游 `LyricSkin*.qml`，可延后）

### 3.13 设置（`ui/settings.go`、`ui/update.go`，上游 `Settings/SettingsDialog.qml`、各 `*SettingsSection.qml`）
> 2026-12-02 本轮：分区顺序与控件此前已齐（音质/音量/存储与账号/账号安全/托盘/窗口/关于/诊断/简繁/更新），
> 各项即时保存并有提示。本轮补 P2：存储目录 / 资料库文件旁加「复制」按钮（`CopyText` → 系统剪贴板）。
> 更新弹窗（下载进度/安装）仍仅打开手动下载页，未做应用内下载。
> 新增测试 `TestSettingsCopyStoragePath`。
- [x] P0 分区顺序：音质/音量/存储与账号/账号安全/托盘/窗口/关于/诊断/简繁/更新
- [x] P1 音质、音量、简繁档位、关闭到托盘、检查更新的控件与即时保存反馈
- [x] P2 目录/资料库路径可复制（更新弹窗仍为手动下载页）

### 3.14 托盘 / 迷你 / 快捷键 / 任务中心（`ui/mini.go`、`ui/shortcuts.go`，上游 `Shell/MiniPlayerWindow.qml`、`TaskCenterDialog.qml`）
> 2026-12-02 本轮：迷你窗加**音量滑杆**、进度条改为**可拖动 seek**（保留 mm:ss 时间与「主界面/×」）；
> 全局快捷键：main.go 在 `WhenReady` 用 `mygo.GlobalShortcut.RegisterWith` 注册
> （播放/暂停、上一首、下一首、显示主界面），失败或 Wayland portal 未绑定只记录不崩溃；
> 设置页新增「快捷键」区，列窗口快捷键 + 全局快捷键，冲突以 ⚠ 标红提示。
> 测试：`TestMiniVolumeAndProgressRender`、`TestSettingsShortcutSectionShowsConflicts`。
- [x] P1 迷你窗布局/音量/进度（可 seek）；主界面唤回
- [x] P1 全局快捷键注册与冲突提示（设置页快捷键区展示 ⚠）
- [ ] P2 任务中心（导入/下载进度聚合，当前无）

### 3.15 全局打磨（P2 汇总，跨页）
> 2026-12-02 本轮落地的 P2 打磨子项：
> - **骨架屏**：新增 `ui/skeleton.go` 的 `skeletonRows`（占位方块+文字条，纯静态不逐帧），
>   搜索提交后的加载态用它占位（`TestSkeletonRowsRender`）。
> - **hover 态**：共享曲目行 `trackRows` / `searchRows` / `editableTrackRows` / 云盘行统一走
>   `rowHoverBackground`，鼠标悬停出现 `Surface` 底色（`TestTrackRowHoverChangesSurface`）。
> **仍未做**（需更大改动，单独排期）：首页/发现页骨架屏、页面切换/列表动效、歌词皮肤与配色方案、
> 任务中心（导入/下载进度聚合）、歌单多选批量移出/拖拽排序。

## 4. 真机手验矩阵（每轮 UI 改动至少覆盖）

- [ ] 平台：Linux X11 / Linux Wayland /（如可）Windows / macOS
- [ ] 窗口：最小 640×480 / 常规 1100×720 / 最大化
- [ ] DPI：100% 与 200%（缩放后字体/图标/卡片不糊、不溢出）
- [ ] 三态：断网（错误态）、空账号（未登录/空列表）、依赖未接线（未接入）
- [ ] 关键链路：扫码登录 → 发现页 → 歌单 → 播第 3 首 → 拖进度 → 歌词 → 切歌
- [ ] 记录：截图 + 平台/DPI/尺寸/步骤；未验的写「待验」，不冒充通过

## 5. 与 CI / 评审的衔接

- CI `verify`：`go build`(含 e2e)、`go vet`、`gofmt`、`go test -race`（含 `ui` 帧测试与架构机检）、
  `go tool mygo vet .`（native UI 生命周期）、`staticcheck`（SA* + U1000 死代码）、基准冒烟、二进制体积记录。
- PR：按 [`.github/pull_request_template.md`](../../.github/pull_request_template.md) 的 UI 段逐条勾选。
- 原则：**能机检的进 CI（三态/请求纪律用帧测试与 generation 断言），不能机检的留真机手验**。

## 6. 建议推进顺序

1. **P0 硬伤**：播放栏/歌单详情/评论/MV 播放与全屏/桌面歌词置顶。
2. **P1 结构对齐**：发现页区块、搜索三块、侧栏歌单、专辑/歌手、云盘/最近、设置分区。
3. **P2 打磨**：动效、骨架屏、皮肤/配色、任务中心、批量操作。
