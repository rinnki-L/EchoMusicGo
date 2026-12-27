package main

// 社交关系服务 → UI 依赖的适配层（main 是唯一组装点，ui 不 import services）。
// 把 services.SocialService 的强类型 DTO 映射成 appui 的 view model。

import (
	"context"

	"probe/domain"
	"probe/services"
	appui "probe/ui"
)

// socialDeps 构造社交界面依赖；服务为 nil 时返回 nil（界面显示「未接入」）。
func socialDeps(svc *services.SocialService) *appui.SocialDeps {
	if svc == nil {
		return nil
	}
	return &appui.SocialDeps{
		Following: func(ctx context.Context) (*appui.SocialListPage, error) {
			p, err := svc.Following(ctx)
			return socialListPage(p), err
		},
		Fans: func(ctx context.Context) (*appui.SocialListPage, error) {
			p, err := svc.Fans(ctx)
			return socialListPage(p), err
		},
		Friends: func(ctx context.Context) (*appui.SocialListPage, error) {
			p, err := svc.Friends(ctx)
			return socialListPage(p), err
		},
		Visitors: func(ctx context.Context) (*appui.SocialListPage, error) {
			p, err := svc.Visitors(ctx)
			return socialListPage(p), err
		},
		Blacklist: func(ctx context.Context, label string, page, pageSize uint32) (*appui.SocialBlacklistPage, error) {
			p, err := svc.Blacklist(ctx, services.BlacklistLabel(label), page, pageSize)
			if err != nil || p == nil {
				return nil, err
			}
			out := &appui.SocialBlacklistPage{Total: p.Total}
			out.Items = make([]appui.SocialBlacklistItem, 0, len(p.Items))
			for _, it := range p.Items {
				out.Items = append(out.Items, appui.SocialBlacklistItem{
					Key:       derefString(it.Key),
					Name:      derefString(it.Name),
					MixSongID: derefString(it.MixSongID),
					CreatedAt: derefString(it.CreatedAt),
				})
			}
			return out, nil
		},
		Follow: func(ctx context.Context, target uint64) (bool, *bool, bool, error) {
			c, err := svc.Follow(ctx, target)
			if err != nil || c == nil {
				return false, nil, false, err
			}
			return c.Following, c.Mutual, c.Already, nil
		},
		Unfollow: func(ctx context.Context, target uint64) error {
			_, err := svc.Unfollow(ctx, target)
			return err
		},
		FollowArtist: func(ctx context.Context, id uint64) error {
			_, err := svc.FollowArtist(ctx, id)
			return err
		},
		UnfollowArtist: func(ctx context.Context, id uint64) error {
			_, err := svc.UnfollowArtist(ctx, id)
			return err
		},
		RemoveBlacklist: func(ctx context.Context, label, key, name string) error {
			_, err := svc.RemoveBlacklist(ctx, services.BlacklistEntry{Label: services.BlacklistLabel(label), Key: key, Name: name})
			return err
		},
		SendMessage: func(ctx context.Context, target uint64, tag *string, text, nickname string) error {
			_, err := svc.SendMessage(ctx, target, tag, text, nickname)
			return err
		},
		Messages: func(ctx context.Context, target uint64, tag *string) (*appui.SocialHistoryView, error) {
			h, err := svc.Messages(ctx, target, tag)
			if err != nil || h == nil {
				return nil, err
			}
			out := &appui.SocialHistoryView{Ended: h.Ended != nil && *h.Ended}
			out.Messages = make([]appui.SocialMessageView, 0, len(h.Records))
			for _, m := range h.Records {
				out.Messages = append(out.Messages, appui.SocialMessageView{
					ID:         m.ID,
					SenderID:   m.SenderID,
					SenderName: m.SenderNickname,
					Text:       m.Text,
					SentAt:     m.SentAtSeconds,
				})
			}
			return out, nil
		},
	}
}

// socialListPage 把 domain.SocialPage 映射为 UI 列表页。
func socialListPage(p *domain.SocialPage) *appui.SocialListPage {
	if p == nil {
		return nil
	}
	out := &appui.SocialListPage{Total: p.Total, NextPage: p.NextPage, VisitorCount: p.VisitorCount}
	out.Users = make([]appui.SocialUserView, 0, len(p.Users))
	for i := range p.Users {
		out.Users = append(out.Users, socialUserView(p.Users[i]))
	}
	return out
}

func socialUserView(u domain.SocialUser) appui.SocialUserView {
	return appui.SocialUserView{
		Key:              u.Key,
		UserID:           u.UserID,
		ArtistID:         u.ArtistID,
		Nickname:         u.Nickname,
		AvatarURL:        u.AvatarURL,
		Description:      u.Description,
		Grade:            u.Grade,
		Following:        u.Following,
		Mutual:           u.Mutual,
		VisitedAtSeconds: u.VisitedAtSeconds,
		SuperActive:      u.Membership.SuperActive,
		DeluxeActive:     u.Membership.DeluxeActive,
		Badges:           socialBadges(u.Identity),
	}
}

// socialBadges 把身份事实投影成展示徽标（歌手/演员/商演/明星）。
func socialBadges(identity domain.ProfileIdentity) []string {
	badges := make([]string, 0, 4)
	if identity.Singer {
		badges = append(badges, "歌手")
	}
	if identity.Actor {
		badges = append(badges, "演员")
	}
	if identity.Business {
		badges = append(badges, "商演")
	}
	if identity.Star {
		badges = append(badges, "明星")
	}
	return badges
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
