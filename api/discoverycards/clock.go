package discoverycards

import (
	"net/url"
	"time"
)

// nowFunc 是可注入的 unix 秒时钟（对齐 request::unix_seconds）；测试可替换。
var nowFunc = func() uint64 { return uint64(time.Now().Unix()) }

func nowUnix() uint64 { return nowFunc() }

// queryEscape 与 url.QueryEscape 同义（空格 → '+'），与上游 form_urlencoded 一致。
func queryEscape(s string) string { return url.QueryEscape(s) }
