package integration

import (
	"encoding/json"
	"net/url"
	"testing"
)

// marshalled is a value whose title is t, as the fetcher marshals it.
func marshalled(t string) []byte {
	b, _ := json.Marshal(map[string]string{"t": t})
	return b
}

func TestCarriesSecret(t *testing.T) {
	const secret = "a+b/c=d 1234&x"
	for _, tt := range []struct {
		name  string
		value string
		want  bool
	}{
		{"plain", "key " + secret, true},
		{"query-escaped (echoed request URL)", "https://x/?k=" + url.QueryEscape(secret), true},
		{"path-escaped", "https://x/" + url.PathEscape(secret), true},
		{"escaped with lowercase hex", "https://x/?k=a%2bb%2fc%3dd+1234%26x", true},
		{"absent", "fine", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := carriesSecret(marshalled(tt.value), secret); got != tt.want {
				t.Errorf("carriesSecret = %v, want %v", got, tt.want)
			}
		})
	}
	if carriesSecret(marshalled("short"), "short") {
		t.Error("a secret under the minimum length is looked for")
	}
}
