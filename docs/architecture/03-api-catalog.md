# 03 · API 端点清单与分批路线

> 上游基准 commit **`b46fd2f`**（2026-12-26，当前只读副本）。旧版本文按 `470c938`
> 提取的历史映射保留在 §6；`b46fd2f` 相对它新增的 operation 已在本轮相关
> 小节补登（§3.1/§3.2/§3.3/§3.5/§5），全量重采不在本轮范围。
> Go 版已注册的 operation 以 `grep -rn 'SnakeName:' api/ --include='*.go' | grep -v _test | wc -l`
> 或 `bash scripts/ci-stats.sh` 实测为准；本文不再写“已实现/剩余”快照。
> `verify_user_info` 在上游 `470c938`/`b46fd2f` 均无独立 `Request` 枚举、按任务注册。
> 另有共享 helper 包（`catalog`/`recommend`/`comment`/`apivalidate`/`rankcatalog`/
> `playlistcard`/`playlistsong`/`loginkit`/`userkit`，以及本轮新增的 `aifree`/
> `discoverycards`/`songfacts`/`socialkit`/`listentogetherkit`/`youthkit`/`preferencekit`/
> `videokit`）支撑端点复用，具体以 `api/` 目录为准。
> 未实现的长尾按界面/产品需要逐批搬，不再整批推进；每个 operation 的当前状态以注册表和
> `scripts/ci-stats.sh` 为准，本文只保留上游映射与去向。
>
> 说明：部分 operation 名与 module 文件名不一致（上游自身的历史遗留，如
> `ArtistSongs` ↔ `module/artist_audios_new.rs`），表中已标注。Go 版目录名**以 module 文件名为准**
> （见 `02-endpoint-template.md` §1 硬规则 5）。

> **2026-12-08 死代码清理**：审计确认以下 31 个 operation 包从未进入生产依赖闭包
> （`go list -deps .` 不含），已全部删除，并同步删掉两个仅供它们使用的 helper
> （`api/barrage`、`api/discoverycards`）。本文对应条目改标「不搬」，无 ✅ 假象。
>
> - 评论读 6：`comment_music` / `comment_album` / `comment_playlist` / `comment_floor`
>   / `comment_music_classify` / `comment_music_hotword`（生产读走 `api/comment`）
> - 评论写 5：`comment_music_send` / `comment_album_send` / `comment_playlist_send`
>   / `comment_floor_send` / `comment_music_del`（生产写走 `api/commentwrite`）
> - 概念卡片 3 + `ai_recommend_song`：`discovery_card_recommend` / `discovery_card_single`
>   / `discovery_card_tag` / `ai_recommend_song`（仅被 `discoverycards` 与 livecheck 引用）
>   —— **2026-12-27（W3）已重新移植并接线**：`api/ai_recommend_song` +
>   `api/discovery_card_{single,recommend,tag}` + 共享 `api/discoverycards`，
>   由免费听页与首页概念推荐卡消费，见 §3.1。
> - 登录验证 5：`captcha_sent` / `login` / `login_cellphone` / `get_verify_info` / `user_verify`
>   （2026-12-08 清理时生产登录只走二维码链路；**2026-12-27 W5 已重新移植前四个**
>   并接入密码/验证码登录；`user_verify` 仍不搬，验证提交走 `verify_user_info`）
> - 云盘 2：`user_cloud_match` / `user_cloud_upload`（2026-12-08 清理时均无生产调用；
>   `user_cloud_upload` 已于 t6b 重新实现并接线；`user_cloud_match` 于 W7 重新实现并
>   接进上传前查重，二者均见 §4.2）
> - 偏好 2：`user_preference` / `user_preference_update`
> - 弹幕 2：`song_barrage` / `song_barrage_send`
>   —— **W5 已重新移植并接线**：`api/song_barrage` / `api/song_barrage_send` +
>   `api/video_barrage` / `api/video_barrage_send`（MV 弹幕同时接入），
>   由播放页/MV 页弹幕层与面板消费，见 §3.3/§5。
> - 歌曲长尾 5：`song_climax` / `song_ranking_filter` / `images_audio` / `album_dycover` / `privilege_lite`
>
> 附带删除的 0 调用服务/存储符号见对应提交说明。

