package ui

// item6：评论「热门 / 最新」排序（comment_rank_topliked / comment_rank_newest）
// 与配图展示。评论主体仍在 comments.go；这里补排序加载与图片行渲染。

import (
	"context"
	"log"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// loadRankedComments 用评论排行端点重载当前曲目的一页评论（newest 选最新，否则热门）。
func (s *Shell) loadRankedComments(newest bool) {
	if s.deps.CommentsRank == nil {
		s.notice = "未接入评论排行服务"
		s.refresh()
		return
	}
	if s.songInfoSongID == 0 {
		return
	}
	hash := s.nowPlaying.Hash
	if hash == "" {
		s.notice = "当前曲目缺少 hash，暂时无法按热门/最新排序"
		s.refresh()
		return
	}
	s.commentSortNewest = newest
	s.commentGen++
	gen := s.commentGen
	s.commentState = stateLoading
	s.commentErr = ""
	s.refresh()
	fetch := s.deps.CommentsRank
	id := strconv.FormatUint(s.songInfoSongID, 10)
	go func() {
		rows, total, err := fetch(context.Background(), id, hash, 1, commentPageSize, newest)
		s.update(func() { s.applyRankedComments(gen, rows, total, err) })
	}()
}

func (s *Shell) applyRankedComments(gen uint64, rows []CommentRow, total uint64, err error) {
	if gen != s.commentGen {
		return
	}
	if err != nil {
		log.Printf("ui: 评论排行加载失败: %v", err)
		s.commentState = stateError
		s.commentErr = s.briefReason(err)
		return
	}
	s.commentTotal = total
	s.commentPage = 1
	if len(rows) == 0 {
		s.comments = nil
		s.commentHasMore = false
		s.commentState = stateEmpty
		return
	}
	s.comments = rows
	s.commentHasMore = uint64(len(rows)) < total
	s.commentState = stateLoaded
}

// commentImagesRow 画一条评论的配图缩略图行（无图不占行）。
func (s *Shell) commentImagesRow(c *ui.Context, images []CommentImage) {
	if len(images) == 0 {
		return
	}
	ui.Row(c).Gap(6).Margin(2, 0, 2, 0).Children(func() {
		for _, img := range images {
			if img.URL == "" {
				continue
			}
			s.coverElem(c, img.URL, 72, 72, CoverMedia)
		}
	})
}
