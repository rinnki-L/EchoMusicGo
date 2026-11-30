# 07 · L1-P0 端点契约卡片（16 个）

> 从上游 `crates/echo-api/src/module/*.rs` 实测提取，供子代理实施 L1-P0 时直接引用。
> 基准 commit `470c938`(v0.1.10)。每个端点按 `02-endpoint-template.md` 四件套落地。
>
> **重要纠正（2026-11-30）**：上游 `client.request(identity, path, router, ...)` 的第三形参是 **router**（写入 `x-router` 头），host 恒由 `Origin::Gateway→baseURL` 决定（`request.rs:338-356,594-617`），**没有 host 形参**。本文早期写的 `host=` 实为 router 值，已按源码纠正；Go 版统一用 `Endpoint.Router`，无 `Endpoint.Host`。
>
> 通用纪律：
> - 成功判定 `status==1 && error_code==0`（`request.rs:1032-1038`）；歌词例外 `status==200`。
> - 默认注入参数 `appid=3116, clientver=11440, clienttime, dfid, mid, uuid=-` + 签名（`request.rs:524-563`）。
> - 数字字符串精确解码（jsonutil），可选字段宽容，列表 null→空。
> - Origin→host：`util/request.rs:596-616`；router 走 `x-router` 头（`:638-640`）。

---

## 1. login_qr_key — 二维码 key
- **Query**：无。
- **传输**：`Origin::QrLogin` / GET `/v2/qrcode`。params：`appid=1001,type=1,plat=4,qrcode_txt=<h5 url>,srcappid=2919`（`:40-50`，注意 appid=1001≠默认 3116）。匿名快照（清空 userid/token）。
- **convert**：`WireSession{qrcode,qrcode_img}` → `QrLoginSession{key,image_data_url}`（`domain.rs:208-211`）。`:16-25`
- **测试**：`contracts.rs:1430-1433`（key 固定值、image_data_url 前缀 `data:image/png;base64,`）。

## 2. login_qr_check — 二维码轮询
- **Query**：`{key:string}`，校验 trim 非空且 ≤4096（`:72-74`）。
- **传输**：`Origin::QrLogin` / GET `/v2/get_userinfo_qrcode`。params：`appid=3116,srcappid=2919,plat=4,qrcode=<key>,dev=<device_name>`（`:88-94`）。
- **convert**：status `0→Expired,1→Waiting,2→Scanned,4→Authorized`（解析 userid/token/nickname/pic，userid==0 或 token 空→authentication）；其他→business（`:30-66`）。DTO `QrLoginStatus{state,authorization?}`（`domain.rs:214-235`）。
- **测试**：`contracts.rs:1434-1474`（waiting/expired/scanned/authorized/userid=900001/未知 status=3→business）。

## 3. login_token — token 登录
- **Query**：无；前置校验 userid/token/guid/mac/device_name 齐全（`:63-70`）。
- **传输**：router=`login.user.kugou.com`（x-router 头，host 仍为 gateway） / POST `/v5/login_by_token`（`:94-103`，走 client.request 非 Origin）。
- **body**（`:71-92`）：`{dfid,p3,plat:1,t1,t2,t3:"MCww...",pk,params,userid,clienttime_ms,dev}`；p3/t1/t2 用 AES-256-CBC 加密，KEY/IV 常量见 `:115-120`。
- **convert**（`:32-61`）：error_code==20017→authentication；校验 userid==expected；`decrypt_credentials` → `AccountSession`（`domain.rs:188-195`）。
- **测试**：`contracts.rs:1385-1427`。

## 4. login_cellphone — 验证码登录
- **Query**：`{mobile,code,user_id?}`，校验 11 位手机号/1 开头、code 非空≤32、user_id≠Some(0)（`:19-21,153-159`）。
- **传输**：`Origin::LoginRetry` / POST `/v7/login_by_verifycode`；headers `support-calm=1`, `User-Agent=Android16-...`（`:179-188`）。
- **body**（`:164-173`）：`login_parameter_envelope({mobile,code},ts)` + `login_protocol::proofs` + `cloudlist::keyed_time(ts)` + 脱敏 mobile。
- **convert**（`:124-147`）：error_code==34175→选号候选；否则 `authorization()`（`domain.rs:199-206`）。
- **测试**：`login_source_branches.rs:48-99`。