---

## 1. 状态图例

- ✅ 已实现（Go 版 `api/` 现有代码）
- ⬜ 未实现
- 优先级：P0（核心，先搬）/ P1（常用）/ P2（管理类）/ P3（垂直/差异化）

---

## 2. P0 · 核心闭环（登录 → 用户信息 → 歌词 → 歌单链路）

| # | Operation | Go 目录 | 上游 module | 说明 |
| --- | --- | --- | --- | --- |
| 1 | `Search` | `api/search` ✅ | `search` | 六类搜索，已实现 |
| 2 | `SongUrlAuthMerge` | `api/playback` ✅ | `song_url_auth_merge` | 播放取址三段链，已实现 |
| 3 | `LoginQrKey` | `api/login_qr_key` ✅ | `login_qr_key` | 二维码 key（主登录方式） |
| 4 | `LoginQrCheck` | `api/login_qr_check` ✅ | `login_qr_check` | 二维码轮询 |
| 5 | `LoginToken` | `api/login_token` ✅ | `login_token` | token 登录 |
| 6 | `LoginCellphone` | `api/login_cellphone` ✅ | `login_cellphone` | 验证码登录（2026-12-27 W5 重新移植并接线：手机验证码 + 多账号候选） |
| 7 | `CaptchaSent` | `api/captcha_sent` ✅ | `captcha_sent` | 发送验证码（W5 重新移植） |
| 8 | `Login` | `api/login` ✅ | `login` | 密码登录（W5 重新移植） |
| 9 | `UserDetail` | `api/user_detail` ✅ | `user_detail` | 用户信息 |
| 10 | `UserInfo` | `api/user_info` ✅ | `user_info` | 用户详情 |
| 11 | `UserVipDetail` | `api/user_vip_detail` ✅ | `user_vip_detail` | 会员态（决定音质） |
| 12 | `Lyric` | `api/lyric` ✅ | `lyric` | 歌词下载 |
| 13 | `UserPlaylist` | `api/user_playlist` ✅ | `user_playlist` | 我的歌单列表 |
| 14 | `PlaylistDetail` | `api/playlist_detail` ✅ | `playlist_detail` | 歌单详情 |
| 15 | `PlaylistTrackAllNew` | `api/playlist_track_all_new` ✅ | `playlist_track_all_new` | 歌单歌曲（新） |
| 16 | `PlaylistTrackAll` | `api/playlist_track_all` ✅ | `playlist_track_all` | 歌单歌曲（旧） |
| 17 | `GetVerifyInfo` | `api/get_verify_info` ✅ | `get_verify_info` | 验证配置（W5 重新移植；SSA 挑战 UI 尚未接全） |
| 18 | `UserVerify` | ~~`api/user_verify` ✅~~ 不搬 | `user_verify` | 用户播放授权（2026-12-08 删，同上） |

> 取址链在 `api/playback` 内部自行拼装请求，不 import `user_verify` / `get_verify_info`；
> `get_verify_info` 现由 `services.LoginMethodsService.VerificationInfo` 消费（W5），
> `user_verify` 仍不搬。

---

## 3. P1 · 常用（发现 / 专辑歌手 / 评论 / 搜索完善）

> 保留的 P1 清单标 ✅（注册表 `SnakeName` 实测齐备）；依赖 `apiutil` 的 cloud/clear_defaults 变体与 kmrcdn origin 的已于 2026-11-30 补齐。
> 2026-12-08 已删除本组 17 个未进生产闭包的端点（见 §3 各组「不搬」与文首清理说明）。
> 注：`ArtistSongs` 的 Go 目录是 `api/artist_songs`，上游 module 文件名为 `artist_audios_new.rs`（见 §6 ⚠）。

