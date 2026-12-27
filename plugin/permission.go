// Package plugin 实现本仓库的第三方插件模型：声明式清单（manifest）+ 本地安装/
// 卸载/启停生命周期 + 权限声明与授权 + 页面/渲染页/设置/播放栏四类扩展点。
//
// 本机是纯 Go + MyGo（无 cgo、无 webview），并且要跨平台分发。Go 的进程内插件
// 机制（plugin.Open，buildmode=plugin）只在 Linux/macOS/FreeBSD 可用，要求插件与
// 宿主用「完全相同的 Go 工具链和依赖版本」构建，无法卸载，插件 panic 会带崩宿主。
// 因此本包不加载任意第三方 Go 代码：插件是**声明式数据**（JSON 清单），由宿主
// 解释渲染，天然没有代码执行面。若插件确实需要携带代码，唯一受控通道是
// runtime.go 的**子进程**执行（显式授予 process.execute 权限才可运行），详见
// docs/architecture/15-plugins.md。
package plugin

// Permission 是一项插件能力声明。插件必须在 manifest 里逐项声明；用户逐项
// 授权后，依赖该能力的扩展点/动作才会生效。权限字符串是稳定契约，不要改名。
type Permission string

const (
	// PermReadLibrary 只读访问本机资料库（歌单/曲目/播放历史）。
	PermReadLibrary Permission = "read:library"
	// PermWriteLibrary 修改本机资料库或云端歌单（增删曲目、收藏等）。
	PermWriteLibrary Permission = "write:library"
	// PermPlayback 控制播放（播放/暂停/切歌/入队）。
	PermPlayback Permission = "playback"
	// PermNetwork 发起网络请求。
	PermNetwork Permission = "network"
	// PermSettings 读写应用设置。
	PermSettings Permission = "settings"
	// PermFilesystem 读写插件数据目录以外的本机文件。
	PermFilesystem Permission = "filesystem"
	// PermStorage 读写插件自己的私有数据目录（不与资料库或其他插件共享）。
	PermStorage Permission = "storage"
	// PermProcess 以子进程方式运行插件自带的可执行文件（高风险）。
	PermProcess Permission = "process.execute"
)

// RiskLevel 是权限的风险等级，驱动授权 UI 的配色与文案。
type RiskLevel int

const (
	RiskLow RiskLevel = iota
	RiskMedium
	RiskHigh
)

// String 返回风险等级的中文名。
func (r RiskLevel) String() string {
	switch r {
	case RiskHigh:
		return "高风险"
	case RiskMedium:
		return "中风险"
	default:
		return "低风险"
	}
}

// PermissionInfo 描述一项权限的展示信息。
type PermissionInfo struct {
	ID          Permission
	Label       string
	Description string
	Risk        RiskLevel
}

// permissionTable 是全部已知权限的唯一事实源。顺序即授权 UI 的展示顺序。
var permissionTable = []PermissionInfo{
	{PermReadLibrary, "读取资料库", "读取本机歌单、曲目与播放历史", RiskLow},
	{PermWriteLibrary, "修改资料库", "新增/删除歌单曲目、收藏等写操作", RiskMedium},
	{PermPlayback, "控制播放", "播放、暂停、切歌与入队", RiskLow},
	{PermNetwork, "网络访问", "向互联网发起请求", RiskMedium},
	{PermSettings, "读写设置", "读取或修改应用设置项", RiskLow},
	{PermFilesystem, "访问文件", "读写插件目录以外的本机文件", RiskHigh},
	{PermStorage, "插件存储", "读写插件专属的本地数据存储", RiskLow},
	{PermProcess, "运行程序", "以子进程运行插件自带的可执行文件", RiskHigh},
}

// LookupPermission 按字符串查权限信息；未知权限返回 ok=false。
func LookupPermission(p string) (PermissionInfo, bool) {
	for _, info := range permissionTable {
		if string(info.ID) == p {
			return info, true
		}
	}
	return PermissionInfo{}, false
}

// AllPermissions 返回全部权限（副本），用于文档与授权说明。
func AllPermissions() []PermissionInfo {
	out := make([]PermissionInfo, len(permissionTable))
	copy(out, permissionTable)
	return out
}