## 5. captcha_sent — 发送验证码
- **Query**：`{mobile}`，复用手机号校验（`:23-25`）。
- **传输**：router=`login.user.kugou.com`（x-router 头，host 仍为 gateway） / POST `/v7/send_mobile_code`（`:34-44`）。匿名快照且 **dfid="-"**（`:27-31`）。
- **body**：`{"businessid":5,"mobile":<query.mobile>,"plat":3}`。
- **convert**：`AckEnvelope`→`{"sent":true}`（`:13-17`）。

## 6. login — 密码登录
- **Query**：`{username,password,code}`，校验非空≤256、code≤128（`:141-149`）。敏感字段不 Debug/Serialize。
- **传输**：router=`login.user.kugou.com`（x-router 头，host 仍为 gateway） / POST `/v9/login_by_pwd`（`:174-186`）。
- **body**（`:155-173`）：`login_parameter_envelope({pwd,code,clienttime_ms},ts)` + T1/T2/T3 常量（`:189-191`）。
- **convert**（`:117-135`）：失败时从 data/error/message/msg 找 ≤1024 字符串覆盖 message（禁止展示对象/凭证）；成功走 `authorization()`。
- **测试**：`contracts.rs:1327-1346`（challenge 来自 ssa-code 头，error_code=20028）。

## 7. user_detail — 用户详情
- **Query**：无；要求 userid≠0 && token 非空（`:126-128`）。
- **传输**：router=`usercenter.kugou.com`（x-router 头） / POST `/v3/get_my_info` / params `plat=1`（`:140-149`）。
- **body**（`:129-139`）：`{visit_time,usertype:1,p:crypto::user_portrait({token,clienttime}),userid}`。
- **convert**（`:80-124`）：`status==0 && error_code==20018`→authentication；`loc→ip_location,hvisitors→visitors,p_grade→grade`；`singer = singer_status==1 || is_star==1`；三组 auth_info→`identity_labels`。DTO `Profile`（`domain.rs:143-162`）。
- **测试**：`contracts.rs:1292-1309`（字符串"9"→visitors=Some(9)）、`1805-1835`（talent_bits 容错）。

## 8. user_info — 用户身份标签
- **Query**：无；要求已登录（`:55-57`）。
- **传输**：router=`relation.user.kugou.com`（x-router 头） / POST `/v1/get_my_userinfo`（`:67-76`）。
- **body**（`:58-66`）：`p=user_portrait({clienttime_ms,token})` + `key=md5(timestampKeySecret + {time})` 小写 hex（`:62-65`）。`timestampKeySecret` 是 `apiutil/timestamp.go` 的 41 字符常量，**等于 `"3116" + saltAndroid + "11440"`**：用 Python 读 `util/cloudlist.rs:54` 的原始字节，`format!` 里是 47 字符字面量 = `"3116"` + 32 字符盐 + `"11440{time}"`，中间 32 字符与 `saltAndroid` 逐字节相同；因此 `md5("3116"+salt+"11440"+time)` 这个旧写法是对的，**不是**"单盐值直接拼 time"。本文不贴常量字面量，一律用「变量名 + 字符数 + 上游 file:line」描述（依 `util/cloudlist.rs:54` 原始字节与 `apiutil/signature.go`/`timestamp.go` 比对修正，原写"单占位符前缀直接拼 time，不拼 3116/11440"）
- **convert**（`:42-53`）：白名单 4 字段 `{student_status,student_school,student_expire_time,tags}`；`tags` 经 `identity_labels` 按 `,，、;；\n` 切分 trim 去重保序。DTO `UserIdentity`（`domain.rs:24-30`）。
- **测试**：`contracts.rs:1528-1548`（序列化只 4 字段、无 phone/token）、模块单测 `user_info.rs:80-90`。