### 3.1 发现与推荐（保留 15 + AiFreeScene 2；概念卡片 3 + AiRecommendSong 于 2026-12-27 W3 重新移植并接线）
`TopSong`✅ `TopAlbum`✅ `TopPlaylist`✅ `TopIp`✅ `EverydayRecommend`✅ `EverydayStyleRecommend`✅
`PersonalFm`✅ `HomeDiscover`✅ `RankTop`✅ `RankList`✅ `RankAudio`✅
`DiscoveryCardRecommend`✅ `DiscoveryCardSingle`✅ `DiscoveryCardTag`✅ `AiRecommendSong`✅
`AiFreeScene`✅ `AiFreeSceneRecommend`✅（`api/ai_free_scene` / `api/ai_free_scene_recommend`）
（W3：`api/ai_recommend_song` 免费听分页 + `api/discovery_card_{single,recommend,tag}` 概念卡，
共享 `api/discoverycards`；消费方：免费听页、首页概念推荐卡）

### 3.2 专辑与歌手（保留 6 + t6a/2026-12-27 新增或重接 4）
`AlbumDetail`✅ `AlbumSongs`✅ `ArtistDetail`✅ `ArtistSongs`✅*(module: `artist_audios_new`)*
`ArtistAlbums`✅ `ArtistLists`✅
`AlbumAudios`✅ `LongaudioAlbumDetail`✅（t6a 专辑资料增强）
`AlbumDycover`✅（`api/album_dycover`，动态封面；`services/album.go`）`ImagesAudio`✅（`api/images_audio`，2026-12-27 W1 重新移植；歌曲资料/照片墙图源；`services/songextras.go`）

### 3.3 评论与收藏（保留 2 + 评论排行/图片上传 3；读走共享包）
`CommentCount`✅ `FavoriteCount`✅
`CommentRankTopliked`✅ `CommentRankNewest`✅（`api/comment_rank_*`，`CommentWriteService.RankedComments`；`comment_music_main.rs` rank 分支）
`CommentImageUpload`✅（`api/comment_image_upload`，评论图片上传）
~~`CommentMusic`~~ ❌ ~~`CommentAlbum`~~ ❌ ~~`CommentPlaylist`~~ ❌ ~~`CommentFloor`~~ ❌
~~`CommentMusicClassify`~~ ❌ ~~`CommentMusicHotword`~~ ❌
`SongBarrage`✅ `SongBarrageSend`✅（W5 重新接入：`api/song_barrage` / `api/song_barrage_send`，播放页弹幕层与面板消费）
> 评论读生产走 `api/comment` 聚合包：歌曲评论 All 主路径为 `comment_music_main.rs:22-96`
> 的 `GET /commentmain/v1/cmtlist`（`comment.Fetch(..., ModeAll)`，带 `hash`→`extdata`、
> `ver=10/reply_version=3`、首页 `show_classify/is_show_hot_word=1`）；legacy
> `POST /mcomment/v1/cmtlist`（mode0）保留给资料页取分类/热词一行与评论写解析。
> `CommentMusicMain` 不单独建包，协议细节归 `api/comment`。

> MV/视频相关端点：`VideoDetail` `VideoUrl` `VideoPrivilege` `KmrAudioMv` `MvCollect`
> `MvCollectDel` `UserVideoCollect` 已于 2026-12-27 重新接入（见 §5）。弹幕
> （`VideoBarrage` / `VideoBarrageSend`）已在 W5 接入（`api/video_barrage` /
> `api/video_barrage_send`，MV 页弹幕层与面板消费）。`KtvBgVideo` 已接
> （`api/ktv_bg_video`，KTV 皮肤背景，`services/playback.go`）。

