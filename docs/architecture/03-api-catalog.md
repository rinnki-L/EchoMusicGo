# 03 · API 端点清单与分批路线

> 上游基准 commit `470c938`（v0.1.10）。清单从 `lib.rs:31-541` 的 `Request` 枚举实测提取：
> **134 个 operation**（含本地操作 `Capabilities`），`module/` 下 **136 个 .rs 文件**
> （135 个端点模块 + `mod.rs`）。Go 版当前已实现 **85 个 operation**
> （= search/playback 2 + L1-P0 16 + L1-P1 45 + S0 的 `RegisterDev` 1 + P2 写操作/历史/偏好 9 + 云盘 5
> + 方向 B 账号安全 5（`login_device`/`login_device_kick`/`user_update`/`user_avatar_upload`/`user_update_avatar`）
> + sidedt 链路 2（`verify_user_info`/`sidedt`）；
> 以 `grep -rn 'SnakeName:' api/ --include='*.go' | grep -v _test | wc -l` 实测为准，
> 其中 `verify_user_info` 在上游 `470c938` 无独立 `Request` 枚举、本次按任务注册）。
> 另有 9 个共享 helper 包（`catalog`/`recommend`/
> `comment`/`apivalidate`/`rankcatalog`/`playlistcard`/`playlistsong`/`loginkit`/`userkit`）支撑端点复用。
> **剩余 49 个**（134 − 85）是 P2/P3 长尾，按界面需要搬，不再整批推进。
> 2026-12-01 已补云盘 5 个（`user_cloud*`），§4.2 全部落地；同日另接方向 B 5 + sidedt 2，
> 并把 4 个已实现端点（发现页三区块 + 合并榜单）接进界面，见 AGENTS.md S9/S10/S11。
>
> 说明：部分 operation 名与 module 文件名不一致（上游自身的历史遗留，如
> `ArtistSongs` ↔ `module/artist_audios_new.rs`），表中已标注。Go 版目录名**以 module 文件名为准**
> （见 `02-endpoint-template.md` §1 硬规则 5）。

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
| 6 | `LoginCellphone` | `api/login_cellphone` ✅ | `login_cellphone` | 验证码登录 |
| 7 | `CaptchaSent` | `api/captcha_sent` ✅ | `captcha_sent` | 发送验证码 |
| 8 | `Login` | `api/login` ✅ | `login` | 密码登录 |
| 9 | `UserDetail` | `api/user_detail` ✅ | `user_detail` | 用户信息 |
| 10 | `UserInfo` | `api/user_info` ✅ | `user_info` | 用户详情 |
| 11 | `UserVipDetail` | `api/user_vip_detail` ✅ | `user_vip_detail` | 会员态（决定音质） |
| 12 | `Lyric` | `api/lyric` ✅ | `lyric` | 歌词下载 |
| 13 | `UserPlaylist` | `api/user_playlist` ✅ | `user_playlist` | 我的歌单列表 |
| 14 | `PlaylistDetail` | `api/playlist_detail` ✅ | `playlist_detail` | 歌单详情 |
| 15 | `PlaylistTrackAllNew` | `api/playlist_track_all_new` ✅ | `playlist_track_all_new` | 歌单歌曲（新） |
| 16 | `PlaylistTrackAll` | `api/playlist_track_all` ✅ | `playlist_track_all` | 歌单歌曲（旧） |
| 17 | `GetVerifyInfo` | `api/get_verify_info` ✅ | `get_verify_info` | 验证配置（取址链也复用） |
| 18 | `UserVerify` | `api/user_verify` ✅ | `user_verify` | 用户播放授权（取址链也复用） |

> `GetVerifyInfo`/`UserVerify` 既有独立目录，也被 `api/playback` 取址链复用。

---

## 3. P1 · 常用（发现 / 专辑歌手 / 评论 / 搜索完善）

> 当前已实现 **45/45**（全部标 ✅，注册表 `SnakeName` 实测齐备）；其中 9 个依赖 `apiutil` 的 cloud/clear_defaults 变体与 kmrcdn origin，已于 2026-11-30 补齐。
> 注：`ArtistSongs` 的 Go 目录是 `api/artist_songs`，上游 module 文件名为 `artist_audios_new.rs`（见 §6 ⚠）。

### 3.1 发现与推荐（15）
`TopSong`✅ `TopAlbum`✅ `TopPlaylist`✅ `TopIp`✅ `EverydayRecommend`✅ `EverydayStyleRecommend`✅
`PersonalFm`✅ `HomeDiscover`✅ `RankTop`✅ `RankList`✅ `RankAudio`✅ `DiscoveryCardRecommend`✅
`DiscoveryCardSingle`✅ `DiscoveryCardTag`✅ `AiRecommendSong`✅

### 3.2 专辑与歌手（8）
`AlbumDetail`✅ `AlbumSongs`✅ `AlbumDycover`✅ `ArtistDetail`✅ `ArtistSongs`✅*(module: `artist_audios_new`)*
`ArtistAlbums`✅ `ArtistLists`✅ `ImagesAudio`✅

