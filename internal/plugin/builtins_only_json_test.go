package plugin

import (
	"encoding/json"
	"testing"
)

// M14b1 AC1 (ADR 0069): a plugin that asks for the JSON login, the session in
// a header or a logout is refused at its path, as every other session form.
func TestBuiltinsOnlyJSONSession(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(readExample(t, "public-api.json"), &doc); err != nil {
		t.Fatal(err)
	}
	secret := addConnection(doc)["secret"].(map[string]any)
	secret["in"] = "session"
	secret["optional"] = true
	secret["session"] = map[string]any{
		"login":   map[string]any{"path": "/api/auth", "body": "json", "password": "password"},
		"value":   map[string]any{"from": "json", "pointer": "/session/sid"},
		"send":    map[string]any{"in": "header", "name": "X-FTL-SID"},
		"expired": []any{401},
		"logout":  map[string]any{"path": "/api/auth"},
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Parse(data, declarativeExpect("example/navidock-public-api", "1.0.0"))
	got := problemsOf(t, err)
	for _, want := range []Problem{
		{Path: "manifest.connection.secret.in", Code: CodeUnsupportedFeature},
		{Path: "manifest.connection.secret.session", Code: CodeUnsupportedFeature},
	} {
		found := false
		for _, p := range got {
			found = found || p == want
		}
		if !found {
			t.Errorf("problems = %v, want %v", got, want)
		}
	}
}