### 3.4 搜索完善（4）
`SearchHot`✅ `SearchDefault`✅ `SearchSuggest`✅ `SearchLyric`✅

### 3.5 歌曲元数据（保留 2 + 2026-12-27 重接 3）
`KrmAudio`✅*(module: `krm_audio`)* `SongRanking`✅
`PrivilegeLite`✅（音质徽标，`api/privilege_lite`）`SongClimax`✅（高潮段，`api/song_climax`）`SongRankingFilter`✅（上榜详情，`api/song_ranking_filter`）
> 三者均由 W1 `services/songextras.go`（`SongExtrasService`）消费；SongExtras UI 见
> 09 §10.14.7–10.14.8。`images_audio` 归 §3.2。

### 3.6 b46fd2f 相对 470c938 新增 operation 去向（2026-12-27 核对）

以下 operation 在 b46fd2f 才出现（另有 470c938 已有、本轮重接的 `AiRecommendSong`），
Go 侧均已有对应包（按功能分组；数量以 `scripts/ci-stats.sh` 与注册表为准）：

- 免费听：`AiFreeScene` `AiFreeSceneRecommend`（`api/ai_free_scene*`）、`AiRecommendSong`（`api/ai_recommend_song`，§3.1）
- 专辑/歌手资料：`AlbumAudios` `LongaudioAlbumDetail`（§3.2）、`ArtistInfo` `ArtistAuthor` `ArtistMemory` `ArtistMemoryListened` `ArtistSongHotword` `ArtistSongHotwordSongs`（`api/artist_*`）、`PlayPageRelated`（`api/play_page_related`）
- 歌曲指数：`SongExponent` `SongExponentRank` `SongExponentTrend`（`api/song_exponent*`）
- 每日推荐：`EverydayHistory` `EverydayMore`（`api/everyday_history` / `api/everyday_more`）
- 评论：`CommentMusicMain`（不单独建包，`api/comment.Fetch(..., ModeAll)`，§3.3）、`CommentRankTopliked` `CommentRankNewest` `CommentImageUpload`（§3.3）
- KTV：`KtvBgVideo`（`api/ktv_bg_video`，KTV 皮肤背景）
- 偏好 / 云端：`YouthAudioCover` `YouthAudioExtend` `YouthClassifySongs` `YouthClassifyVersion`（`api/youth_*`）、`YouthListenRank` `YouthListenRankTotal` `YouthPlayhistoryGet` `YouthPlayhistoryUpload`（`api/youth_*`）

---

## 4. P2 · 歌单写操作 / 云盘 / 历史 / 社交

### 4.1 歌单写操作（10）

`PlaylistAdd`✅ `PlaylistDel`✅ `PlaylistUpdate`✅ `PlaylistSort`✅ `PlaylistTracksAdd`✅
`PlaylistTracksDel`✅ `PlaylistTracksSort`✅ `PlaylistPicUpload`✅ `ImportPlaylist`✅ `PlaylistTags`✅

### 4.2 云盘（保留 3 + UserCloudUpload 五阶段 + UserCloudMatch 哈希匹配）
`UserCloud`✅ `UserCloudUrl`✅ `UserCloudDel`✅
`UserCloudUpload`✅（五阶段 auth/initiate/part/complete/add 已实现并接线：`apiutil.RequestCloudUpload` BSS 直传 + `services/cloud_upload.go` 的 `Upload` 编排（1 MiB 分片/秒传/add）+ `ui/cloud_upload.go` 上传对话框；`CloudUploadSupported()` 对真实客户端为 true）
`UserCloudMatch`✅（W7：`api/user_cloud_match` 按文件 MD5 查询 `/v2/album_audio/audio`；`services.CloudUploadService.Match` 暴露，并在 `Upload` 的 auth 前调用。匹配到已有歌曲**不跳过上传**，只按上游 `CloudUploadService.cpp:589-609` 用首条可用结果补全 add 的 `hash_std` / `audio_id` / `album_audio_id`；匹配到的 `audio_info.hash` 覆盖文件 MD5 作为 `hash_std`；未知 hash 的空对象保留在 `extensions`，云端已有同 hash 文件仍由 initiate 走秒传。匹配查询失败在服务层于任何 BSS 写之前返回错误——上游 Qt 的暂停/继续队列未移植，当前以整次调用重试代替）

