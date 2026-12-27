package ui

// 标题栏的导航动作：后退 / 前进 / 刷新当前页。
//
// 后退沿用详情页原有的返回栈（Shell.back）；新增的 Shell.forward 与浏览器
// 的前进栈同义：后退时把当前页压进前进栈，前进时再压回后退栈。任何一次
// 新的导航（侧栏切页、从列表进入详情）都会清空前进栈——分支历史不保留，
// 与浏览器一致。

import "strings"

// navBack 是标题栏「后退」：有返回栈就弹栈；没有时回默认首页。
func (s *Shell) navBack() {
	if len(s.back) > 0 {
		s.goBack()
		return
	}
	s.navigate(pageHome)
}

// navForward 是标题栏「前进」：恢复上一次后退离开的页面。
func (s *Shell) navForward() {
	if len(s.forward) == 0 {
		return
	}
	target := s.forward[len(s.forward)-1]
	s.forward = s.forward[:len(s.forward)-1]
	// 当前页回到后退栈，这样再按后退能回到原处。
	s.back = append(s.back, s.currentTarget())
	if len(s.back) > maxBackEntries {
		s.back = s.back[len(s.back)-maxBackEntries:]
	}
	switch target.p {
	case pageAlbum:
		if target.id == 0 {
			s.switchPage(pageAlbum)
			return
		}
		s.showAlbum(target.id, target.label)
	case pageArtist:
		if target.id == 0 {
			s.switchPage(pageArtist)
			return
		}
		s.showArtist(target.id, target.label)
	case pageSongInfo:
		if target.id == 0 {
			s.switchPage(pageSongInfo)
			return
		}
		s.songInfoSongID = target.id
		s.songInfo = nil
		s.songInfoErr = ""
		s.page = pageSongInfo
		s.notice = ""
		s.loadSongInfo(target.id)
	default:
		s.switchPage(target.p)
	}
}

// refreshPage 重新拉取当前页的数据。各页复用已有的 load 函数（内部都有
// 请求代号，迟到响应不会覆盖新结果）；详情页按 ID 重开。
//
// 曲目详情没有保存来源（榜单 ID / 歌单 ID 只用于一次性请求），
// 无法原地重拉，只给一句可执行的提示，不假装刷新成功。
func (s *Shell) refreshPage() {
	switch s.page {
	case pageHome:
		s.reloadDiscovery()
	case pageDaily:
		s.loadDaily()
	case pageCharts:
		s.loadRanks()
	case pageSearch:
		if strings.TrimSpace(s.query) != "" {
			s.doSearch()
			return
		}
		// 空输入时刷新搜索页的三个入口区块，不触发一次空搜索。
		s.loadDefaultSearch()
		s.loadHotSearches()
		s.loadSearchHistory()
	case pageLibrary:
		s.loadLibrary()
	case pagePlaylist:
		s.reloadPlaylistTracks()
	case pageTracks:
		s.notice = "曲目列表请回到来源页刷新（榜单/歌单 ID 只在打开时请求一次）"
	case pageRecent:
		s.loadRecent()
		if s.recentTab == 1 {
			s.loadCloudHistory("", false)
		}
	case pageStats:
		s.loadStats()
	case pageFavorites:
		s.loadFavorites()
	case pageAlbum:
		s.showAlbum(s.albumID, s.albumTitle)
	case pageArtist:
		s.showArtist(s.artistID, s.artistName)
	case pagePersonalFM:
		s.loadPersonalFM()
	case pageCloud:
		s.reloadCloud()
	case pageArtists:
		s.loadArtistDirectory()
	case pageProfile:
		// 「我的主页」：账号资料 + 歌单 + 社交关系。社交页签复位后重新拉当前页签
		// （资料/关系可能已变），其余页签保持 idle 待下次进入按需重拉。
		s.loadAccount()
		s.loadLibrary()
		for tab := 0; tab < socialTabCount; tab++ {
			s.socialState[tab] = stateIdle
		}
		s.socialBlacklist = nil
		s.ensureSocial()
	case pageSongInfo:
		if s.songInfoSongID != 0 {
			s.loadSongInfo(s.songInfoSongID)
		}
	case pagePlaylistTags:
		s.loadPlaylistTags()
	case pageMV:
		if s.mvID != "" {
			s.mvGen++
			s.mvDetailState = stateLoading
			s.mvDetailErr = ""
			s.loadMVDetail(s.mvGen)
		}
	case pageListenRank:
		s.loadListenRank()
	case pageTasks:
		// 任务中心的数据每帧从 deps.Tasks 读取，刷新只需重绘一帧。
	case pageEffects:
		s.reloadEffects()
	case pageListenTogether:
		s.ensureListenTogether()
	case pageAudioMatch:
		// 识别是一次性动作：刷新即复位回 idle，等待用户重新触发。
		s.amGen++
		s.amMatches = nil
		s.amState = stateIdle
		s.amErr = ""
	case pagePurchased:
		s.loadPurchasedSongs(1)
		s.loadPurchasedAlbums(1)
	case pageFreeListen:
		s.reloadFreeListen()
	}
}
