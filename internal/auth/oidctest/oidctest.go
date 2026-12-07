// Package oidctest is a mock OpenID Connect provider for tests (M3e1): it
// serves discovery, JWKS, token and authorize endpoints on an
// httptest.NewTLSServer and signs ID tokens with keys made per test. Its
// responses follow the examples in OpenID Connect Discovery 1.0 §4.2, OpenID
// Connect Core 1.0 §3.1.3.3 and RFC 6749 §5.2 (fixtures in testdata/). It is
// never imported by production code.
package oidctest

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

//go:embed testdata
var fixtures embed.FS

// Client credentials the mock accepts.
const (
	ClientID     = "navidock"
	ClientSecret = "test-client-secret"
)

// Provider is a running mock provider. Set the knobs before the call they
// change; they are read under a lock.
type Provider struct {
	Server *httptest.Server
	// Issuer is the server's URL, as discovery reports it by default.
	Issuer string

	mu       sync.Mutex
	rsaKey   *rsa.PrivateKey
	ecKey    *ecdsa.PrivateKey
	codes    map[string]grant
	knobs    Knobs
	verifier string
	hits     map[string]int
}

// Knobs change what the provider answers, one failure at a time.
type Knobs struct {
	// Alg signs ID tokens: "RS256" (default), "ES256", "none" or "HS256".
	Alg string
	// WrongKey signs with a key that is not in the JWKS.
	WrongKey bool
	// Claims are merged into the ID token claims; a nil value removes one.
	Claims map[string]any
	// TokenError makes the token endpoint answer the RFC 6749 error.
	TokenError bool
	// NoIDToken leaves id_token out of the token response.
	NoIDToken bool
	// DiscoveryDown makes discovery answer 503.
	DiscoveryDown bool
	// DiscoveryIssuer replaces the issuer in the discovery document.
	DiscoveryIssuer string
	// Huge makes discovery answer more than 1 MiB.
	Huge bool
	// Stall makes discovery wait this long (or until the client gives up)
	// before answering.
	Stall time.Duration
}

type grant struct {
	nonce, challenge string
}

// New starts a provider that stops when the test ends.
func New(t *testing.T) *Provider {
	t.Helper()
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ek, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{rsaKey: rk, ecKey: ek, codes: map[string]grant{}, hits: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("/jwks", p.jwks)
	mux.HandleFunc("/token", p.token)
	mux.HandleFunc("/authorize", p.authorize)
	p.Server = httptest.NewTLSServer(mux)
	p.Issuer = p.Server.URL
	t.Cleanup(p.Server.Close)
	return p
}

// Client is an HTTP client that trusts the provider's certificate.
func (p *Provider) Client() *http.Client { return p.Server.Client() }

// Set replaces the knobs.
func (p *Provider) Set(k Knobs) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.knobs = k
}

// Hits is how many requests reached path.
func (p *Provider) Hits(path string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hits[path]
}

// Verifier is the PKCE code_verifier of the last token request.
func (p *Provider) Verifier() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.verifier
}

// Code registers an authorization code, as /authorize would after the user
// signs in, for a flow with this nonce and S256 code challenge.
func (p *Provider) Code(nonce, challenge string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	code := randomString()
	p.codes[code] = grant{nonce: nonce, challenge: challenge}
	return code
}

func (p *Provider) count(r *http.Request) Knobs {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hits[r.URL.Path]++
	return p.knobs
}