### 4.3 历史 / 已购 / 偏好（保留 7 + 偏好 2 于 t6b 重新接入）

`UserHistory`✅ `UserPurchasedSongs`✅ `UserPurchasedAlbums`✅
`UserListenReport`✅ `UserGradeInfo`✅ `UserGradeProgress`✅ `YouthListenLevelRank`✅
`UserPreference`✅ `UserPreferenceUpdate`✅（t6b 听歌偏好/去重设置；`services/preference.go` + `ui/preference.go`）

### 4.4 社交（14）
`ArtistFollow`✅ `ArtistUnfollow`✅ `UserFollow`✅ `UserFollowAdd`✅ `UserFollowDel`✅
`UserFollowMessage`✅ `UserFollowChat`✅ `UserFans`✅ `UserFriends`✅ `UserVisitors`✅
`Blacklist`✅ `BlacklistList`✅ `LoginDevice`✅ `LoginDeviceKick`✅

> 12 个社交端点由 feat/t7-social 移植（2026-12-27）：`api/` 一 operation 一包 +
> `api/socialkit` 共享协议 helper；服务层见 `services/social.go`。传输复用现有
> `OriginRelationUser` / `ModeComment`（request_relation/request_grade）与
> `apiutil.ArtistFollowEnvelope`，未新增 Origin 或签名分支。

### 4.5 账号管理（6）
`RegisterDev`✅ `UserUpdate`✅ `UserAvatarUpload`✅ `UserUpdateAvatar`✅ `UserBatchUnionVipinfo`✅
`Sidedt`✅*(module: `sidedt`)*

> 本组 5 个账号安全端点与 `sidedt` 已落地并接线（commit `b4f8374`/`f60b967`/`8b0133d`/`22a3d90`）；
> `user_avatar_upload` 已接 `apiutil.UploadAvatar`（固定 imgphp multipart，HTTP 无签名）；设置页头像入口按用户要求未暴露，仅保留 API/service。
> `verify_user_info` 在上游无独立 `Request` 枚举、本次按任务注册，见头部计数说明。

### 4.6 评论写操作（5 个全部不搬 2026-12-08）

> 5 个评论写 operation 从未进入生产闭包（生产写走 `api/commentwrite`），已于
> 2026-12-08 删除，不再实现。

~~`CommentMusicSend`~~ ❌ ~~`CommentAlbumSend`~~ ❌ ~~`CommentPlaylistSend`~~ ❌ ~~`CommentFloorSend`~~ ❌ ~~`CommentMusicDel`~~ ❌（不搬）

---

## 5. P3 · 垂直 / 差异化（后期按需）

