// Package api 是协议层的单一入口：注册表（registry.go）+ 端点契约类型。
//
// 设计目标：上游 echo-api 的 134 个 operation 集中登记在一张表里，替代上游
// Request 枚举 + execute_request 大 match + api_routes 白名单的三处手工同步。
// 见 docs/architecture/01-architecture.md §4。
package api

import (
	"context"

	"probe/apiutil"
)

// Operation 是端点标识。常量集见 03-api-catalog.md 的 134 条清单。
// 值采用上游 serde operation 的 snake_case，便于与上游对照。
type Operation string

// Operation 常量。按 03-api-catalog.md 的上游映射分批补充。
const (
	OpSearch           Operation = "search"
	OpSongUrlAuthMerge Operation = "song_url_auth_merge"

	// L1-P0：二维码登录 3（token/qr_key/qr_check）+ 密码/验证码登录 3（W5 重新
	// 移植：login / login_cellphone / captcha_sent）+ 验证配置 get_verify_info
	// + 用户信息 3 + 歌词 1 + 歌单链路 6。user_verify 仍不搬（验证提交走
	// verify_user_info）；取址链在 api/playback 内部拼装。
	OpLoginQrKey          Operation = "login_qr_key"
	OpLoginQrCheck        Operation = "login_qr_check"
	OpLoginToken          Operation = "login_token"
	OpLogin               Operation = "login"
	OpLoginCellphone      Operation = "login_cellphone"
	OpCaptchaSent         Operation = "captcha_sent"
	OpGetVerifyInfo       Operation = "get_verify_info"
	OpUserDetail          Operation = "user_detail"
	OpUserInfo            Operation = "user_info"
	OpUserVipDetail       Operation = "user_vip_detail"
	OpLyric               Operation = "lyric"
	OpUserPlaylist        Operation = "user_playlist"
	OpPlaylistDetail      Operation = "playlist_detail"
	OpPlaylistTrackAllNew Operation = "playlist_track_all_new"
	OpPlaylistTrackAll    Operation = "playlist_track_all"
	// 登录验证码（CAPTCHA）确认链路：verify_user_info 提交验证码，
	// sidedt 是它在 QML 侧的 operation（本地指纹 + 提交，lib.rs:255-258/615/741）。
	OpVerifyUserInfo Operation = "verify_user_info"
	OpSidedt         Operation = "sidedt"

	// L1-P1：保留的端点（operation 值对齐上游 lib.rs Request 枚举）。
	// 概念卡片 3 + ai_recommend_song、评论读 6、弹幕 2 已随死代码清理删除，
	// 见 03-api-catalog.md（W5 已按需重新接入歌曲/MV 弹幕四个 operation，
	// 见文件末尾的弹幕常量）。歌曲长尾 5（album_dycover / images_audio /
	// privilege_lite / song_climax / song_ranking_filter）已按需重新移植。
	OpTopSong                Operation = "top_song"
	OpTopAlbum               Operation = "top_album"
	OpTopPlaylist            Operation = "top_playlist"
	OpTopIp                  Operation = "top_ip"
	OpEverydayRecommend      Operation = "everyday_recommend"
	OpEverydayStyleRecommend Operation = "everyday_style_recommend"
	// 每日推荐历史目录/选日曲目与 VIP 追加一批（上游 module/everyday_history.rs、
	// module/everyday_more.rs），由 t6a 数据线移植。
	OpEverydayHistory Operation = "everyday_history"
	OpEverydayMore    Operation = "everyday_more"
	// 概念免费听：场景配置 + 场景推荐流（上游 module/ai_free_scene.rs、
	// module/ai_free_scene_recommend.rs）。
	OpAIFreeSceneRecommend Operation = "ai_free_scene_recommend"
	OpAIFreeScene          Operation = "ai_free_scene"
	// 免费听分页歌曲流（上游 module/ai_recommend_song.rs，GET 语义的
	// /concepts/v1/ai/recommend_song，数字 body 分页）。
	OpAIRecommendSong Operation = "ai_recommend_song"
	// 概念推荐卡（上游 module/discovery_card_{single,recommend,tag}.rs +
	// util/discovery_cards.rs；单卡 / 多卡批处理 / 标签预览）。
	OpDiscoveryCardSingle    Operation = "discovery_card_single"
	OpDiscoveryCardRecommend Operation = "discovery_card_recommend"
	OpDiscoveryCardTag       Operation = "discovery_card_tag"
	OpPersonalFm             Operation = "personal_fm"
	OpHomeDiscover           Operation = "home_discover"
	OpRankTop                Operation = "rank_top"
	OpRankList               Operation = "rank_list"
	OpRankAudio              Operation = "rank_audio"
	OpAlbumDetail            Operation = "album_detail"
	OpAlbumSongs             Operation = "album_songs"
	// 专辑资料增强：album_audios（联合响应，时长/标签/曲风/评分/动态封面/曲目）
	// 与 longaudio_album_detail（专辑内容分类，有声书识别用）。
	OpAlbumAudios          Operation = "album_audios"
	OpLongaudioAlbumDetail Operation = "longaudio_album_detail"
	OpArtistDetail         Operation = "artist_detail"
	OpArtistSongs          Operation = "artist_songs" // 上游 operation=artist_songs，module=artist_audios_new.rs
	OpArtistAlbums         Operation = "artist_albums"
	OpArtistLists          Operation = "artist_lists"
	// 歌手资料增强（t6a）：资料章节/合作歌手/听歌足迹/热词找歌。
	OpArtistInfo             Operation = "artist_info"
	OpArtistAuthor           Operation = "artist_author"
	OpArtistMemory           Operation = "artist_memory"
	OpArtistMemoryListened   Operation = "artist_memory_listened"
	OpArtistSongHotword      Operation = "artist_song_hotword"
	OpArtistSongHotwordSongs Operation = "artist_song_hotword_songs"
	OpCommentCount           Operation = "comment_count"
	OpFavoriteCount          Operation = "favorite_count"
	// 评论增强（t6a）：热门/最新排行 + 配图上传（W5 接 BSS 真传输）。
	OpCommentRankTopliked Operation = "comment_rank_topliked"
	OpCommentRankNewest   Operation = "comment_rank_newest"
	OpCommentImageUpload  Operation = "comment_image_upload"
	OpSearchHot           Operation = "search_hot"
	OpSearchDefault       Operation = "search_default"
	OpSearchSuggest       Operation = "search_suggest"
	OpSearchLyric         Operation = "search_lyric"
	OpKrmAudio            Operation = "krm_audio"
	OpSongRanking         Operation = "song_ranking"
	// 听歌足迹（歌曲资料页）：音乐指数、上榜记录、指数趋势、播放页「与我有关」。
	OpSongExponent      Operation = "song_exponent"
	OpSongExponentRank  Operation = "song_exponent_rank"
	OpSongExponentTrend Operation = "song_exponent_trend"
	OpPlayPageRelated   Operation = "play_page_related"

	// 歌曲长尾（2026-12-27 重新移植）：批量音质权限 / 歌手图片 / 高潮段 /
	// 上榜详情（song_ranking 的 details 分支）。
	// 对齐上游 module/{privilege_lite,images_audio,song_climax,song_ranking_filter}.rs。
	OpPrivilegeLite     Operation = "privilege_lite"
	OpImagesAudio       Operation = "images_audio"
	OpSongClimax        Operation = "song_climax"
	OpSongRankingFilter Operation = "song_ranking_filter"

	// S0 先行：设备注册（原 P2，但他是所有真机请求的前置，提到 L0 之后）。
	OpRegisterDev Operation = "register_dev"

	// P2 写操作（S4 第二批，cloud 传输）：歌单增删改/曲目增删序/历史。
	// user_preference / user_preference_update 已随死代码清理删除（无生产调用）。
	OpPlaylistAdd        Operation = "playlist_add"
	OpPlaylistDel        Operation = "playlist_del"
	OpPlaylistUpdate     Operation = "playlist_update"
	OpPlaylistTracksAdd  Operation = "playlist_tracks_add"
	OpPlaylistTracksDel  Operation = "playlist_tracks_del"
	OpPlaylistTracksSort Operation = "playlist_tracks_sort"
	OpUserHistory        Operation = "user_history"
	// 听歌偏好（t6b）：读取/差分更新当前账号推荐偏好。
	OpUserPreference       Operation = "user_preference"
	OpUserPreferenceUpdate Operation = "user_preference_update"

	// P2 云盘（user_cloud*）：列表/取址/删除。
	OpUserCloud    Operation = "user_cloud"
	OpUserCloudURL Operation = "user_cloud_url"
	OpUserCloudDel Operation = "user_cloud_del"
	// 云盘上传匹配（W7）：上传前按文件指纹查询已有歌曲，补全 add 元数据。
	OpUserCloudMatch Operation = "user_cloud_match"
	// 云盘上传（t6b/W5）：五阶段协议 + apiutil BSS 直传（真实上传）。
	OpUserCloudUpload Operation = "user_cloud_upload"

	// 方向 B（账号安全与资料管理）：登录设备列表/踢线 + 资料编辑/头像上传与更新。
	OpLoginDevice      Operation = "login_device"
	OpLoginDeviceKick  Operation = "login_device_kick"
	OpUserUpdate       Operation = "user_update"
	OpUserAvatarUpload Operation = "user_avatar_upload"
	OpUserUpdateAvatar Operation = "user_update_avatar"

	// B1（可分发版）：会员 / 资产 6 端点。
	// user_grade_progress 的 operation 与 user_grade_info 共用 module/user_grade_info.rs
	// （上游 lib.rs:351-358 的 ⚠ 历史遗留，见 03-api-catalog.md §6）。
	OpUserBatchUnionVipinfo Operation = "user_batch_union_vipinfo"
	OpUserPurchasedSongs    Operation = "user_purchased_songs"
	OpUserPurchasedAlbums   Operation = "user_purchased_albums"
	OpUserGradeInfo         Operation = "user_grade_info"
	OpUserGradeProgress     Operation = "user_grade_progress"
	OpYouthListenLevelRank  Operation = "youth_listen_level_rank"
	// 概念听歌排行/云历史（t6b 传输线）：周/全部排行 + 累计 + 云历史读/写。
	OpYouthListenRank        Operation = "youth_listen_rank"
	OpYouthListenRankTotal   Operation = "youth_listen_rank_total"
	OpYouthPlayhistoryGet    Operation = "youth_playhistory_get"
	OpYouthPlayhistoryUpload Operation = "youth_playhistory_upload"
	// 收藏智能分类（t6a）：分类版本/分类歌曲/歌曲扩展/收藏封面兜底。
	OpYouthClassifyVersion Operation = "youth_classify_version"
	OpYouthClassifySongs   Operation = "youth_classify_songs"
	OpYouthAudioExtend     Operation = "youth_audio_extend"
	OpYouthAudioCover      Operation = "youth_audio_cover"

	// B2（可分发版）：歌单补齐 3 端点。
	OpPlaylistTags   Operation = "playlist_tags"
	OpImportPlaylist Operation = "import_playlist"
	OpPlaylistSort   Operation = "playlist_sort"

	// B3（可分发版）：登录方式 6 端点（QQ / 微信）。
	OpLoginQq         Operation = "login_qq"
	OpLoginOpenplat   Operation = "login_openplat"
	OpLoginQqQrCreate Operation = "login_qq_qr_create"
	OpLoginQqQrCheck  Operation = "login_qq_qr_check"
	OpLoginWxCreate   Operation = "login_wx_create"
	OpLoginWxCheck    Operation = "login_wx_check"

	// 补齐：歌单封面上传 / 听歌上报（CSCC）。
	OpPlaylistPicUpload Operation = "playlist_pic_upload"
	OpUserListenReport  Operation = "user_listen_report"

	// 播放页皮肤资源：动态专辑封面（固定公开 artwork origin）与 KTV 背景视频
	// （网关 batch/audio_mv_play）。均为可选资源，缺失时 UI 回退静态封面。
	OpAlbumDycover Operation = "album_dycover"
	OpKtvBgVideo   Operation = "ktv_bg_video"

	// MV / 视频（2026-12-27 重新接入）：详情 / 取址 / 权限 / 音频对应 MV /
	// 收藏增删查。MV 弹幕（video_barrage*）已在 W5 接入，见下方弹幕常量。
	OpVideoDetail      Operation = "video_detail"
	OpVideoURL         Operation = "video_url"
	OpVideoPrivilege   Operation = "video_privilege"
	OpKmrAudioMv       Operation = "kmr_audio_mv"
	OpMvCollect        Operation = "mv_collect"
	OpMvCollectDel     Operation = "mv_collect_del"
	OpUserVideoCollect Operation = "user_video_collect"

	// 音效广场与音效文件（2026-12-27）：音效市场与音效师/耳机型号目录。
	// effects_artist / effects_brand / effects_brand_detail / effects_match 走公共
	// CDN（origin=effects_catalog，clear_defaults）；get_model 走普通网关。
	OpEffectsArtist      Operation = "effects_artist"
	OpEffectsBrand       Operation = "effects_brand"
	OpEffectsBrandDetail Operation = "effects_brand_detail"
	OpEffectsMatch       Operation = "effects_match"
	OpGetModel           Operation = "get_model"

	// 社交关系 12 端点（feat/t7-social）：关注 / 粉丝 / 好友 / 访客 / 黑名单 / 私信。
	// 对齐上游 module/{artist_follow,artist_unfollow,user_follow,user_follow_add,
	// user_follow_del,user_follow_message,user_follow_chat,user_fans,user_friends,
	// user_visitors,blacklist,blacklist_list}.rs。
	OpArtistFollow      Operation = "artist_follow"
	OpArtistUnfollow    Operation = "artist_unfollow"
	OpUserFollow        Operation = "user_follow"
	OpUserFollowAdd     Operation = "user_follow_add"
	OpUserFollowDel     Operation = "user_follow_del"
	OpUserFollowMessage Operation = "user_follow_message"
	OpUserFollowChat    Operation = "user_follow_chat"
	OpUserFans          Operation = "user_fans"
	OpUserFriends       Operation = "user_friends"
	OpUserVisitors      Operation = "user_visitors"
	OpBlacklist         Operation = "blacklist"
	OpBlacklistList     Operation = "blacklist_list"

	// 一起听（扩展 P3）：房间 / 队列同步 / 聊天三端点，对应上游
	// module/listen_together_room.rs / listen_together_music.rs /
	// listen_together_chat.rs。传输走 Gateway（/rmservice、/youth/v1/genting）。
	OpListenTogetherRoom  Operation = "listen_together_room"
	OpListenTogetherMusic Operation = "listen_together_music"
	OpListenTogetherChat  Operation = "listen_together_chat"

	// 听歌识曲（P3）：原始 8kHz 单声道 PCM 指纹上传，网关 octet-stream 传输。
	// 上游 module/audio_match.rs；逐字对齐其输入校验与结果打分。
	OpAudioMatch Operation = "audio_match"

	// 弹幕（W5）：歌曲弹幕读/发 + MV 弹幕读/发。读取用歌曲或视频 hash 解析
	// 各自弹幕池；发送成功只代表已受理。对齐上游 module/{song_barrage,
	// song_barrage_send,video_barrage,video_barrage_send}.rs。
	OpSongBarrage      Operation = "song_barrage"
	OpSongBarrageSend  Operation = "song_barrage_send"
	OpVideoBarrage     Operation = "video_barrage"
	OpVideoBarrageSend Operation = "video_barrage_send"
)

// Client 是端点 Execute 依赖的最小传输接口。
// apiutil.Client 天然满足；测试注入假实现以断言请求装配。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// ExtendedClient 是带 cloud / clear_defaults 传输变体的客户端；
// apiutil.Client 天然满足。普通端点只依赖 Client，需要特殊传输的端点
// 在 Handler 里断言本接口，断言失败返回固定 internal 文案。
type ExtendedClient interface {
	Client
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Handler 是端点的统一执行签名。Query 用 any，由注册项保证与端点的具体类型对应。
// 返回 any 是端点产出的稳定 DTO（由 endpoint 包定义，ui/services 消费）。
type Handler func(ctx context.Context, c Client, id apiutil.Identity, query any) (dto any, err error)

// Entry 是注册表的元数据，既用于执行分发，也用于机检与跟进上游更新。
type Entry struct {
	Op         Operation // 本包 Operation 常量
	SnakeName  string    // 上游 operation 值（snake_case），与 Op 值一致便于对照
	Upstream   string    // 上游源文件，如 "module/search.rs"
	NewQuery   func() any
	Handler    Handler
	OriginHint string // 文档用途，不参与传输
}