### 3.3 评论与收藏（12）
`CommentMusic`✅ `CommentAlbum`✅ `CommentPlaylist`✅ `CommentFloor`✅ `CommentMusicClassify`✅
`CommentMusicHotword`✅ `CommentCount`✅ `FavoriteCount`✅ `SongBarrage`✅ `SongBarrageSend`✅
`VideoBarrage`✅ `VideoBarrageSend`✅

### 3.4 搜索完善（4）
`SearchHot`✅ `SearchDefault`✅ `SearchSuggest`✅ `SearchLyric`✅

### 3.5 歌曲元数据（6）
`KrmAudio`✅*(module: `krm_audio`)* `KmrAudioMv`✅ `PrivilegeLite`✅ `SongClimax`✅ `SongRanking`✅
`SongRankingFilter`✅

---

## 4. P2 · 歌单写操作 / 云盘 / 历史 / 社交

### 4.1 歌单写操作（10）

> 2026-11-30：`PlaylistAdd`/`PlaylistDel`/`PlaylistUpdate`/`PlaylistTracksAdd`/`PlaylistTracksDel`/`PlaylistTracksSort` 已落地；`PlaylistSort`/`PlaylistPicUpload`/`ImportPlaylist`/`PlaylistTags` 未搬。
`PlaylistAdd` `PlaylistDel` `PlaylistUpdate` `PlaylistSort` `PlaylistTracksAdd`
`PlaylistTracksDel` `PlaylistTracksSort` `PlaylistPicUpload` `ImportPlaylist` `PlaylistTags`

### 4.2 云盘（5）
`UserCloud` `UserCloudUrl` `UserCloudMatch` `UserCloudUpload` `UserCloudDel`

### 4.3 历史 / 已购 / 偏好（9）

> 2026-11-30：`UserHistory`、`UserPreference`(+Update) 已落地；其余按需。
`UserHistory` `UserPurchasedSongs` `UserPurchasedAlbums` `UserPreference` `UserPreferenceUpdate`
`UserListenReport` `UserGradeInfo` `UserGradeProgress` `YouthListenLevelRank`

### 4.4 社交（14）
`ArtistFollow` `ArtistUnfollow` `UserFollow` `UserFollowAdd` `UserFollowDel`
`UserFollowMessage` `UserFollowChat` `UserFans` `UserFriends` `UserVisitors`
`Blacklist` `BlacklistList` `LoginDevice`✅ `LoginDeviceKick`✅

### 4.5 账号管理（6）
`RegisterDev`✅ `UserUpdate`✅ `UserAvatarUpload`✅ `UserUpdateAvatar`✅ `UserBatchUnionVipinfo`
`Sidedt`✅*(module: `sidedt`)*

> 本组 5 个账号安全端点（方向 B）与 `sidedt` 于 2026-12-01 落地并接线，见 AGENTS.md S9/S10；
> `user_avatar_upload` 的 BSS 外部传输未接入，运行期返回 `KindUnsupported`。
> `verify_user_info` 在上游无独立 `Request` 枚举、本次按任务注册，见头部计数说明。

### 4.6 评论写操作（5）

> 2026-11-30 补录：这 5 个上游 operation 之前漏列（§6 全量映射里有），归入 P2 写操作，均未搬。

`CommentMusicSend` `CommentAlbumSend` `CommentPlaylistSend` `CommentFloorSend` `CommentMusicDel`

---

## 5. P3 · 垂直 / 差异化（后期按需）

| 类别 | Operation |
| --- | --- |
| 登录方式 | `LoginQq` `LoginQqQrCreate` `LoginQqQrCheck` `LoginWxCreate` `LoginWxCheck` `LoginOpenplat` |
| MV / 视频 | `VideoDetail` `VideoUrl` `VideoPrivilege` `MvCollect` `MvCollectDel` `UserVideoCollect` |
| 音效 EQ | `EffectsArtist` `EffectsBrand` `EffectsBrandDetail` `EffectsMatch` `GetModel` |
| 听歌识曲 | `AudioMatch` |
| 一起听 | `ListenTogetherRoom` `ListenTogetherMusic` `ListenTogetherChat` |
| 其他 | `Capabilities`（本地能力查询，非网络端点） |

---

## 6. 全量 operation → Go 目录映射（134 条，供 registry 对照）

> 从 `lib.rs:31-541` 的 `Request` 枚举按声明顺序实测提取，共 **134 条**。⚠ 标记表示
> operation 名与 module 文件名不一致（上游历史遗留，Go 版目录名以 module 文件名为准）。
> 已实现的 85 条（= search/playback 2 + L1-P0 16 + L1-P1 45 + S0 的 `RegisterDev` 1 + P2 写操作/历史/偏好 9 + 云盘 5 + 方向 B 账号安全 5 + sidedt 2）见 §2/§3/§4 的 ✅；本节只做映射，不重复状态。剩余 49 条未实现，按需搬。（依 2026-12-01 `bash scripts/ci-stats.sh` 实测，原写"已实现的 78 条……剩余 56 条"、更早写"73 条……剩余 61 条"）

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

## 7. 分批落地建议