| 类别 | Operation |
| --- | --- |
| 登录方式 | `LoginQq`✅ `LoginQqQrCreate`✅ `LoginQqQrCheck`✅ `LoginWxCreate`✅ `LoginWxCheck`✅ `LoginOpenplat`✅ |
| MV / 视频（已接 9） | `VideoDetail`✅ `VideoUrl`✅ `VideoPrivilege`✅ `KmrAudioMv`✅ `MvCollect`✅ `MvCollectDel`✅ `UserVideoCollect`✅（2026-12-27 重新接入）；`VideoBarrage`✅ `VideoBarrageSend`✅（W5：`api/video_barrage` / `api/video_barrage_send`，MV 页弹幕层与面板） |
| 音效 / 耳机目录（已接 5） | `EffectsArtist`✅ `EffectsBrand`✅ `EffectsBrandDetail`✅ `EffectsMatch`✅ `GetModel`✅（2026-12-27：协议+服务+音效广场页/下载/文件管理；W3 起 `.irs/.wav` 脉冲响应走播放器纯 Go FFT 卷积试听/应用 + 干湿比；VPF 闭源参数包显式不支持） |
| 听歌识曲（已接 1） | `AudioMatch`✅（2026-12-27）：`api/audio_match` 上传 8kHz 单声道 s16le 原始 PCM 指纹（Origin=Gateway，octet-stream body 参与 android 签名）。系统音频采集：MyGo v0.11.1 的 `audio` 仅播放、无录音/回环 API 也无 `plugins/audiocapture`，故接线层用系统录音工具（pw-record/parecord/arecord/ffmpeg）兜底；工具缺失时界面退化为「选音频文件识别」（MyGo 内置解码器降采样到 8k）。真机采集待验 |
| 一起听（已接 3） | `ListenTogetherRoom`✅ `ListenTogetherMusic`✅ `ListenTogetherChat`✅（`api/listentogetherkit` + `services` 断线重连 + `ui/lisentogether.go`） |
| 其他 | `Capabilities`（本地能力查询，非网络端点） |

---

## 6. 全量 operation → Go 目录映射（470c938 历史快照）

> 从 `470c938` 的 `lib.rs:31-541` `Request` 枚举按声明顺序实测提取（b46fd2f 的
> 新增项见 §3.6）。⚠ 标记表示
> operation 名与 module 文件名不一致（上游历史遗留，Go 版目录名以 module 文件名为准）。
> 已实现状态见 §2/§3/§4/§5 的 ✅；本节只做上游 operation → Go 目录映射，不重复状态。未实现项按需搬；当前数量与状态以注册表和 `scripts/ci-stats.sh` 为准。
> **2026-12-08**：文首列出的 31 个 operation 包对应的 Go 目录已删除（不搬），本节仍保留其上游→module 映射以便对照，但 Go 侧不再有对应包。

