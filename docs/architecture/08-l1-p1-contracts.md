# 08 · L1-P1 端点契约卡片（约 45 个）

> 从上游 `crates/echo-api/src` 实测提取，供子代理实施 L1-P1 时引用。基准 `470c938`(v0.1.10)。
> 纪律同 `07`：四件套、Convert 纯函数、jsonutil 解码、错误不含凭证、逐字对齐上游。
>
> **常量纪律**：文中出现的 `{{NAME_…}}` 形式是**工具输出层的遮蔽**，不是文件内容；真实协议常量已随源码落库，与上游逐字节一致。不得展开、替换或猜值，clone 到新机器也不需要重新注入。
>
> **最重要的复用建议（先读）**：45 个端点共享大量转换逻辑，务必抽 helper，不要各写一遍：
> 1. `catalog.ApplyTrans(raw)` — trans_param 版权/音质映射（`util/catalog_rights.rs:118`），被 8+ 端点复用
> 2. `catalog.QualitySlots(specs)` — 5/6/10 档音质表驱动，`bit_rate_bps = bps*1000`
> 3. `recommend` 包 — `recommendation_song::Song::convert`（:158）被 everyday_* 共用
> 4. `discoverycards` 包 — 概念发现代理管线（`util/discovery_cards.rs`），3 个薄 wrapper
> 5. `comment.Fetch(ctx,id,q,resource,mode)` — 7 个评论端点共用（`util/comment.rs:374,383`）
> 6. `validate.Hash32()` / `crypto.TimestampKey()` — hash 校验与时间戳证明
> 7. 解码统一用 `jsonutil`（已实现），成功判定用 `apierr.Success`

---

## 一、发现推荐（15 个）

| 端点 | Query / 校验 | 传输（method path router） | convert 要点 / 向量 | 上游 |
| --- | --- | --- | --- | --- |
| **top_song** | 无 | POST `/musicadservice/container/v1/newsong_publish`, Gateway；body `{rank_id:21608,userid,page:1,pagesize:30,tags:[]}` | `NewSongs{songs:[]}`=SongSummary+Metadata{chart}；5 档资源；bit_rate=bps*1000。向量 30 首、含 flac、字符串 id `"123"` 仍保留 | `top_song.rs:220/433` |
| **top_album** | 无 | POST `/musicadservice/v1/mobile_newalbum_sp`；body `{apiver:20,token,page:1,pagesize:30,withpriv:1}` | `Albums{regions:map}`；固定 4 键 chn/eur/jpn/kor；各 3 条 | `top_album.rs:81/123` |
| **top_playlist** | `category_id:string`，十进制校验 | POST `/v2/special_recommend`, router=`specialrec.service.kugou.com`；body key=`md5(timestampKeySecret + {now})`（41 字符常量，= `"3116" + saltAndroid + "11440"`）；withsong 字符串 `"0"` | `Vec<PlaylistCard>`；id=global_collection_id；song_count=None；空分类→空 Vec | `top_playlist.rs:95/133` |
| **top_ip** | 无 | POST `/v1/daily_recommend`, router=`musicadservice.kugou.com`；params `{clientver:12349,area_code:1}`；body `{"tags":{}}` | `Vec<PlaylistCard>`，仅 kind==1；id=extra.global_collection_id | `top_ip.rs:43/68` |
| **everyday_recommend** | 无 | POST `/everyday_song_recommend`, router=`everydayrec.service.kugou.com`；params `{platform:ios}`；空 body | `DailyRecommendations{songs,date,subtitle}`；6 档资源；time_length 秒×1000 | `everyday_recommend.rs:29/43` |
| **everyday_style_recommend** | `tag_ids:[]string`，≤128/每个≤32/ASCII 字母数字 | POST `/everydayrec.service/everyday_style_recommend`；params `{tagids:join(",")}`；body `{}` | `StyleRecommendations{songs,groups}`；status=0&code=152→business 152 | `everyday_style_recommend.rs:49/62` |
| **personal_fm** | mode/action 枚举 + song_pool_id/remain_songcnt/is_overplay/hash/songid/playtime/cur_mark（全 default） | POST `/v2/personal_recommend`, router=`persnfm.service.kugou.com`；需账号；body `fakem:"ca981cfc583a4c37f28d2d49000013c16a0a"`, key=timestamp_key | `PersonalFmSongs{songs,batch_mark}`；id 优先 mixsongid；tracker_info.auth 剔除 | `personal_fm.rs:170/322/348` |
| **home_discover** | `page_size:u32=4`（0→4） | POST `/homediscoverrec/v1/client/home_discover_rec`；params 含 clientver=20809；body `{support:"only_song",recall_type:"song",...}` | `DiscoverRecommendations{items,unmapped_items}`；仅 item_type=="song" 映射 | `home_discover.rs:275/298` |
| **rank_top** | 无 | GET `/mobileservice/api/v5/rank/rec_rank_list` | `Vec<Rank>`（共享 rank_catalog）；published_at=None | `rank_top.rs:17/23` |
| **rank_list** | 无 | GET `/ocean/v6/rank/list`；params `{plat:2,withsong:1,parentid:0}` | `Vec<Rank>`；published_at=Some | `rank_list.rs:17/23` |
| **rank_audio** | `rank_id:u64`，≠0 | POST `/openapi/kmr/v2/rank/audio`；header kg-tid:369；body pagesize:100,rank_cid:0,type:1,page:1 | `RankSongs{total,songs}`；5 档资源；ranking=RankingPosition；duration=audio_info.duration_128（字符串 "156000"→156000） | `rank_audio.rs:208/407` |
| **discovery_card_recommend** | `discovery_cards::Query`（card_id,cards,endpoint,full,detail,parse,...） | POST `/card/v1/pxy/{endpoint}`；request_discovery clear_defaults；首轮 endpoint=youth_recommend；child 独立签名 clientver=11621 | 直接返回代理原始 JSON（无 DTO）；card_size 默认 3 且 min(3)；未知卡 3104/3105/3106/9999 报错 | `discovery_cards.rs:303/72/15` |
| **discovery_card_single** | 同上 Query（用 card_id） | POST `/youth/v1/song/single_card_recommend`（3103 且 !detail→tag_card；3107→ai_recommend） | `Card{id,title,description,songs,...}`；3101 描述 "10月25日 — 11月23日"；3103 取前 3 标签 " · " 连接 | `discovery_card_single.rs:9` |
| **discovery_card_tag** | 同上 Query，card_id 固定 3103、detail 强制 false | 同 single 管线 | `Card` 3103 特化：groups 按标签分组；groups.len()==3 | `discovery_card_tag.rs:14` |
| **ai_recommend_song** | `page=1,pagesize=30,source=2` | POST `/concepts/v1/ai/recommend_song`；body `{apiver:2,source,pagesize,page}`（必须数字） | `FreeListenSongs{songs,card_info}`；10 档质量+ogg 对；bit_rate=bps*1000 | `ai_recommend_song.rs:554/336/584` |

