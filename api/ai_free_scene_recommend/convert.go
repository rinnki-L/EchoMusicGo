package ai_free_scene_recommend

import (
	"encoding/json"

	"probe/api/ai_recommend_song"
	"probe/api/aifree"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Songs。对齐 ai_free_scene_recommend.rs:61-85。
func Convert(raw []byte) (*Songs, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	out := &Songs{Songs: make([]SceneSong, 0, len(d.List)), IsEnd: d.IsEnd, CurMark: d.CurMark}
	for _, rawSong := range d.List {
		song, err := ai_recommend_song.ConvertSong(rawSong)
		if err != nil {
			return nil, err
		}
		out.Songs = append(out.Songs, SceneSong{Song: *song, AlgPath: algPath(rawSong)})
	}
	return out, nil
}

func algPath(raw json.RawMessage) *string {
	root, err := aifree.Parse(raw)
	if err != nil {
		return nil
	}
	if p := aifree.Text(aifree.Obj(root)["alg_path"]); p != "" {
		return &p
	}
	return nil
}
