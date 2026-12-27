// Package audioeffect 实现音效目录的共享协议（上游
// crates/echo-api/src/util/audio_effect.rs）。
//
// 音效市场（get_model）、音效师（effects_artist）与耳机型号
// （effects_brand_detail / effects_match）三类目录共用同一份 Effect DTO 与
// 解码/组装逻辑，但各自保留各自的包装层（Brand 列表、Headphone 列表等）。
//
// 本包不注册 operation、不访问网络/时钟，只做纯解码与组装，供各端点包复用。
// 对齐原则（逐字移植，不"顺手优化"）：
//   - sound_urls / vpf_urls 走 urls()：http→https、剔除带凭证的 URL、去重；
//   - 只有上游明确的 privilege / singer_privilege / is_unlocked 限制才置
//     unavailable_reason（response 里的可选授权字段缺失不阻塞）；
//   - icon 走 domain.CoverURL（{size}→240）。
package audioeffect

import (
	"net/url"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Effect 对齐 audio_effect.rs:7-21 的 pub struct Effect（对外 DTO）。
//
// Source / UnavailableReason 在上游是 &'static str vs Option<&'static str>：
// Source 恒有值用 string；UnavailableReason 为 Option 语义用 *string（None→null）。
type Effect struct {
	ID                uint64   `json:"id"`
	Name              string   `json:"name"`
	Author            string   `json:"author"`
	Intro             string   `json:"intro"`
	IconURL           string   `json:"icon_url"`
	Labels            []string `json:"labels"`
	UserCount         *uint64  `json:"user_count"`
	Source            string   `json:"source"`
	SoundURLs         []string `json:"sound_urls"`
	VPFURLs           []string `json:"vpf_urls"`
	FileSize          *uint64  `json:"file_size"`
	UnavailableReason *string  `json:"unavailable_reason"`
}

// Sound 对齐 audio_effect.rs:22-37 的 pub struct Sound（wire）。
type Sound struct {
	ID        uint64   `json:"id"`
	Name      string   `json:"name"`
	Sound     string   `json:"sound"`
	SoundBK   []string `json:"sound_bk"`
	VPF       string   `json:"vpf"`
	VPFBK     []string `json:"vpf_bk"`
	Privilege *uint32  `json:"privilege"`
}

// CatalogRow 对齐 audio_effect.rs:38-57 的 CatalogRow，其中 flatten 的 Sound
// 在 Go 里逐字段展开（jsonutil 不支持 serde flatten）。
type CatalogRow struct {
	ID              uint64   `json:"id"`
	Name            string   `json:"name"`
	Sound           string   `json:"sound"`
	SoundBK         []string `json:"sound_bk"`
	VPF             string   `json:"vpf"`
	VPFBK           []string `json:"vpf_bk"`
	Privilege       *uint32  `json:"privilege"`
	Author          string   `json:"author"`
	Intro           string   `json:"intro"`
	IconURL         string   `json:"icon_url"`
	Label           []string `json:"label"`
	UserCount       *uint64  `json:"user_count"`
	Filesize        *uint64  `json:"filesize"`
	SingerPrivilege *uint32  `json:"singer_privilege"`
}

// Headphone 对齐 audio_effect.rs:58-67 的 pub struct Headphone（wire）。
type Headphone struct {
	Model      string  `json:"model"`
	ModelIcon  string  `json:"model_icon"`
	IsUnlocked *uint32 `json:"is_unlocked"`
	Sound      Sound   `json:"sound"`
}

// CatalogWire 对齐 audio_effect.rs:120-131 的 CatalogWire：音效市场/音效师
// 响应把 total 与 data 直接放在顶层（不是嵌套在 data 里）。
type CatalogWire struct {
	Status  uint32       `json:"status"`
	Errcode int64        `json:"errcode"`
	Total   *uint64      `json:"total"`
	Data    []CatalogRow `json:"data"`
}

const (
	// msgPrivileged 对齐 audio_effect.rs:112 的授权受限文案。
	msgPrivileged = "此音效需要上游授权，暂不支持下载"
	// msgLocked 对齐 audio_effect.rs:135 的耳机未解锁文案。
	msgLocked = "此耳机音效尚未解锁"
	// headphoneIntro 对齐 audio_effect.rs:130 的耳机调校说明。
	headphoneIntro = "针对对应耳机型号调校，请选择与你的设备一致的型号。"
)

// Paging 对齐 audio_effect.rs:158-162：page==0、size==0 或 size>50 均无效。
func Paging(page, size uint32) error {
	if page == 0 || size == 0 || size > 50 {
		return apierr.New(apierr.KindInput, "音效分页无效")
	}
	return nil
}

// image 对齐 audio_effect.rs:69-71：icon 模板替换 {size}→240。
func image(s string) string {
	return domain.CoverURL(s)
}

// urls 对齐 audio_effect.rs:72-88：备份在前、主链在后；http 升 https；
// 只保留 https、无凭证的 URL，去重后返回（永不返回 nil，保底空 slice）。
func urls(backups []string, primary string) []string {
	out := make([]string, 0, len(backups)+1)
	appendURL := func(raw string) {
		u, err := url.Parse(raw)
		if err != nil {
			return
		}
		if u.Scheme == "http" {
			u.Scheme = "https"
		}
		// 上游：scheme==https && username 空 && password 无。
		if u.Scheme != "https" || u.User != nil || u.Host == "" {
			return
		}
		value := u.String()
		for _, existing := range out {
			if existing == value {
				return
			}
		}
		out = append(out, value)
	}
	for _, raw := range backups {
		appendURL(raw)
	}
	appendURL(primary)
	return out
}

// strPtr 返回 &s（对齐 Option<&'static str> 的 Some 分支）。
func strPtr(s string) *string { return &s }

// base 对齐 audio_effect.rs:89-118 的 base()：填充公共字段并据 privilege 设置
// 授权受限文案。音效师/市场随后覆盖 author/intro/icon/labels/user_count/filesize。
func base(sound Sound, source string) Effect {
	labels := make([]string, 0)
	e := Effect{
		ID:                sound.ID,
		Name:              sound.Name,
		Author:            "",
		Intro:             "",
		IconURL:           "",
		Labels:            labels,
		UserCount:         nil,
		Source:            source,
		SoundURLs:         urls(sound.SoundBK, sound.Sound),
		VPFURLs:           urls(sound.VPFBK, sound.VPF),
		FileSize:          nil,
		UnavailableReason: nil,
	}
	if sound.Privilege != nil && *sound.Privilege > 0 {
		e.UnavailableReason = strPtr(msgPrivileged)
	}
	return e
}

// Catalog 对齐 audio_effect.rs:119-129 的 catalog()：在 base 之上补全音效师/
// 市场行的作者、介绍、图标、标签、使用人数与文件大小；singer_privilege 触发
// 授权受限文案。
func Catalog(row CatalogRow, source string) Effect {
	sound := Sound{
		ID:        row.ID,
		Name:      row.Name,
		Sound:     row.Sound,
		SoundBK:   row.SoundBK,
		VPF:       row.VPF,
		VPFBK:     row.VPFBK,
		Privilege: row.Privilege,
	}
	e := base(sound, source)
	e.Author = row.Author
	e.Intro = row.Intro
	e.IconURL = image(row.IconURL)
	if row.Label != nil {
		e.Labels = row.Label
	}
	e.UserCount = row.UserCount
	e.FileSize = row.Filesize
	if row.SingerPrivilege != nil && *row.SingerPrivilege > 0 {
		e.UnavailableReason = strPtr(msgPrivileged)
	}
	return e
}

// HeadphoneEffect 对齐 audio_effect.rs:130-140 的 headphone()：耳机型号行用
// model/model_icon 覆盖 name/icon，intro 固定，is_unlocked!=1 触发未解锁文案。
func HeadphoneEffect(row Headphone) Effect {
	e := base(row.Sound, "headphone")
	e.Name = row.Model
	e.IconURL = image(row.ModelIcon)
	e.Intro = headphoneIntro
	if row.IsUnlocked != nil && *row.IsUnlocked != 1 {
		e.UnavailableReason = strPtr(msgLocked)
	}
	return e
}

// CatalogPage 对齐 audio_effect.rs:141-156 的 catalog_page()：解码顶层
// {status,errcode,total,data[]}，校验业务成功，逐行组装为分页 DTO。
func CatalogPage(bytes []byte, page, size uint32, source string) (domain.Page[Effect], error) {
	var wire CatalogWire
	if err := jsonutil.Decode(bytes, &wire); err != nil {
		return domain.Page[Effect]{}, apierr.Decode()
	}
	if failure := apierr.Success(wire.Status, wire.Errcode); failure != nil {
		return domain.Page[Effect]{}, failure
	}
	items := make([]Effect, 0, len(wire.Data))
	for _, row := range wire.Data {
		items = append(items, Catalog(row, source))
	}
	p, s := page, size
	return domain.Page[Effect]{
		Page:     &p,
		PageSize: &s,
		Total:    wire.Total,
		Items:    items,
	}, nil
}