---

## 二、专辑歌手（9 个）

| 端点 | Query / 校验 | 传输 | convert 要点 / 向量 | 上游 |
| --- | --- | --- | --- | --- |
| **album_detail** | `id:u64` | POST `/kmr/v2/albums`, router=openapi, kg-tid:255；body fields 长串 | `Option<AlbumDetail>`；空 data→None；flag 字符串→boolean | `album_detail.rs:74/120` |
| **album_songs** | `id,page=1,page_size=30`；page≠0,1≤size≤100 | POST `/v1/album_audio/lite` | `AlbumTracks{page,disc_count}`；duration=audio_info.duration（已毫秒）；trans_param 失败→rights=None 不整体失败 | `album_songs.rs:187/342` |
| **album_dycover** | `album_audio_id,album_id=0`；都 0→input | GET `https://kmrcdn.service.kugou.com/v2/album/audio`；专用 album_cover 签名，无账号/kg 默认 | `Option<DynamicCover{album_id,urls}>`；只收合法 http(s) 去重 | `album_dycover.rs:47/87` |
| **artist_detail** | `id:u64` | POST `/kmr/v3/author`, router=openapi, kg-tid:36 | `Option<ArtistDetail>`；description=long_intro 用 `\n\n` 拼接 | `artist_detail.rs:53/86` |
| **artist_audios_new**(ArtistSongs) | `id,page=1,page_size=100,sort="new"`；sort hot→"1"/new→"2" | GET `/openapi/kmr/v2/audio_group/author`, kg-tid:36 | `Page<ArtistSong>`；5 档；id=album_audio_id 否则 hash；cover 回退 rights.cover_url | `artist_audios_new.rs:198/343` |
| **artist_albums** | `id,page=1,page_size=30,sort="hot"`；hot→3/new→1 | POST `/kmr/v1/author/albums` | `Page<AlbumSummary>`；authors 空→回退 author_name | `artist_albums.rs:63/102` |
| **artist_lists** | `sex,category,musician` 必填；sex≤3,category≤8,musician∈{0,3} | GET `/ocean/v6/singer/list` | `Directory{groups,sex_filters,type_filters}`；首组"热门"；filters=4 | `artist_lists.rs:136/227` |
| **images_audio** | `resources:[]Resource,count=5`；1≤≤100/1≤count≤50/hash 32hex | GET `https://expendablekmr.kugou.com/v2/author_image/audio`；Origin=ArtistImages；data JSON 字符串 | `Vec<Vec<ArtistImages>>`；URL 强制 https；固定签名向量 `c428aa7c45c7ca1f17b21f20f0a14f19` | `images_audio.rs:113/159` |
| **kmr_audio_mv** | `album_audio_id:u64` | POST `/kmr/v1/audio/mv`, router=openapi, kg-tid:38 | `Vec<Video>`；合并 h264/h265/mkv；audio_fallback_eligible 判定 | `kmr_audio_mv.rs:77/153` |

