package ui

// 设置 →「账号与安全」区块：登录设备管理（列表 + 踢下线二次确认）、
// 资料编辑（昵称/个性签名/生日）与头像更新入口。
//
// 三态纪律与其他页一致：loading / empty / error / unavailable 显式区分。
// 所有网络调用都在 goroutine 里跑，结果经注入的 update 回主线程；每类操作
// 带自己的请求代号，迟到的响应被丢弃。
//
// 头像上传（user_avatar_upload）在服务层固定返回 KindUnsupported 时，
// 这里显示「当前环境不支持」，不把未上传的东西说成已更新。

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/apierr"
)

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

// ensureAccountSecurity 在登录后、第一次进入设置页时加载设备列表。
func (s *Shell) ensureAccountSecurity() {
	if !s.loggedIn {
		return
	}
	if s.deviceState == stateIdle {
		s.loadAccountSecurity()
	}
}

// loadAccountSecurity 进入加载态并异步拉取登录设备。
func (s *Shell) loadAccountSecurity() {
	s.deviceGen++
	gen := s.deviceGen
	s.deviceErr = ""
	s.deviceKickConfirm = ""
	if s.deps.DeviceSessions == nil {
		s.deviceState = stateUnavailable
		s.deviceErr = "未接入登录设备服务"
		return
	}
	s.deviceState = stateLoading
	fetch := s.deps.DeviceSessions
	go func() {
		rows, err := fetch(context.Background())
		s.update(func() { s.applyAccountDevices(gen, rows, err) })
	}()
}

func (s *Shell) applyAccountDevices(gen uint64, rows []DeviceSession, err error) {
	if gen != s.deviceGen {
		return
	}
	if err != nil {
		log.Printf("ui: 登录设备加载失败: %v", err)
		s.deviceState = stateError
		s.deviceErr = briefReason(err)
		return
	}
	s.devices = rows
	if len(rows) == 0 {
		s.deviceState = stateEmpty
		return
	}
	s.deviceState = stateLoaded
}

// requestKickDevice 把踢下线切到二次确认态（不直接请求）。
func (s *Shell) requestKickDevice(id string) {
	s.deviceKickConfirm = id
	s.refresh()
}

// cancelKickDevice 取消踢下线。
func (s *Shell) cancelKickDevice() {
	s.deviceKickConfirm = ""
	s.refresh()
}

// kickDevice 在二次确认后真正踢出设备；成功后本地移除该行（服务端已确认）。
func (s *Shell) kickDevice(id string) {
	if s.deviceKickBusy {
		return
	}
	s.deviceKickConfirm = ""
	if s.deps.KickDevice == nil {
		s.notice = "未接入设备管理服务"
		return
	}
	device, ok := s.findDevice(id)
	if !ok {
		s.notice = "设备不存在，请刷新列表"
		return
	}
	s.deviceGen++
	gen := s.deviceGen
	s.deviceKickBusy = true
	kick := s.deps.KickDevice
	go func() {
		err := kick(context.Background(), device)
		s.update(func() { s.applyKickDevice(gen, id, err) })
	}()
}

func (s *Shell) applyKickDevice(gen uint64, id string, err error) {
	if gen != s.deviceGen {
		return
	}
	s.deviceKickBusy = false
	if err != nil {
		log.Printf("ui: 踢出登录设备失败: %v", err)
		s.notice = "踢出设备失败：" + briefReason(err)
		s.refresh()
		return
	}
	kept := s.devices[:0]
	for _, device := range s.devices {
		if device.ID != id {
			kept = append(kept, device)
		}
	}
	s.devices = kept
	if len(s.devices) == 0 {
		s.deviceState = stateEmpty
	}
	s.notice = "已登出该设备"
	s.refresh()
}

func (s *Shell) findDevice(id string) (DeviceSession, bool) {
	for _, device := range s.devices {
		if device.ID == id {
			return device, true
		}
	}
	return DeviceSession{}, false
}

// saveProfile 提交资料编辑。只发送填写了内容的字段；全空直接提示，不发请求。
func (s *Shell) saveProfile() {
	if s.profileBusy {
		return
	}
	if s.deps.UpdateProfile == nil {
		s.notice = "未接入资料编辑服务"
		return
	}
	patch := ProfilePatch{}
	if nickname := strings.TrimSpace(s.profileName); nickname != "" {
		patch.Nickname = &nickname
	}
	if signature := strings.TrimSpace(s.profileSignature); signature != "" {
		patch.Signature = &signature
	}
	if birthday := strings.TrimSpace(s.profileBirthday); birthday != "" {
		patch.Birthday = &birthday
	}
	if patch.Nickname == nil && patch.Signature == nil && patch.Birthday == nil {
		s.notice = "请先填写要修改的昵称、个性签名或生日"
		return
	}
	s.profileGen++
	gen := s.profileGen
	s.profileBusy = true
	save := s.deps.UpdateProfile
	go func() {
		err := save(context.Background(), patch)
		s.update(func() { s.applyProfileSaved(gen, patch.Nickname, err) })
	}()
}

