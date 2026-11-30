package song_barrage_send

// commentCode 对齐 song_barrage_send.rs:55：写入歌曲弹幕池时固定 code，
// 与 song_barrage 列表的 code 相同。
const commentCode = "articulossong"

// 响应 wire 由 api/barrage 统一持有（对齐 util/comment_write.rs:37-65），
// 本包只固定歌曲弹幕的 code 与错误文案。
