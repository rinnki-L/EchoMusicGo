package comment_music_classify

// 本端点为薄 wrapper：请求装配与响应解码全部由 api/comment.Fetch 完成，
// 本包不含独立 Convert（comment 的 convertPage 是共享底座内部纯函数）。
// 见 02-endpoint-template.md 的"多变体子操作"变体。
