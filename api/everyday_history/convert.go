package everyday_history

import (
	"encoding/json"

	"probe/api/recommend"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 + 查询模式 → History。对齐 everyday_history.rs:51-77。
//
// List 模式解 data.lists→[]Day；Song 模式把 data.lists[].song_list 拍平后用共享
// recommend.Song 转成 DiscoverySong（与 everyday_recommend 同一套歌曲解码）。
func Convert(raw []byte, q Query) (*History, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	switch q.Mode {
	case ModeList:
		out := &History{Days: make([]Day, 0, len(d.Lists))}
		for _, rawDay := range d.Lists {
			var wd wireDay
			if err := jsonutil.Decode(rawDay, &wd); err != nil {
				return nil, apierr.Decode()
			}
			out.Days = append(out.Days, Day{
				Date:        text(wd.Date),
				HistoryName: text(wd.HistoryName),
				Title:       text(wd.HistoryTitle),
			})
		}
		return out, nil
	case ModeSong:
		out := &History{Songs: make([]domain.DiscoverySong, 0)}
		for _, rawList := range d.Lists {
			var l wireList
			if err := jsonutil.Decode(rawList, &l); err != nil {
				return nil, apierr.Decode()
			}
			for _, rawSong := range l.SongList {
				song, err := recommend.Song(rawSong)
				if err != nil {
					return nil, err
				}
				out.Songs = append(out.Songs, *song)
			}
		}
		return out, nil
	default:
		return nil, apierr.New(apierr.KindInput, "历史推荐模式无效")
	}
}

// text 对齐上游 response::text：数字/字符串都容错成文本，缺失或不可解析给空串。
func text(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	v, err := jsonutil.Parse(raw)
	if err != nil {
		return ""
	}
	s, _ := jsonutil.Text(v)
	return s
}
