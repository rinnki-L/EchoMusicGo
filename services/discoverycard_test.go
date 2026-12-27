package services

import (
	"context"
	"testing"

	"probe/api/discoverycards"
	"probe/apiutil"
)

type dcClient struct {
	responses   [][]byte
	idx         int
	discoveries []apiutil.Endpoint
}

func (c *dcClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, _ apiutil.Endpoint) ([]byte, error) {
	return c.responses[c.idx], nil
}

func (c *dcClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.discoveries = append(c.discoveries, ep)
	body := c.responses[c.idx]
	c.idx++
	return body, nil
}

func TestDiscoveryCardSingleAndTag(t *testing.T) {
	st := openStore(t)
	c := &dcClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"song_list":[{"mixsongid":"1","songname":"A"}]}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"song_list":[{"mixsongid":"2","songname":"B"}]}}`),
	}}
	s := NewDiscoveryCard(st, c)

	card, err := s.Single(context.Background(), discoverycards.Query{CardID: 3001})
	if err != nil || card == nil || len(card.Songs) != 1 || card.Songs[0].Title != "A" {
		t.Fatalf("single: %+v %v", card, err)
	}
	if c.discoveries[0].Path != "/youth/v1/song/single_card_recommend" {
		t.Fatalf("single path: %s", c.discoveries[0].Path)
	}

	tag, err := s.Tag(context.Background(), discoverycards.Query{})
	if err != nil || tag == nil || len(tag.Songs) != 1 {
		t.Fatalf("tag: %+v %v", tag, err)
	}
	if c.discoveries[1].Path != "/youth/v1/song/tag_card_recommend" {
		t.Fatalf("tag path: %s", c.discoveries[1].Path)
	}
}

func TestDiscoveryCardRecommendCards(t *testing.T) {
	st := openStore(t)
	child := `{"status":1,"error_code":0,"data":{"card_info":{"card_title":"热门"},"song_list":[{"mixsongid":"9","songname":"热歌"}]}}`
	// proxy 响应 data.responses 里的 body 是字符串化的子卡响应；服务应逐卡解码。
	proxy := `{"status":1,"error_code":0,"data":{"responses":[{"module":"y_hot","body":` + quoteJSON(child) + `}],"extra":"x"}}`
	c := &dcClient{responses: [][]byte{[]byte(proxy)}}
	s := NewDiscoveryCard(st, c)

	cards, err := s.RecommendCards(context.Background(), discoverycards.Query{Cards: []uint32{3101}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 1 || cards[0].ID != 3101 || len(cards[0].Songs) != 1 || cards[0].Songs[0].Title != "热歌" {
		t.Fatalf("cards: %+v", cards)
	}
	if c.discoveries[0].Path != "/card/v1/pxy/youth_recommend" {
		t.Fatalf("recommend path: %s", c.discoveries[0].Path)
	}
}

func TestFreeListenSongPage(t *testing.T) {
	st := openStore(t)
	// 两页：第一页返回 2 首（=pageSize，有下一页），第二页 1 首。
	c := &freeListenClient{responses: [][]byte{
		[]byte(`{"status":1,"errcode":0,"data":{"card_info":{"card_title":"AI","card_id":7},"list":[{"mixsongid":"1","songname":"A"},{"mixsongid":"2","songname":"B"}]}}`),
		[]byte(`{"status":1,"errcode":0,"data":{"list":[{"mixsongid":"3","songname":"C"}]}}`),
	}}
	s := NewFreeListen(st, c)

	p1, err := s.FreeListenSongPage(context.Background(), 1, 2)
	if err != nil || len(p1.Songs) != 2 || !p1.HasMore || p1.CardTitle != "AI" || p1.CardID != 7 {
		t.Fatalf("page1: %+v %v", p1, err)
	}
	if c.discoveries[0].Path != "/concepts/v1/ai/recommend_song" {
		t.Fatalf("free listen path: %s", c.discoveries[0].Path)
	}
	p2, err := s.FreeListenSongPage(context.Background(), 2, 2)
	if err != nil || len(p2.Songs) != 1 || p2.HasMore {
		t.Fatalf("page2: %+v %v", p2, err)
	}
}

// quoteJSON 把 JSON 文本包成 JSON 字符串字面量（用于构造代理回包 body 字段）。
func quoteJSON(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for _, r := range []byte(s) {
		switch r {
		case '"':
			b = append(b, '\\', '"')
		case '\\':
			b = append(b, '\\', '\\')
		default:
			b = append(b, r)
		}
	}
	b = append(b, '"')
	return string(b)
}
