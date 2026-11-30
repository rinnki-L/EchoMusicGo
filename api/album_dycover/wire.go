// Package album_dycover 对应上游 module/album_dycover.rs（动态专辑封面 CDN）。
//
// 响应在 data[] 里嵌套多层 Option（album_dycover.rs:14-41）。这里刻意不建
// 反射 wire 结构：列表元素位置会把 strict 传播到子字段（见 jsonutil.assignStruct），
// 与上游 response::optional「坏值→None、不连坐」不同。改为对 data 原文按字段
// 做 optional 语义解析，保证一行坏值只丢该字段。
package album_dycover