func (p *Provider) discovery(w http.ResponseWriter, r *http.Request) {
	k := p.count(r)
	if k.Stall > 0 {
		select {
		case <-time.After(k.Stall):
		case <-r.Context().Done():
			return
		}
	}
	if k.DiscoveryDown {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	issuer := p.Issuer
	if k.DiscoveryIssuer != "" {
		issuer = k.DiscoveryIssuer
	}
	doc := strings.ReplaceAll(fixture("discovery.json"), "{{ISSUER}}", issuer)
	doc = strings.ReplaceAll(doc, "{{BASE}}", p.Issuer)
	w.Header().Set("Content-Type", "application/json")
	if k.Huge {
		doc = strings.Replace(doc, "{", `{"padding":"`+strings.Repeat("x", 1<<20)+`",`, 1)
	}
	_, _ = w.Write([]byte(doc))
}

func (p *Provider) jwks(w http.ResponseWriter, r *http.Request) {
	p.count(r)
	pub := p.ecKey.PublicKey
	ecPoint, err := pub.Bytes() // uncompressed: 0x04 || X || Y
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	keys := []map[string]string{
		{
			"kty": "RSA", "kid": "rsa", "use": "sig", "alg": "RS256",
			"n": b64(p.rsaKey.N.Bytes()), "e": b64(big.NewInt(int64(p.rsaKey.E)).Bytes()),
		},
		{
			"kty": "EC", "kid": "ec", "use": "sig", "alg": "ES256", "crv": "P-256",
			"x": b64(ecPoint[1:33]), "y": b64(ecPoint[33:]),
		},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
}

// authorize stands in for the user signing in: it redirects straight back
// with a code bound to the request's nonce and PKCE challenge.
func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	p.count(r)
	q := r.URL.Query()
	if q.Get("client_id") != ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil {
		http.Error(w, "bad redirect_uri", http.StatusBadRequest)
		return
	}
	v := back.Query()
	v.Set("code", p.Code(q.Get("nonce"), q.Get("code_challenge")))
	v.Set("state", q.Get("state"))
	back.RawQuery = v.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound) //nolint:gosec // a test IdP sends the browser back to the redirect_uri it is given, as a real one does after checking it
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	k := p.count(r)
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	verifier := r.PostForm.Get("code_verifier")
	p.mu.Lock()
	p.verifier = verifier
	g, known := p.codes[r.PostForm.Get("code")]
	delete(p.codes, r.PostForm.Get("code"))
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(verifier))
	if k.TokenError || id != ClientID || secret != ClientSecret || r.PostForm.Get("grant_type") != "authorization_code" ||
		!known || b64(sum[:]) != g.challenge {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(fixture("error_response.json")))
		return
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(fixture("token_response.json")), &body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if k.NoIDToken {
		delete(body, "id_token")
	} else {
		body["id_token"] = p.sign(k, g.nonce)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(body)
}

// IDToken signs an ID token for nonce with the current knobs.
func (p *Provider) IDToken(nonce string) string {
	p.mu.Lock()
	k := p.knobs
	p.mu.Unlock()
	return p.sign(k, nonce)
}

func (p *Provider) sign(k Knobs, nonce string) string {
	now := time.Now()
	claims := map[string]any{
		"iss": p.Issuer, "sub": "248289761001", "aud": ClientID,
		"exp": now.Add(5 * time.Minute).Unix(), "iat": now.Unix(), "nonce": nonce,
	}
	for name, v := range k.Claims {
		if v == nil {
			delete(claims, name)
		} else {
			claims[name] = v
		}
	}
	alg := k.Alg
	if alg == "" {
		alg = "RS256"
	}
	kid := map[string]string{"RS256": "rsa", "ES256": "ec"}[alg]
	header, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kid})
	payload, _ := json.Marshal(claims)
	input := b64(header) + "." + b64(payload)
	return input + "." + b64(p.signature(alg, k.WrongKey, []byte(input)))
}

func (p *Provider) signature(alg string, wrongKey bool, input []byte) []byte {
	digest := sha256.Sum256(input)
	switch alg {
	case "RS256":
		key := p.rsaKey
		if wrongKey {
			key, _ = rsa.GenerateKey(rand.Reader, 2048)
		}
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		return sig
	case "ES256":
		key := p.ecKey
		if wrongKey {
			key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		}
		r, s, _ := ecdsa.Sign(rand.Reader, key, digest[:])
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
		return sig
	case "HS256":
		// A token "signed" with the client secret as an HMAC key: refused.
		return bytes.Repeat([]byte{1}, 32)
	}
	return nil // "none"
}

func fixture(name string) string {
	b, err := fixtures.ReadFile("testdata/" + name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func randomString() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return b64(b)
}