## 9. user_vip_detail — 会员信息
- **Query**：无；要求已登录（`:151-153`）。
- **传输**：`Endpoint{Origin::Vip,path:"/v1/get_union_vip",GET,params:{busi_type:"concept"}}`（`:154-167`）。
- **convert**（`:99-139`）：`is_vip→active=boolean(code)`, `is_paid_vip→paid`, `y_type→year_code`, `vip_limit_quota.total→daily_quota`；`expiry()` 把 `YYYY-MM-DD HH:MM:SS` 第 10 位空格换 T，不校验日历（非法日期仍 ok）。DTO `Memberships`（`domain.rs:83-98`）。
- **测试**：`contracts.rs:1550-1586`（非法 is_vip=2 仍 ok、非法日期仍 ok）。

## 10. lyric — 歌词下载
- **Query**：`{id,accesskey}`，两者非空（`:58-60`）。
- **传输**：`Origin::Lyrics` / GET `/download`。params：`ver=1,client=android,id,accesskey,fmt=krc,charset=utf8`（`:69-76`）。
- **convert**（`:31-52`）：`decode_envelope(bytes,"error_code")`，要求 `status==200 && error_code==0`；`contenttype 0→krc,1→lrc,2→text`，其他→unsupported；content>4MiB→resource_limit。**只透传 base64 文档，不解析 KRC/LRC**。DTO `DownloadedLyrics{format,encoding:"base64",content}`（`:25-30`）。
- **测试**：模块单测 `lyric.rs:85-117`（三种 contenttype 固定断言）。

## 11. user_playlist — 我的歌单
- **Query**：`{page,page_size}`，校验 page≠0 && 1≤page_size≤200；要求已登录（`:231-236`）。
- **传输**：router=`cloudlist.service.kugou.com`（x-router 头） / POST `/v7/get_all_list`；params `plat=1,userid,token`（`:245-258`）。
- **body**：`{userid,token,total_ver:979,type:2,page,pagesize}`（`:217-244`）。
- **convert**（`:144-216`）：error_code==20017→authentication；info null→空数组；`kind` 由 type:0→Owned/1→Collected/其他→Unknown；`total` 取 `list_count`（**不加 collection_count**）。DTO `UserPlaylists`（`:127-134`）。
- **测试**：`contracts.rs:530-559`（total=32,collection_count=28,items=32）。

## 12. playlist_detail — 歌单详情
- **Query**：`{global_ids:[]string}`，非空≤100，每个 id 非空≤256 且不含逗号（`:173-181`）。
- **传输**：router=`pubsongs.kugou.com`（x-router 头） / POST `/v3/get_list_info`（`:193-202`）。
- **body**：`{data:[{global_collection_id:id}...],userid,token}`（`:158-192`）。
- **convert**（`:107-157`）：data==`{}`→空 vec；DTO `Vec<PlaylistDetail>`（`:61-89`）。**creator_list_id 是只读身份，不是可变 listid**。
- **测试**：覆盖薄弱（无独立固定向量），需自造样本。

## 13. playlist_track_all_new — 云歌单曲目
- **Query**：`{cloud_list_id:u64,page,page_size}`，校验 id≠0,page≠0,1≤page_size≤300；需登录（`:223-228`）。
- **传输**：router=`cloudlist.service.kugou.com`（x-router 头） / POST `/v4/get_list_all_file_v3`（`:240-249`）。
- **body**：`{listid,userid,type:0,page,pagesize,area_code:1,allplatform:1,show_cover:1,token}`（`:206-239`）。
- **convert**（`:96-205`）：error_code==20017→authentication；30+ key ALLOWLIST 白名单解码；`privilege` 用 `media_privilege`（**与公开歌单不同**）；DTO `CloudPlaylistTracks`（`:73-88`）。
- **测试**：`contracts.rs:741-790,2182-2261`。

