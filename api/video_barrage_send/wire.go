package video_barrage_send

// videoCode 对齐 video_barrage_send.rs:40：MV 弹幕池的固定 code（协议常量）。
const videoCode = "db3664c219a6e350b00ab08d7f723a79"

// 响应 wire 由 api/barrage 统一持有（对齐 util/comment_write.rs:37-65），
// 本包只固定 MV 弹幕的 code 与错误文案。
