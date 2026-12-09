package integration

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIsRemoteImageURL(t *testing.T) {
	long := "https://img.example.com/" + strings.Repeat("a", 2048-len("https://img.example.com/"))
	tests := []struct {
		name, url string
		want      bool
	}{
		{"plain", "https://img.example.com/a/b.jpg", true},
		{"query", "https://img.example.com/a.jpg?w=96&h=54", true},
		{"no path", "https://img.example.com", true},
		{"query without path", "https://img.example.com?x=1", true},
		{"port 443", "https://img.example.com:443/a.jpg", true},
		{"punycode host", "https://xn--bcher-kva.example.org/a.jpg", true},
		{"upper-case host", "https://IMG.Example.COM/a.jpg", true},
		{"at sign in the path", "https://img.example.com/a@b.jpg", true},
		{"exactly 2048 bytes", long, true},
		{"2049 bytes", long + "a", false},
		{"http", "http://img.example.com/a.jpg", false},
		{"upper-case scheme", "HTTPS://img.example.com/a.jpg", false},
		{"scheme-relative", "//img.example.com/a.jpg", false},
		{"relative", "/a.jpg", false},
		{"empty", "", false},
		{"javascript", "javascript:alert(1)", false},
		{"data", "data:image/png;base64,AAAA", false},
		{"ipv4", "https://203.0.113.7/a.jpg", false},
		{"ipv4 loopback", "https://127.0.0.1/a.jpg", false},
		{"ipv4 short form", "https://127.1/a.jpg", false},
		{"ipv4 as one number", "https://2130706433/a.jpg", false},
		{"ipv4 hex", "https://0x7f.0.0.1/a.jpg", false},
		{"digits and a dot", "https://1.2.3.4.5/a.jpg", false},
		{"ipv6", "https://[2001:db8::1]/a.jpg", false},
		{"ipv6 loopback", "https://[::1]/a.jpg", false},
		{"ipv6 with port 443", "https://[::1]:443/a.jpg", false},
		{"localhost", "https://localhost/a.jpg", false},
		{"localhost with a dot", "https://localhost./a.jpg", false},
		{"sub localhost", "https://foo.localhost/a.jpg", false},
		{"upper-case localhost", "https://FOO.LOCALHOST/a.jpg", false},
		{"no dot", "https://nas/a.jpg", false},
		{"suffix .local", "https://nas.local/a.jpg", false},
		{"suffix .lan", "https://nas.lan/a.jpg", false},
		{"suffix .internal", "https://img.corp.internal/a.jpg", false},
		{"suffix .home.arpa", "https://nas.home.arpa/a.jpg", false},
		{"suffix .test", "https://img.example.test/a.jpg", false},
		{"suffix .invalid", "https://img.invalid/a.jpg", false},
		{"suffix .example", "https://img.foo.example/a.jpg", false},
		{"suffix .localdomain", "https://nas.localdomain/a.jpg", false},
		{"suffix in upper case", "https://NAS.LAN/a.jpg", false},
		{"suffix is a whole label", "https://img.mylan.com/a.jpg", true},
		{"label that only contains a suffix word", "https://lan.example.com/a.jpg", true},
		{"home.arpa needs both labels", "https://img.arpa/a.jpg", true},
		{"trailing dot", "https://img.example.com./a.jpg", false},
		{"empty label", "https://img..example.com/a.jpg", false},
		{"leading dot", "https://.example.com/a.jpg", false},
		{"label starts with a hyphen", "https://-a.example.com/a.jpg", false},
		{"port 8443", "https://img.example.com:8443/a.jpg", false},
		{"port 80", "https://img.example.com:80/a.jpg", false},
		{"empty port", "https://img.example.com:/a.jpg", false},
		{"userinfo", "https://user@img.example.com/a.jpg", false},
		{"userinfo with password", "https://user:pw@img.example.com/a.jpg", false},
		{"look-alike userinfo", "https://img.example.com@evil.example/a.jpg", false},
		{"fragment", "https://img.example.com/a.jpg#x", false},
		{"empty fragment", "https://img.example.com/a.jpg#", false},
		{"space", "https://img.example.com/a b.jpg", false},
		{"tab", "https://img.example.com/a\tb.jpg", false},
		{"newline", "https://img.example.com/a\n.jpg", false},
		{"nul", "https://img.example.com/a\x00.jpg", false},
		{"backslash", "https://img.example.com\\@evil.example/a.jpg", false},
		{"non-ascii path", "https://img.example.com/ñ.jpg", false},
		{"unicode host", "https://bücher.example/a.jpg", false},
		{"percent in host", "https://img%2eexample.com/a.jpg", false},
		{"numeric top-level domain", "https://img.example.123/a.jpg", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsRemoteImageURL(tt.url); got != tt.want {
				t.Errorf("IsRemoteImageURL(%q) = %v, want %v", tt.url, got, tt.want)
			}
		})
	}
}

func TestCheckCardValueRemoteImages(t *testing.T) {
	data := json.RawMessage(`{"items":[{"title":"A","image":"https://img.example.com/a.jpg"},{"title":"B","image":"http://img.example.com/b.jpg"},` +
		`{"title":"C","image":"https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg"},{"title":"D","image":"card-image:cam"}]}`)
	for _, tc := range []struct {
		name  string
		flag  bool
		image []string // want, per item
	}{
		{"flag set", true, []string{"https://img.example.com/a.jpg", "", "https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg", "card-image:cam"}},
		{"flag unset", false, []string{"", "", "https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg", "card-image:cam"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CheckCardValue(CardSpec{View: "list", RemoteImages: tc.flag}, Value{Data: data}, nil)
			if err != nil {
				t.Fatal(err)
			}
			var out struct {
				Items []struct {
					Image string `json:"image"`
				} `json:"items"`
			}
			if err := json.Unmarshal(got.Data, &out); err != nil {
				t.Fatal(err)
			}
			for i, w := range tc.image {
				if out.Items[i].Image != w {
					t.Errorf("item %d image = %q, want %q", i, out.Items[i].Image, w)
				}
			}
		})
	}
	// The older entry points never allow remote images.
	got, err := CheckValue("list", false, Value{Data: data})
	if err != nil || strings.Contains(string(got.Data), "img.example.com") {
		t.Errorf("CheckValue kept a remote image: %s, %v", got.Data, err)
	}
}

func TestCardSpecRemoteImagesJSON(t *testing.T) {
	b, err := json.Marshal(CardSpec{Type: "x.y", View: "list"})
	if err != nil || strings.Contains(string(b), "remoteImages") {
		t.Errorf("unset flag is served: %s, %v", b, err)
	}
	b, err = json.Marshal(CardSpec{Type: "x.y", View: "list", RemoteImages: true})
	if err != nil || !strings.Contains(string(b), `"remoteImages":true`) {
		t.Errorf("set flag missing: %s, %v", b, err)
	}
	var back CardSpec
	if err := json.Unmarshal(b, &back); err != nil || !back.RemoteImages {
		t.Errorf("round trip lost the flag: %+v, %v", back, err)
	}
}
