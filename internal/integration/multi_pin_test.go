package integration

import (
	"encoding/json"
	"testing"
)

// The cache key of a card without Connections is pinned (ADR 0060 Decision 5):
// existing cards keep their entries and secret-revision behaviour.
func TestKeyOfExistingCardsIsPinned(t *testing.T) {
	plain := Card{Type: "demo.card", Options: json.RawMessage(`{ "a": 1 }`)}
	withConn := Card{Type: "demo.card", Options: json.RawMessage(`{"connection":"c1"}`),
		Connection: &Connection{ID: "c1", Options: json.RawMessage(`{"url":"http://x"}`), InsecureTLS: true, SecretRev: "r7"}}
	for name, tc := range map[string]struct {
		card Card
		want string
	}{
		"without a connection": {plain, "81e79285810acf82cbfca3153c903bca2256d8f5a427b509f9e29a22c99ee61f"},
		"with a connection":    {withConn, "60fff3394db498f0e8b87b6a8276961c0fab8324b64a9a0a0fda65779a210c47"},
	} {
		if got := Key(tc.card, "1.2.3"); got != tc.want {
			t.Errorf("%s: key %s, want %s", name, got, tc.want)
		}
	}
}