## 14. playlist_track_all — 公开歌单曲目
- **Query**：`{global_id,page,page_size}`，校验 page≠0,1≤page_size≤200,id 非空≤256（`:134-140`）。**不需登录**。
- **传输**：GET `/pubsongs/v2/get_other_list_file_nofilt`（`:158-167`）。
- **params**：`area_code=1,begin_idx=(page-1)*page_size,plat=1,type=1,mode=1,personal_switch=1,extend_fields=abtags,hot_cmt,popularization,pagesize,global_collection_id`（`:141-157`）。
- **convert**（`:78-128`）：`timelen` 即毫秒（无偏移）；title 去 ` artist - ` 前缀与扩展名，artists 用 display_artists；DTO `Page<PublicPlaylistTrack>`（`:63-70`）。
- **测试**：`contracts.rs:585-625`（duration=342047,title="以父之名"）。

## 15. get_verify_info — 验证配置
- **Query**：`{event_id}`，trim 非空≤4096（`:98-100`）。
- **传输**：POST `/verifyservice/v3/get_verify_info`（`:102-113`）。
- **body**：`{eventid,userid,platid:2,rtype:1,wasm:1,i:"",sid:"",edt:""}`。
- **convert**（`:42-92`）：provider 32→sms,34→real_name,36→bind_phone,38→login,51→account_risk；url 前缀 `KGCodeTX|`→tencent；vendor 从 url 前缀大写映射（KGCODETX→TX 等）；DTO `VerificationConfiguration`（`domain.rs:6-18`）。
- **测试**：`contracts.rs:1349-1372`、`login_source_branches.rs:126-156`。

## 16. user_verify — 播放授权
- **Query**：无。
- **传输**：`Endpoint{Origin::Gateway,path:"/v1/user_verify",router:"trackercdngz.kugou.com",GET,params:{module_id:"51"}}`（`:59-71`，x-router 指向 tracker）。
- **convert**（`:21-54`）：`status==0&&error_code==35005`→authentication 附诊断；其他失败覆盖 message="获取歌曲播放授权失败"；`auth` 必须非空字符串；DTO `UserAuthorization{valid:bool(=valid==Some(1)),authorization}`（`:16-20`）。
- **测试**：`protocol.rs:36-68`（auth 为 ""/"  "/数字/对象均 err）。

---

## 共用 util（Go 版提取复用，避免重复）

| 共用设施 | 上游 | 复用于 | Go 落点 |
| --- | --- | --- | --- |
| `login_parameter_envelope` / `aes256_hex` / `decrypt_credentials` | `util/crypto.rs:205-228,253-270` | login/login_cellphone/login_token | `apiutil/crypto.go` |
| `login_protocol::proofs` | `util/login_protocol.rs:6-26` | login_cellphone | `apiutil` 或 `services/auth` |
| `cloudlist::keyed_time` = MD5(`timestampKeySecret` + `{time}`)，常量 41 字符 = `"3116" + saltAndroid + "11440"` | `util/cloudlist.rs:51-56` | login_cellphone, user_info, user_protocol（**三处重复**） | 抽成 `TimestampKey(time)` 单一 helper，常量与上游逐字节一致（随源码落库，不需注入） |
| `crypto::user_portrait` | `util/crypto.rs:80` | user_detail, user_info | `apiutil/crypto.go` |
| `identity_labels` | `module/user_info.rs:32-41` | user_detail, user_info | `services/user` 共享解析 |
| `playlist_song::{Facts,Metadata,display_title,display_artists}` | `util/playlist_song.rs:13-83` | 两个 track 端点（**最大复用块**） | `services` 或 `apiutil` 共享转换 |
| `domain::cover_url` | `domain.rs:182-184` | user_playlist/playlist_detail/track×2 | `apiutil` 小函数 |
| `numeric::boolean` | `util/numeric.rs` | user_playlist/detail/vip | 统一 0/1→bool |

**易踩坑**：`login_token` 的 t1/t2（aes256_hex 常量组合）与 `login_protocol::proofs` 的 t1（`"|{time}"`）不同，勿合并。