func (s *Shell) applyProfileSaved(gen uint64, nickname *string, err error) {
	if gen != s.profileGen {
		return
	}
	s.profileBusy = false
	if err != nil {
		log.Printf("ui: 资料更新失败: %v", err)
		s.notice = "资料更新失败：" + briefReason(err)
		s.refresh()
		return
	}
	if nickname != nil {
		s.nickname = *nickname
		if s.accountInfo != nil {
			s.accountInfo.Nickname = *nickname
		}
	}
	s.profileName, s.profileSignature, s.profileBirthday = "", "", ""
	s.notice = "资料已更新"
	s.refresh()
}

// uploadAvatar 上传本地图片并把返回的文件名设为头像（两个端点串起来）。
func (s *Shell) uploadAvatar() {
	if s.avatarBusy {
		return
	}
	if s.deps.UploadAvatar == nil || s.deps.UpdateAvatar == nil {
		s.notice = "未接入头像服务"
		return
	}
	path := strings.TrimSpace(s.avatarPath)
	if path == "" {
		s.notice = "请填写头像图片路径"
		return
	}
	s.avatarGen++
	gen := s.avatarGen
	s.avatarBusy = true
	upload, update := s.deps.UploadAvatar, s.deps.UpdateAvatar
	go func() {
		file, err := upload(context.Background(), path)
		if err != nil {
			s.update(func() { s.applyAvatarUpdated(gen, nil, err) })
			return
		}
		result, err := update(context.Background(), file)
		s.update(func() { s.applyAvatarUpdated(gen, &result, err) })
	}()
}

// updateAvatarFromFile 用已上传的文件名更新头像（不重新上传）。
func (s *Shell) updateAvatarFromFile() {
	if s.avatarBusy {
		return
	}
	if s.deps.UpdateAvatar == nil {
		s.notice = "未接入头像服务"
		return
	}
	file := strings.TrimSpace(s.avatarFile)
	if file == "" {
		s.notice = "请填写已上传的头像文件名"
		return
	}
	s.avatarGen++
	gen := s.avatarGen
	s.avatarBusy = true
	update := s.deps.UpdateAvatar
	go func() {
		result, err := update(context.Background(), file)
		s.update(func() { s.applyAvatarUpdated(gen, &result, err) })
	}()
}

func (s *Shell) applyAvatarUpdated(gen uint64, update *AvatarUpdate, err error) {
	if gen != s.avatarGen {
		return
	}
	s.avatarBusy = false
	if err != nil {
		// 上传传输未接入：如实说明，不把「没做」说成「已更新」。
		if apiErr, ok := err.(*apierr.ApiError); ok && apiErr.Kind == apierr.KindUnsupported {
			log.Printf("ui: 头像上传不可用: %v", err)
			s.notice = "当前环境不支持图片上传（传输能力未接入）"
			s.refresh()
			return
		}
		log.Printf("ui: 更新头像失败: %v", err)
		s.notice = "头像更新失败：" + briefReason(err)
		s.refresh()
		return
	}
	if update == nil {
		s.notice = "头像更新未返回结果"
		s.refresh()
		return
	}
	if update.AvatarURL != "" {
		s.avatarURL = update.AvatarURL
	}
	s.avatarPath, s.avatarFile = "", ""
	if update.ReviewPending {
		s.notice = "头像已提交，等待平台审核后生效"
	} else {
		s.notice = "头像已更新"
	}
	s.refresh()
}

// hasAccountSecurityDeps 报告是否接入了任一账号安全依赖。
func (s *Shell) hasAccountSecurityDeps() bool {
	return s.deps.DeviceSessions != nil || s.deps.KickDevice != nil ||
		s.deps.UpdateProfile != nil || s.deps.UploadAvatar != nil ||
		s.deps.UpdateAvatar != nil
}

// accountSecuritySection 只在接线层提供了任一账号安全依赖时渲染，
// 避免出现点不动的假入口。
func (s *Shell) accountSecuritySection(c *ui.Context, t *ui.Theme) {
	if !s.hasAccountSecurityDeps() {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "账号与安全").FontSize(SectionSize).Bold()
		if !s.loggedIn {
			ui.Text(c, "登录后可管理登录设备、修改资料与头像。").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			return
		}
		s.deviceBlock(c, t)
		if s.deps.UpdateProfile != nil {
			s.profileBlock(c, t)
		}
		if s.deps.UpdateAvatar != nil || s.deps.UploadAvatar != nil {
			s.avatarBlock(c, t)
		}
	})
}