| 1 | AudioMatch | audio_match |
| 2 | TopSong | top_song |
| 3 | TopAlbum | top_album |
| 4 | PlaylistTags | playlist_tags |
| 5 | ArtistLists | artist_lists |
| 6 | KrmAudio | krm_audio |
| 7 | Capabilities | （本地，无网络） |
| 8 | TopPlaylist | top_playlist |
| 9 | TopIp | top_ip |
| 10 | EverydayStyleRecommend | everyday_style_recommend |
| 11 | EverydayRecommend | everyday_recommend |
| 12 | DiscoveryCardRecommend | discovery_card_recommend |
| 13 | DiscoveryCardSingle | discovery_card_single |
| 14 | DiscoveryCardTag | discovery_card_tag |
| 15 | AiRecommendSong | ai_recommend_song |
| 16 | ListenTogetherRoom | listen_together_room |
| 17 | ListenTogetherMusic | listen_together_music |
| 18 | ListenTogetherChat | listen_together_chat |
| 19 | PersonalFm | personal_fm |
| 20 | HomeDiscover | home_discover |
| 21 | RankTop | rank_top |
| 22 | RankList | rank_list |
| 23 | RankAudio | rank_audio |
| 24 | ImportPlaylist | import_playlist |
| 25 | PlaylistSort | playlist_sort |
| 26 | PlaylistPicUpload | playlist_pic_upload |
| 27 | PlaylistAdd | playlist_add |
| 28 | PlaylistDel | playlist_del |
| 29 | PlaylistTracksAdd | playlist_tracks_add |
| 30 | PlaylistTracksDel | playlist_tracks_del |
| 31 | PlaylistTracksSort | playlist_tracks_sort |
| 32 | PlaylistUpdate | playlist_update |
| 33 | UserPlaylist | user_playlist |
| 34 | UserHistory | user_history |
| 35 | UserCloud | user_cloud |
| 36 | UserCloudUrl | user_cloud_url |
| 37 | UserCloudMatch | user_cloud_match |
| 38 | UserCloudUpload | user_cloud_upload |
| 39 | UserCloudDel | user_cloud_del |
| 40 | UserVideoCollect | user_video_collect |
| 41 | UserPurchasedSongs | user_purchased_songs |
| 42 | UserPurchasedAlbums | user_purchased_albums |
| 43 | PlaylistDetail | playlist_detail |
| 44 | PlaylistTrackAll | playlist_track_all |
| 45 | PlaylistTrackAllNew | playlist_track_all_new |
| 46 | LoginToken | login_token |
| 47 | RegisterDev | register_dev |
| 48 | LoginQrKey | login_qr_key |
| 49 | LoginQrCheck | login_qr_check |
| 50 | CaptchaSent | captcha_sent |
| 51 | LoginCellphone | login_cellphone |
| 52 | LoginQq | login_qq |
| 53 | LoginOpenplat | login_openplat |
| 54 | LoginQqQrCreate | login_qq_qr_create |
| 55 | LoginQqQrCheck | login_qq_qr_check |
| 56 | LoginWxCreate | login_wx_create |
| 57 | LoginWxCheck | login_wx_check |
| 58 | Login | login |
| 59 | GetVerifyInfo | get_verify_info |
| 60 | Sidedt | sidedt |
| 61 | SearchHot | search_hot |
| 62 | SearchDefault | search_default |
| 63 | Search | search |
| 64 | ArtistFollow | artist_follow |
| 65 | ArtistUnfollow | artist_unfollow |
| 66 | UserFollowAdd | user_follow_add |
| 67 | UserFollowDel | user_follow_del |
| 68 | UserFollowMessage | user_follow_message |
| 69 | UserFollowChat | user_follow_chat |
| 70 | UserFollow | user_follow |
| 71 | UserFans | user_fans |
| 72 | UserFriends | user_friends |
| 73 | UserVisitors | user_visitors |
| 74 | LoginDevice | login_device |
| 75 | LoginDeviceKick | login_device_kick |
| 76 | BlacklistList | blacklist_list |
| 77 | Blacklist | blacklist |
| 78 | UserPreference | user_preference |
| 79 | UserPreferenceUpdate | user_preference_update |
| 80 | UserUpdate | user_update |
| 81 | UserAvatarUpload | user_avatar_upload |
| 82 | UserUpdateAvatar | user_update_avatar |
| 83 | UserDetail | user_detail |
| 84 | UserInfo | user_info |
| 85 | UserVipDetail | user_vip_detail |
| 86 | UserListenReport | user_listen_report |
| 87 | UserGradeProgress | user_grade_info ⚠ |
| 88 | UserGradeInfo | user_grade_info |
| 89 | YouthListenLevelRank | youth_listen_level_rank |
| 90 | SearchSuggest | search_suggest |
| 91 | SongClimax | song_climax |
| 92 | ImagesAudio | images_audio |
| 93 | AlbumDycover | album_dycover |
| 94 | SongRanking | song_ranking |
| 95 | SongRankingFilter | song_ranking_filter |
| 96 | FavoriteCount | favorite_count |
| 97 | CommentCount | comment_count |
| 98 | CommentMusic | comment_music |
| 99 | CommentAlbum | comment_album |
| 100 | CommentPlaylist | comment_playlist |
| 101 | CommentMusicClassify | comment_music_classify |
| 102 | CommentMusicHotword | comment_music_hotword |
| 103 | CommentFloor | comment_floor |
| 104 | KmrAudioMv | kmr_audio_mv |
| 105 | VideoDetail | video_detail |
| 106 | VideoPrivilege | video_privilege |
| 107 | VideoUrl | video_url |
| 108 | CommentMusicSend | comment_music_send |
| 109 | CommentAlbumSend | comment_album_send |
| 110 | CommentPlaylistSend | comment_playlist_send |
| 111 | CommentFloorSend | comment_floor_send |
| 112 | CommentMusicDel | comment_music_del |
| 113 | MvCollect | mv_collect |
| 114 | MvCollectDel | mv_collect_del |
| 115 | UserBatchUnionVipinfo | user_batch_union_vipinfo |
| 116 | SongBarrage | song_barrage |
| 117 | SongBarrageSend | song_barrage_send |
| 118 | VideoBarrage | video_barrage |
| 119 | VideoBarrageSend | video_barrage_send |
| 120 | AlbumDetail | album_detail |
| 121 | AlbumSongs | album_songs |
| 122 | ArtistDetail | artist_detail |
| 123 | ArtistSongs | artist_audios_new ⚠ |
| 124 | ArtistAlbums | artist_albums |
| 125 | UserVerify | user_verify |
| 126 | SearchLyric | search_lyric |
| 127 | Lyric | lyric |
| 128 | EffectsArtist | effects_artist |
| 129 | EffectsBrand | effects_brand |
| 130 | EffectsBrandDetail | effects_brand_detail |
| 131 | EffectsMatch | effects_match |
| 132 | GetModel | get_model |
| 133 | SongUrlAuthMerge | song_url_auth_merge |
| 134 | PrivilegeLite | privilege_lite |