---

## 三、评论收藏（12 个）

**共享底座**（`util/comment.rs`）：
- Query `{code?,id,page,page_size,category_id?,hot_word?,thread_id?,mix_song_id?,resource?}`；校验 id 非空、page>0、page_size>0（:390）
- Resource code：Music=`fc4be23b4e972707f36b8a828a93ba8a`、Album=`94f1792ced1df89aa68a7939eaf2efca`、Playlist=`ca53b96fe5a1d9c22d71c8f522ef7c4f`（:8-23）
- 公共传输 Gateway，`need_show_image:1`+pagesize；mode 分派路径（:405-436）
- 共享 DTO Page{resource_id,page,total,reply_total,comments,...}（:328-343）；空串 images/replys→空集合（:474-500）
- **Go 版**：抽 `comment.Fetch(ctx,id,q,resource,mode)`，7 个 wrapper 各只声明 (resource,mode,path)

| 端点 | 差异 | 向量 | 上游 |
| --- | --- | --- | --- |
| **comment_music** | Music,mode0→POST `/mcomment/v1/cmtlist`；`mixsongid=id,extdata:"0",ver:"6"` | 30 条、hot_words=20、mix_song_id=Some(32042818) | `comment_music.rs:10-17` |
| **comment_album** | Album,mode0→POST `/m.comment.service/v1/cmtlist`；`childrenid=id` | — | `comment_album.rs:10-17` |
| **comment_playlist** | Playlist,mode0→同路径；`childrenid=id,content_type:"0",tag:"5"` | — | `comment_playlist.rs:10-17` |
| **comment_floor** | mode3→Music `/mcomment/v1/hot_replylist` 否则 `/m.comment.service/v1/hot_replylist`；`tid,p=page` | 10 条、thread_id 非空 | `comment_floor.rs:10-17` |
| **comment_music_classify** | Music,mode1→`/mcomment/v1/cmt_classify_list`；`type_id=category_id` 必填 | 20 条、total=72 | `comment_music_classify.rs:10-17` |
| **comment_music_hotword** | Music,mode2→`/mcomment/v1/get_hot_word`；hot_word 默认空 | 30 条 | `comment_music_hotword.rs:10-17` |
| **comment_count** | hash；GET `/index.php` x-router=sum.comment.service，**web 签名**；`r:"comments/getcommentsnum"` | — | `comment_count.rs:12/17` |
| **favorite_count** | ids:[]u64；GET `/count/v1/audio/mget_collect`；`mixsongids=join(",")` | mixsongid=Some(32042818) | `favorite_count.rs:37/42` |
| **song_barrage** | hash 32hex；GET `/index.php` router=m.comment.service，request_comment（timestamp proof 无 Android 签名）；code="articulossong" | 50 条、total=2767 | `song_barrage.rs:19/57` |
| **song_barrage_send** | 需登录+content≤100字；先 fetch 解析 resource_id；POST add；严禁合成 created ID | status=1,err_code=401→err | `song_barrage_send.rs:20` |
| **video_barrage** | 同 song_barrage，code=`db3664c219a6e350b00ab08d7f723a79` | 50 条 | `video_barrage.rs:19/57` |
| **video_barrage_send** | 同 send；GET `r:"comments/addcomment"` | — | `video_barrage_send.rs:17` |

---

## 四、搜索完善（4 个）

