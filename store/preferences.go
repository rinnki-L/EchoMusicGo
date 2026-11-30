package store

import "errors"

// errNilStore 是零值 *Store 的统一错误，避免各调用点各写一份。
var errNilStore = errors.New("store: 缺少存储")

// 配置偏好（音量 / 默认音质 / 主题 / 上次页面）走 JSON，理由见
// docs/architecture/06-delivery-plan.md §1.5：体量小、稀疏、需要可手工查看。
// 音质字符串由 services 解释成 domain.Quality，store 不认识 domain。

// PreferencesFile 是偏好的数据集名。
const PreferencesFile = "preferences"

// 偏好缺省值。音量默认满格，音质默认标准档，关闭主窗默认留在托盘。
const (
	defaultVolume      = 1.0
	defaultQuality     = "standard"
	defaultCloseToTray = true
)

// Preferences 是用户可调设置。字段越少越稳定：新增字段时保持零值可解释。
//
// CloseToTray 的零值是 false，但缺省值是 true：零值 Preferences{} 表示
// 「用户显式关掉了」，文件里缺这个键才取缺省值（见 preferencesWire）。
type Preferences struct {
	Volume      float64 `json:"volume"`
	Quality     string  `json:"quality"`
	Theme       string  `json:"theme,omitempty"`
	LastPage    string  `json:"last_page,omitempty"`
	CloseToTray bool    `json:"close_to_tray"`
}

// DefaultPreferences 返回缺省偏好。
func DefaultPreferences() Preferences {
	return Preferences{Volume: defaultVolume, Quality: defaultQuality, CloseToTray: defaultCloseToTray}
}

// preferencesWire 用指针区分「文件里没有这个字段」与「显式写成 0/空串/false」：
// 前者套缺省值，后者尊重用户选择（例如静音 volume=0、关掉关闭到托盘）。
type preferencesWire struct {
	Volume      *float64 `json:"volume"`
	Quality     *string  `json:"quality"`
	Theme       *string  `json:"theme,omitempty"`
	LastPage    *string  `json:"last_page,omitempty"`
	CloseToTray *bool    `json:"close_to_tray,omitempty"`
}

// LoadPreferences 读取偏好；文件不存在时返回缺省值。内容损坏时报错，
// 不静默覆盖用户数据。
func LoadPreferences(st *Store) (Preferences, error) {
	if st == nil {
		return Preferences{}, errNilStore
	}
	var wire preferencesWire
	found, err := st.Read(PreferencesFile, &wire)
	if err != nil {
		return Preferences{}, err
	}
	if !found {
		return DefaultPreferences(), nil
	}
	prefs := DefaultPreferences()
	if wire.Volume != nil {
		prefs.Volume = clampVolume(*wire.Volume)
	}
	if wire.Quality != nil {
		prefs.Quality = *wire.Quality
	}
	if prefs.Quality == "" {
		prefs.Quality = defaultQuality
	}
	if wire.Theme != nil {
		prefs.Theme = *wire.Theme
	}
	if wire.LastPage != nil {
		prefs.LastPage = *wire.LastPage
	}
	if wire.CloseToTray != nil {
		prefs.CloseToTray = *wire.CloseToTray
	}
	return prefs, nil
}

// SavePreferences 原子写入偏好，权限 0644。非法音量收敛到 [0,1]。
func SavePreferences(st *Store, prefs Preferences) error {
	if st == nil {
		return errNilStore
	}
	if prefs.Quality == "" {
		prefs.Quality = defaultQuality
	}
	prefs.Volume = clampVolume(prefs.Volume)
	return st.Write(PreferencesFile, prefs, false)
}

// clampVolume 把音量收敛到 [0,1]；越界值不报错，避免坏配置让播放不可用。
func clampVolume(v float64) float64 {
	switch {
	case v < 0:
		return 0
	case v > 1:
		return 1
	case v != v: // NaN
		return defaultVolume
	default:
		return v
	}
}