> 补充：有 4 个 module 文件无同名 operation，属于取址链内部或复用：
> `song_auth`（取址链内部）、`song_url_auth`（取址链内部）、
> `verify_user_info`（被 `Sidedt` 复用）、`artist_audios_new`（对应 `ArtistSongs`）。
> Go 版以 `api/registry_test.go` 机检保证 operation 与端点实现一一对应。

---

## 7. 状态与去向

- **已实现**：以 `grep -rn 'SnakeName:' api/ --include='*.go' | grep -v _test` 或 `bash scripts/ci-stats.sh` 为准；本文 §2–§6 只保留上游映射与批次，不再维护逐端点状态表。
- **明确不做**：AirPlay（投屏仅 DLNA/UPnP）。
- **已接入**：社交关系 12（feat/t7-social，§4.4）；插件系统（feat/t7-plugin，§4.5；声明式清单，无 QML 级自绘 SDK）；音效 / 耳机目录 5 端点（`effects_artist`/`effects_brand`/`effects_brand_detail`/`effects_match`/`get_model`，音效广场页支持浏览/下载/文件管理；W3 起 `.irs/.wav` 脉冲响应实时卷积试听/应用 + 干湿比，VPF 闭源参数包显式不支持）；一起听 3（feat/t7-listentogether）；听歌识曲 `audio_match`（系统音频采集用系统录音工具兜底、缺失退化为文件识别，真机采集待验）；投屏 DLNA/UPnP（真机渲染器待验）。
- **上传传输已接入（W5）**：云盘下载/取址/删除照旧；云盘上传 `user_cloud_upload` 五阶段走 `apiutil.RequestCloudUpload` BSS 直传（auth/initiate/part/complete）+ mcloud add，`ui/cloud_upload.go` 对话框可选多文件、显示阶段/分片进度、取消与秒传统计；W7 起上传前先走 `user_cloud_match` 哈希匹配（见 §4.2），匹配只补 add 元数据、不跳过上传；评论配图 `comment_image_upload` 走 BSS auth → `bssul.service.kugou.com/v3/upload`，评论写只带 URL/宽高；头像 `user_avatar_upload` 走固定 imgphp multipart，`user_update_avatar` 走 update_userinfo（设置页头像入口未暴露）。
- **界面入口**：是否“有端点没入口”随 UI 迭代变化，不在 API 目录里抄；当前可用页面与缺口见 `AGENTS.md`「当前状态」与 `11-cloudy-only.md`。