| 端点 | Query / 校验 | 传输 | convert 要点 / 向量 | 上游 |
| --- | --- | --- | --- | --- |
| **search_hot** | 无 | GET `/api/v3/search/hot_tab`, router=msearch.kugou.com；`{navid:1,plat:2}` | `Vec<HotSearchGroup>`（domain 已有 HotKeyword/HotSearchGroup DTO） | `search_hot.rs:37/62` |
| **search_default** | 无 | POST `/searchnofocus/v1/search_no_focus_word`；`{clientver:12329}`；body 为精确字节串需原样签名（vip_type:65530,ability:"3",bitmap:2） | `DefaultSearch{promotions,...}`；fallback 不解释为搜索词 | `search_default.rs:49/70` |
| **search_suggest** | keyword 非空 + 4 limit∈[1,100] | GET `/v2/getSearchTip`, router=searchtip.kugou.com | `Suggestions{groups}`；别名 LableName/RecordCount/RecordDatas/HintInfo/Hot/Use | `search_suggest.rs:109/141` |
| **search_lyric** | 二选一 Hash{hash,song_id,duration_ms,all_candidates} / Keywords{...} | GET `https://lyrics.kugou.com/v1/search` Origin=Lyrics；params 含 lrctxt:1,man=all?"yes":"no" | `Vec<Candidate>`；word_timed krctype 1→true；scrollable contenttype 0/1→true；status=404 空→空数组 | `search_lyric.rs:108/144` |

---

## 五、歌曲元数据（5 个）

| 端点 | Query / 校验 | 传输 | convert 要点 / 向量 | 上游 |
| --- | --- | --- | --- | --- |
| **krm_audio** | `album_audio_ids:[]u64` 非空≤100 无 0 无重复 | POST `/kmr/v2/audio` router=openapi kg-tid:238；**按 50 个分块**（>50 报 20010） | `Vec<SongPresentation>`；bpm:f64；__status=1 无 base 跳过 | `krm_audio.rs:133/214` |
| **privilege_lite** | resources:[] 1..100、hash 32hex 去重 | POST `/v2/get_res_privilege/lite` router=media.store.kugou.com；body qualities 9 档 | `Vec<ResourcePrivileges>`；bit_rate=info.bitrate*1000；禁止推断可播放/VIP | `privilege_lite.rs:225/295` |
| **song_climax** | hash 32hex | GET `expendablekmrcdn.../v1/audio_climax/audio` Origin=Climax clear_defaults；headers kg-rc/kg-thash/kg-rec/kg-rf | `Vec<ClimaxSegment>`；毫秒接受数字字符串；data:[{}] 过滤→空 | `song_climax.rs:56/76` |
| **song_ranking** | album_audio_id,page=1,page_size=30；**page/size 不进 params** | GET `/grow/v1/song_ranking/play_page/ranking_info` | `Ranking{info:[]Achievement}`；info.len()==3 | `song_ranking.rs:65/70` |
| **song_ranking_filter** | 同上；**三个都进 params** | GET `/grow/v1/song_ranking/unlock/v2/ranking_filter` | `Ranking{list:[]Achievement}`；list.len()==5 | `song_ranking_filter.rs:59/64` |

---

## 六、共用 util 与 Go 版复用（实施前必读）

1. **解码层**：Go 已有 `domain/jsonutil`（Decode/FromValue/Envelope/DropConsumedKeys），直接复用，禁止手写类型断言；成功判定用 `apierr.Success`。
2. **trans_param 版权/音质映射**：上游 `catalog_rights.rs:118` 被 8+ 端点复用。Go 已有 `domain/discovery.go` 结构但缺 builder → 新增 `catalog.ApplyTrans(raw)`。
3. **音质档组装**：5/6/10 档表驱动，`bit_rate=bps*1000` → 抽 `catalog.QualitySlots(specs)`。
4. **推荐歌曲转换**：`recommendation_song.rs:158` 被 everyday_* 共用 → 抽 `recommend` 包。
5. **概念发现代理管线**：`discovery_cards.rs` → 抽 `discoverycards` 包，3 个薄 wrapper。
6. **provider_extension 保留**：`jsonutil.DropConsumedKeys` + 端点级常量表，映射过的删、未映射的原样保留。
7. **评论 7 端点**：`comment.Fetch` + Resource code 表，wrapper 极薄；`comment_write::submit_resolved` 覆盖 4 个写端点，严禁合成 ID。
8. **hash/时间戳**：抽 `validate.Hash32()` 与 `crypto.TimestampKey()`。
9. **传输层已就绪**：`apiutil/signature.go`（Android/Web/AlbumCover）+ `apiutil/request.go`（Origin/Endpoint/默认参数/x-router）。新端点只声明 Endpoint+body，不重写传输。
10. **注册**：`api.Register(Entry{SnakeName, Upstream:"module/xxx.rs", NewQuery, Handler, OriginHint})`，Op==SnakeName。校验重复模式（分页/hash/count）建议抽 `apivalidate`。
