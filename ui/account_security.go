package ui

// 「账号与安全」的界面 view model。
//
// 设备管理、资料编辑与头像更新的界面入口已移除（用户要求设置页不再暴露），
// 这里只保留类型，供 ShellDeps 的注入签名与后续账号页复用；原来的加载/踢线/
// 保存实现随界面一起删除，避免无入口的死代码。

// DeviceSession 是登录设备行的界面 view model（services.LoginDevice 的适配目标）。
// TransportFingerprint 只随行返回给服务层踢线，界面不展示它。
type DeviceSession struct {
	ID                   string
	TransportFingerprint string
	Model                string
	Platform             string
	Location             string
	LoginType            *int64
	ActiveAtSeconds      *uint64
	AppID                *uint32
	ClientVersion        *uint32
	Current              bool
}

// ProfilePatch 是资料编辑提交的差分补丁；nil 表示该字段不变
// （生日/个性签名的空串表示清空）。
type ProfilePatch struct {
	Nickname  *string
	Gender    *uint32
	Birthday  *string
	Signature *string
	Province  *string
	City      *string
}

// AvatarUpdate 是头像更新结果。
type AvatarUpdate struct {
	AvatarURL     string
	ReviewPending bool
}
