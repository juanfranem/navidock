package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
)

// M20d AC4: guests keep the options of a public embed card and lose those of
// a private one, so its address never reaches them.
func TestGuestConfigEmbedCards(t *testing.T) {
	body := `{"version":` + strconv.Itoa(config.CurrentVersion) + `,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[
		{"id":"priv","type":"embed","w":2,"h":2,"variant":"compact","options":{"title":"Secret","url":"https://private.lan/"}},
		{"id":"pub","type":"embed","w":2,"h":2,"variant":"compact","options":{"url":"https://public.lan/","public":true}},
		{"id":"off","type":"embed","w":2,"h":2,"variant":"compact","options":{"url":"https://off.lan/","public":false}}]}]}]}`
	out, _, err := guestConfig([]byte(body), nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "private.lan") || strings.Contains(string(out), "off.lan") || strings.Contains(string(out), "Secret") {
		t.Errorf("guest document leaks a private embed:\n%s", out)
	}
	var doc config.Document
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range doc.Boards[0].Sections[0].Cards {
		got[c.ID] = string(c.Options)
	}
	if got["priv"] != `{}` || got["off"] != `{}` {
		t.Errorf("private embed options = %s / %s, want {}", got["priv"], got["off"])
	}
	if !strings.Contains(got["pub"], "https://public.lan/") {
		t.Errorf("public embed options = %s", got["pub"])
	}
}
