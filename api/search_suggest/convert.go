package search_suggest

import (
	"encoding/json"
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Suggestions。对齐 search_suggest.rs:109-140。
func Convert(raw []byte) (*Suggestions, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	groups := make([]SuggestionGroup, 0)
	if len(w.Data) > 0 {
		var ws []wireGroup
		if err := jsonutil.Decode(w.Data, &ws); err != nil {
			return nil, apierr.Decode()
		}
		for _, g := range ws {
			items := make([]Suggestion, 0, len(g.Items))
			for _, it := range g.Items {
				var jump *Jump
				if it.Jump != nil {
					jump = &Jump{Kind: it.Jump.Kind, ID: it.Jump.ID, URL: it.Jump.URL}
				}
				items = append(items, Suggestion{
					Text: it.Text, Matches: it.Matches, Heat: it.Heat,
					Source: it.Source, Subtitle: it.Subtitle, Tags: it.Tags, Jump: jump,
				})
			}
			groups = append(groups, SuggestionGroup{Title: g.Label, ReportedCount: g.ReportedCount, Items: items})
		}
	}
	out := &Suggestions{Groups: groups}
	if len(w.SingerShortcut) > 0 && strings.TrimSpace(string(w.SingerShortcut)) != "null" {
		out.SingerShortcutExtension = json.RawMessage(w.SingerShortcut)
	}
	if len(w.Shortcuts) > 0 && strings.TrimSpace(string(w.Shortcuts)) != "null" {
		out.ShortcutsExtension = json.RawMessage(w.Shortcuts)
	}
	return out, nil
}