func (s *Shell) deviceBlock(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "登录设备").FontSize(BodySize).Bold().Grow(1)
			if s.deviceState == stateLoading {
				ui.Text(c, "加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			}
			if s.deps.DeviceSessions != nil {
				if iconButton(c, iconRefresh, "刷新设备", "刷新登录设备").Clicked() {
					s.loadAccountSecurity()
				}
			}
		})
		switch s.deviceState {
		case stateIdle, stateLoading:
			ui.Text(c, "设备列表加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
		case stateUnavailable:
			ui.Text(c, s.deviceErr).TextColor(t.TextMuted).FontSize(CaptionSize)
		case stateError:
			ui.Text(c, "设备列表暂时不可用："+s.deviceErr).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		case stateEmpty:
			ui.Text(c, "没有登录设备记录；换设备登录后会出现在这里。").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		case stateLoaded:
			for _, device := range s.devices {
				s.deviceRow(c, t, device)
			}
		}
	})
}

func (s *Shell) deviceRow(c *ui.Context, t *ui.Theme, device DeviceSession) {
	title := strings.TrimSpace(device.Model)
	if title == "" {
		title = "未知设备"
	}
	if platform := strings.TrimSpace(device.Platform); platform != "" {
		title += " · " + platform
	}
	sub := deviceSessionDetail(device)
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(CaptionSize).Bold().MaxLines(1)
			if sub != "" {
				ui.Text(c, sub).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			}
		})
		if device.Current {
			ui.Text(c, "当前设备").FontSize(CaptionSize).TextColor(t.Accent)
			return
		}
		s.kickControls(c, t, device)
	})
}

// deviceSessionDetail 拼「地点 · 最近活跃」；未知项不显示。
func deviceSessionDetail(device DeviceSession) string {
	parts := make([]string, 0, 2)
	if location := strings.TrimSpace(device.Location); location != "" {
		parts = append(parts, location)
	}
	if device.ActiveAtSeconds != nil && *device.ActiveAtSeconds > 0 {
		parts = append(parts,
			"最近活跃 "+time.Unix(int64(*device.ActiveAtSeconds), 0).Format("2006-01-02 15:04"))
	}
	return strings.Join(parts, " · ")
}

func (s *Shell) kickControls(c *ui.Context, t *ui.Theme, device DeviceSession) {
	if s.deps.KickDevice == nil {
		return
	}
	if s.deviceKickConfirm == device.ID {
		if s.deviceKickBusy {
			ui.Text(c, "踢出中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if ui.PrimaryButton(c, "确认踢出").Clicked() {
			s.kickDevice(device.ID)
		}
		if iconButton(c, iconClose, "取消", "取消踢出").Clicked() {
			s.cancelKickDevice()
		}
		return
	}
	if s.deviceKickBusy {
		return
	}
	if iconButton(c, iconTrash, "踢下线", "将这台设备踢下线").Clicked() {
		s.requestKickDevice(device.ID)
	}
}

func (s *Shell) profileBlock(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "资料编辑").FontSize(BodySize).Bold()
		ui.Text(c, "只提交填写了内容的字段；留空表示不修改。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		ui.Row(c).Gap(8).Children(func() {
			ui.TextInput(c, &s.profileName).Placeholder("昵称").Label("昵称").Width(180)
			ui.TextInput(c, &s.profileSignature).Placeholder("个性签名").Label("个性签名").Width(260)
			ui.TextInput(c, &s.profileBirthday).Placeholder("生日 YYYY-MM-DD").Label("生日").Width(180)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if s.profileBusy {
				ui.Text(c, "保存中…").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			}
			if ui.PrimaryButton(c, "保存资料").Clicked() {
				s.saveProfile()
			}
		})
	})
}

func (s *Shell) avatarBlock(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "头像").FontSize(BodySize).Bold()
		ui.Text(c, "上传本地图片后设为头像；上传未接入时会明确提示，不会显示成功。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		if s.deps.UploadAvatar != nil {
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &s.avatarPath).Placeholder("头像图片路径").Label("头像图片路径").Width(420)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if s.avatarBusy {
					ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
					return
				}
				if ui.PrimaryButton(c, "上传并更新头像").Clicked() {
					s.uploadAvatar()
				}
			})
		}
		if s.deps.UpdateAvatar != nil {
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &s.avatarFile).Placeholder("已上传的头像文件名").Label("头像文件名").Width(420)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if s.avatarBusy {
					ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
					return
				}
				if ui.PrimaryButton(c, "使用已上传文件更新头像").Clicked() {
					s.updateAvatarFromFile()
				}
			})
		}
	})
}