| 批次 | 端点范围 | 数量 | 目标 |
| --- | --- | --- | --- |
| A（本次） | 架构骨架 + search/playback 重构 | 2 | 立规矩 |
| B | P0 核心闭环（登录/用户/歌词/歌单） | ~16 | 端到端可用 |
| C | P1 发现/专辑歌手/评论/搜索完善 | ~45 | 常用功能齐全 |
| D | P2 歌单写/云盘/社交/账号 | ~45 | 资料库管理 |
| E | P3 + 系统集成 | ~26 | 逼近上游 |

每批结束跑：注册表机检 + `go build/vet/test ./...` + `tools/check-upstream.sh`。

---

## 7. 已实现但无界面入口的端点（2026-12-01 盘点）

> 本节记录「协议层已落地、`ui/`+`services/`+`main.go` 零调用」的端点，
> 用于回答「还缺什么」。分类依据：扫全仓 `import "probe/api/<op>"`，
> 排除 `api/registry_test.go` 的空导入（那是注册机检，不是真实调用方）。
> 合计 41 个：内部替代 3 + 明确不做 10 + 待评估 28。

### 7.1 被上层内部协议替代，不需要界面入口（3）

| 端点 | 说明 |
| --- | --- |
| `get_verify_info` | `api/playback` 自己实现了取址链里的同源请求，不 import 本包 |
| `user_verify` | 同上，取址链内部协议 |
| `privilege_lite` | 音质权益，取址链已在 `playback` 内处理 |

### 7.2 明确不做（设计决定，改前需用户点头）（10）

- **评论 6 个**：`comment_music` `comment_album` `comment_playlist` `comment_floor`
  `comment_music_classify` `comment_music_hotword`
  （`ui/ui.go:4` 明写「明确不做：…评论」）
- **弹幕 4 个**：`song_barrage` `song_barrage_send` `video_barrage` `video_barrage_send`

> `comment_count` 已移出本节：`services/library.go:16` 已 import 并封装为
> `CommentCount`（`:174`），属于已实现且有服务层调用方，不再算「明确不做」。
> （依 2026-12-01 `services/library.go` import 实测修正，原写"评论 7 个"含 `comment_count`）

### 7.3 待评估（长尾，按需）（28）

> 表头原写 27，实测下列 28 项（依 2026-12-01 逐项计数），已订正。
> 28 个中 12 个已于 2026-12-01 接线（8 个 S8 + 4 个待评估批次，标 ✅；此处 ✅ 指协议层之外
> `services/`+`main.go` 已接、界面入口真正可用，与全文「已实现」含义不同），
> 剩余 16 个待评估。§7 合计 41=3+10+28 不变，只是内部状态变化。

发现类：`home_discover`✅ `discovery_card_recommend` `discovery_card_single`
`discovery_card_tag` `everyday_style_recommend`✅ `ai_recommend_song` `rank_top`✅ `top_ip`✅
搜索类：`search_default`✅
歌手/图片：`artist_lists`✅ `images_audio` `album_dycover`
MV/音频：`kmr_audio_mv` `krm_audio`✅
榜单：`song_ranking`✅ `song_ranking_filter` `song_climax`
登录辅助：`login` `login_cellphone` `captcha_sent` `user_info`✅ `user_detail`✅
`user_vip_detail`✅ `user_preference` `user_preference_update` `user_history`✅
云盘：`user_cloud_match` `user_cloud_upload`

> 其中 `user_cloud_upload` 依赖 BSS 外部上传传输（`apiutil` 未实现），
> 运行期返回 `KindUnsupported`；`user_preference`(+Update) 已有服务层、界面未展示。
> 8 个 ✅（S8）的接线细节见 AGENTS.md「当前接线状态」S8 条与 commit `a9e53de`/`da54b1f`；
> 另 4 个 ✅（发现页三区块 + 合并榜单）见 AGENTS.md S11 条与 commit `dd2899d`/`96d539c`/`38d72d8`。
> 剩余 16 个未接原因见 `a9e53de` commit body：MV/图集无展示位（`ui/ui.go:4` 明写不做 MV）、
> 发现页区块重叠/需 tag 语义、榜单辅助参数与已接榜单重复、推荐权重语义风险/与扫码登录重复；
> §7.1 内部协议 3 与 §7.2 评论弹幕 10 按分类不动。

### 7.4 判断口径

「有端点没入口」本身不是缺陷——有些是基础设施（7.1），有些是设计上不做（7.2）。
真正的浪费是「用户会用、端点也验证过，却没有任何入口」：本轮已把这类
（榜单/推荐歌单详情、专辑页、歌手页、最近播放、搜索历史、播放模式、
新歌新碟、私人 FM、歌单写操作、云盘、账号资料/云端历史/歌手分类/歌曲资料/
默认搜索词、账号安全、为你推荐/风格推荐/编辑精选/合并榜单）全部接通。
余下情形同样有界：`sidedt`/`verify_user_info` 属登录验证码确认链路、扫码登录不经过
（AGENTS.md S10）；`user_avatar_upload`/`user_cloud_upload` 的 BSS 外部传输未接入，
运行期返回 `KindUnsupported`——都不是「用户会用却没入口」的浪费。
