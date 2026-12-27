package main

import (
	"testing"

	"probe/domain"
)

func u64Ptr(v uint64) *uint64 { return &v }
func u32Ptr(v uint32) *uint32 { return &v }
func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func TestSocialListPageMapping(t *testing.T) {
	p := &domain.SocialPage{
		Total:        u64Ptr(2),
		NextPage:     u32Ptr(3),
		VisitorCount: u64Ptr(9),
		Users: []domain.SocialUser{
			{
				Key: "user:1", UserID: 1, Nickname: "张三", AvatarURL: "a.png",
				Description: "同学", Grade: u32Ptr(5), Following: boolPtr(true), Mutual: boolPtr(true),
				Membership:    domain.SocialMembership{SuperActive: true, DeluxeActive: true},
				Identity:      domain.ProfileIdentity{Singer: true, Actor: true, Business: true, Star: true},
				IdentityFacts: domain.SocialIdentityFacts{},
			},
		},
	}
	got := socialListPage(p)
	if got == nil || got.Total == nil || *got.Total != 2 || got.NextPage == nil || *got.NextPage != 3 || got.VisitorCount == nil || *got.VisitorCount != 9 {
		t.Fatalf("page=%+v", got)
	}
	if len(got.Users) != 1 {
		t.Fatalf("users=%d", len(got.Users))
	}
	u := got.Users[0]
	if u.Key != "user:1" || u.UserID != 1 || u.Nickname != "张三" || !u.SuperActive || !u.DeluxeActive {
		t.Fatalf("user=%+v", u)
	}
	if len(u.Badges) != 4 {
		t.Fatalf("badges=%v", u.Badges)
	}
}

func TestSocialNilAndHelpers(t *testing.T) {
	if socialListPage(nil) != nil {
		t.Fatal("nil page 应 nil")
	}
	if socialDeps(nil) != nil {
		t.Fatal("nil service 应 nil")
	}
	if derefString(nil) != "" {
		t.Fatal("nil 应空串")
	}
	if derefString(strPtr("x")) != "x" {
		t.Fatal("指针应解引用")
	}
	badges := socialBadges(domain.ProfileIdentity{Singer: true})
	if len(badges) != 1 || badges[0] != "歌手" {
		t.Fatalf("badges=%v", badges)
	}
}
