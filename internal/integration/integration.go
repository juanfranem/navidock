// Package integration is the contract every integration implements (built-in
// now, external plugins in M8): a manifest describing its card types and
// their options, and one Fetch call returning plain data the host draws
// (ADR 0014–0018).
package integration

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"time"
)

// ContractVersion is the contract this host implements; manifests with
// another number are refused (ADR 0014).
const ContractVersion = 1

// Integration is one integration: what it offers and how it fetches a value.
type Integration interface {
	Manifest() Manifest
	// Fetch returns the value of one card. All network access goes through
	// env.HTTP (ADR 0018).
	Fetch(ctx context.Context, card Card, env Env) (Value, error)
}

// OptionsValidator is implemented by integrations with option rules the
// field schema cannot express. It runs only after the field checks passed.
type OptionsValidator interface {
	ValidateOptions(cardType string, options json.RawMessage, path string) []Problem
}

// Manifest describes an integration (ADR 0014).
type Manifest struct {
	ID       string     `json:"id"`
	Version  string     `json:"version"`
	Contract int        `json:"contract"`
	Cards    []CardSpec `json:"cards"`
	// I18n is locale → key → text; every label key exists in "en" and "es".
	I18n map[string]map[string]string `json:"i18n"`
	// Connection, when set, lets the integration's cards share a connection
	// (ADR 0023): a card spec refers to one through a "connection" field.
	Connection *ConnectionSpec `json:"connection,omitempty"`
	// Private means only callers with write access (signed-in users, anyone
	// while login is off) see its cards' values; guests get sign_in_required
	// (ADR 0033 Q7 = B, ADR 0045).
	Private bool `json:"private,omitempty"`
	// Category groups the integration in the docs (and later the card picker),
	// one of Categories (ADR 0070). Built-ins only.
	Category Category `json:"category,omitempty"`
}

// Category is a kind of service an integration belongs to (ADR 0070).
type Category string

// The allowed categories.
const (
	CategoryMedia      Category = "media"
	CategoryArr        Category = "arr"
	CategoryDownloads  Category = "downloads"
	CategoryNetwork    Category = "network"
	CategoryServer     Category = "server"
	CategoryMonitoring Category = "monitoring"
	CategoryHome       Category = "home"
	CategoryApps       Category = "apps"
	CategoryInfo       Category = "info"
)

// Categories lists the allowed categories in display order.
var Categories = []Category{
	CategoryMedia, CategoryArr, CategoryDownloads, CategoryNetwork, CategoryServer,
	CategoryMonitoring, CategoryHome, CategoryApps, CategoryInfo,
}

// ConnectionSpec describes the connection an integration's cards share.
type ConnectionSpec struct {
	LabelKey string `json:"labelKey"`
	// Fields are the connection's non-secret options (0–10, ADR 0015 types
	// except "connection").
	Fields []Field `json:"fields"`
	// URLField is the key of a required "url" field whose origin is the
	// connection's origin. Exactly one of URLField and Origin is set.
	URLField string `json:"urlField,omitempty"`
	// Origin is a fixed upstream origin, "https://host[:port]".
	Origin string `json:"origin,omitempty"`
	// InsecureTLS lets a connection skip certificate checks (ADR 0019 Q6 = A);
	// only with URLField, never for fixed upstreams.
	InsecureTLS bool        `json:"insecureTls"`
	Secret      *SecretSpec `json:"secret,omitempty"`
	// Testable is set by the registry when the integration implements
	// ConnectionTester; a manifest does not declare it.
	Testable bool `json:"testable"`
	// ActionSwitch is set by the registry when a built-in integration's
	// actor has the ActOptIn policy: the connection then has the "Allow
	// actions" switch (ADR 0073). A manifest does not declare it.
	ActionSwitch bool `json:"actionSwitch"`
}

// SecretSpec says where the host puts a connection's secret (ADR 0023).
type SecretSpec struct {
	LabelKey string `json:"labelKey"`
	HelpKey  string `json:"helpKey,omitempty"`
	// In is "header" or "query", or, for built-ins only, "session" (ADR 0062;
	// "basic" is named but not built yet) or "address" (ADR 0063: the secret is
	// the whole URL, so the connection has neither URLField nor Origin).
	In string `json:"in"`
	// Name is the header name or the query parameter; empty for "session".
	Name string `json:"name"`
	// Prefix goes before the value, header only (e.g. "Bearer ").
	Prefix string `json:"prefix,omitempty"`
	// Suffix goes after the value, header only (e.g. the closing quote of
	// `MediaBrowser Token="…"`).
	Suffix string `json:"suffix,omitempty"`
	// Optional lets a connection work without a secret (ADR 0045): with none
	// bound to it, requests go out without one.
	Optional bool `json:"optional,omitempty"`
	// UserField is the key of a "text" field of the same connection holding
	// the user name that goes with the secret (the password), for "session"
	// (ADR 0062). Built-ins only.
	UserField string `json:"userField,omitempty"`
	// Session says how the host signs in and keeps the session, for "session"
	// only (ADR 0062). Built-ins only.
	Session *SessionSpec `json:"session,omitempty"`
}

// Where a secret goes.
const (
	SecretInHeader = "header"
	SecretInQuery  = "query"
	// SecretInBasic is HTTP Basic (ADR 0062): the host builds the header from
	// the user name field and the secret; built-ins only.
	SecretInBasic = "basic"
	// SecretInSession is a login that answers a session the host sends back
	// (ADR 0062): built-ins only.
	SecretInSession = "session"
	// SecretInAddress means the secret is the whole address (a private iCal
	// link): the host fetches it with Env.ReadAddress and integration code never
	// holds it (ADR 0063): built-ins only.
	SecretInAddress = "address"
	// SecretInSubsonic is Subsonic token auth (ADR 0062 addendum, issue #167):
	// the host adds u, a fresh salt s and t=md5(password+s) to requests to the
	// connection's origin; built-ins only.
	SecretInSubsonic = "subsonic"
)

// SessionSpec describes a login-then-session sign-in as data, so one host
// component does it and integrations never hold the password or the session
// (ADR 0062 Decision 1). Only the form body, a cookie that comes back and a
// cookie that goes out are built; the other shapes are for M14b.
type SessionSpec struct {
	Login SessionLogin `json:"login"`
	Value SessionValue `json:"value"`
	Send  SessionSend  `json:"send"`
	// Expired are the statuses, out of 401 and 403, that mean "sign in again"
	// on a request that carried the session.
	Expired []int `json:"expired"`
	// Referer makes the host set Referer and Origin to the connection's origin
	// on the login and on session requests.
	Referer bool `json:"referer,omitempty"`
	// Logout, when set, makes the host free a session it drops while the
	// service may still hold it (ADR 0069).
	Logout *SessionLogout `json:"logout,omitempty"`
	// Extra is one more value of the login answer that goes back as a header
	// (DSM's token, ADR 0081).
	Extra *SessionExtra `json:"extra,omitempty"`
	// ExpiredBody lists codes in a "200" answer that mean "sign in again"
	// (ADR 0081); Expired may then be empty.
	ExpiredBody *SessionExpiredBody `json:"expiredBody,omitempty"`
	// AllowAuthorization lets Send.Name be "Authorization": the session is then
	// sent raw, as read from the login answer (Beszel's PocketBase token, ADR
	// 0083). Built-ins only, like every session secret.
	AllowAuthorization bool `json:"allowAuthorization,omitempty"`
}

// SessionExtra reads a string at Pointer in the JSON login answer and sends
// it as header Header on every request to the bound origin. A missing or
// malformed value means no header, not a refusal.
type SessionExtra struct {
	Pointer string `json:"pointer"`
	Header  string `json:"header"`
}

// SessionExpiredBody says that a "200" answer whose JSON number at Pointer is
// one of Codes means the session expired.
type SessionExpiredBody struct {
	Pointer string `json:"pointer"`
	Codes   []int  `json:"codes"`
}

// SessionMatch is a JSON scalar of the login answer (a string, boolean or
// number, compared as text) that must equal Equals.
type SessionMatch struct {
	Pointer string `json:"pointer"`
	Equals  string `json:"equals"`
}

// SessionLogout is the logout request: a DELETE (or a POST with a constant
// body) to the connection's address plus Path, carrying the session the way
// Send says.
type SessionLogout struct {
	// Path follows the rules of SessionLogin.Path.
	Path string `json:"path"`
	// Method is "" (DELETE, no body) or "POST" with Body (ADR 0081).
	Method string `json:"method,omitempty"`
	// Body is the constant request body of a POST logout, of the login's body
	// kind (form or JSON).
	Body string `json:"body,omitempty"`
}

// SessionLogin is the login request: always a POST to the connection's
// address plus Path.
type SessionLogin struct {
	// Path starts with "/", without ".", ".." or empty segments, query or fragment.
	Path string `json:"path"`
	// Body is "form" or "json" (ADR 0069).
	Body string `json:"body"`
	// User and Password are the names of the form parameters or JSON members.
	// User is required with a secret's userField and absent without one.
	User     string `json:"user,omitempty"`
	Password string `json:"password"`
	// Constants are fixed members of the body: form parameters or top-level
	// JSON members (ADR 0081). They never collide with User, Password or Nest.
	Constants map[string]string `json:"constants,omitempty"`
	// Nest (json only) puts the user and password inside an object of this name.
	Nest string `json:"nest,omitempty"`
	// Array (json only, needs Nest, no User) makes the nest member a list that
	// holds only the password: "params":["<password>"] (ADR 0082).
	Array bool `json:"array,omitempty"`
	// Success, when set, makes a "200" answer a sign-in only if it holds; any
	// other answer is a refusal (DSM answers 200 to a wrong password).
	Success *SessionMatch `json:"success,omitempty"`
	// Refused lists statuses besides 401 and 403 that mean "wrong password"
	// (PocketBase answers 400, ADR 0083); only 400 is accepted. They close the
	// credential gate like a 401.
	Refused []int `json:"refused,omitempty"`
}

// SessionValue says where the session is in the login answer.
type SessionValue struct {
	// From is "cookie" (the first Set-Cookie whose name is in Names) or "json"
	// (the string Pointer names in the login answer).
	From string `json:"from"`
	// Names are exact cookie names or prefixes ending in "*" (cookie only).
	Names []string `json:"names,omitempty"`
	// Pointer is an RFC 6901 JSON pointer (json only).
	Pointer string `json:"pointer,omitempty"`
}

// SessionSend says how the host sends the session back.
type SessionSend struct {
	// In is "cookie" (under the name the server gave) or "header".
	In string `json:"in"`
	// Name is the header name, for "header".
	Name string `json:"name,omitempty"`
}

// ConnectionTester is implemented by integrations whose connection can be
// checked with one cheap request (ADR 0023 Decision 4).
type ConnectionTester interface {
	TestConnection(ctx context.Context, conn Connection, env Env) error
}

// CardSpec is one card type an integration offers.
type CardSpec struct {
	Type     string  `json:"type"` // "<manifest id>.<name>"
	LabelKey string  `json:"labelKey"`
	Fields   []Field `json:"fields"`
	View     string  `json:"view"` // "list" | "forecast" (ADR 0017) | "progress" (ADR 0024) | "status" (ADR 0042) | "counts" (ADR 0024) | "entities" (ADR 0031) | "image" (ADR 0047) | "gauge" | "chart" (ADR 0059)
	// Stat means values carry a stat summary, so the "stat" variant is allowed.
	Stat bool `json:"stat"`
	// RemoteImages lets `list` items carry an https image URL that viewers'
	// browsers load while "Load icons from other sites" is on (ADR 0067).
	// Built-in card types only: plugin manifests are refused it.
	RemoteImages bool `json:"remoteImages,omitempty"`
	// Private makes this card type signed-in only inside an integration that
	// is public (ADR 0065); built-ins only. See PrivateCard.
	Private bool `json:"private,omitempty"`
	// TTL is how long a value is cached (ADR 0016), clamped by the registry.
	TTL time.Duration `json:"-"`
	// W and H are the default size of a new card, in grid units (1–4).
	W int `json:"-"`
	H int `json:"-"`
}

// PrivateCard reports whether a card type is signed-in only: its integration
// or its own spec says so (ADR 0065). It is the only place that decides it.
func PrivateCard(m Manifest, spec CardSpec) bool { return m.Private || spec.Private }

// MarshalJSON serves TTL in seconds and the default size as "w"/"h".
func (c CardSpec) MarshalJSON() ([]byte, error) {
	type plain CardSpec // without this method
	return json.Marshal(struct {
		plain
		TTLSec int64 `json:"ttlSec"`
		W      int   `json:"w"`
		H      int   `json:"h"`
	}{plain(c), int64(c.TTL / time.Second), c.W, c.H})
}

// UnmarshalJSON is the inverse of MarshalJSON: "ttlSec", "w" and "h" fill
// TTL, W and H. A ttlSec too large for a time.Duration saturates.
func (c *CardSpec) UnmarshalJSON(data []byte) error {
	type plain CardSpec // without this method
	var aux struct {
		plain
		TTLSec int64 `json:"ttlSec"`
		W      int   `json:"w"`
		H      int   `json:"h"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*c = CardSpec(aux.plain)
	const maxSec = int64(math.MaxInt64 / time.Second)
	c.TTL = time.Duration(min(max(aux.TTLSec, -maxSec), maxSec)) * time.Second
	c.W, c.H = aux.W, aux.H
	return nil
}

// Card is what Fetch receives: the card type and its canonical options,
// already validated against the card's fields.
type Card struct {
	Type    string
	Options json.RawMessage
	// Connection is the connection the card's "connection" field names; nil
	// for card specs without one.
	Connection *Connection
	// Connections are the connections of a card whose connection fields name
	// an integration (Field.Integration, ADR 0060), by field key; a field left
	// empty has no entry. Connection is nil for such a card, and the host
	// gives each connection its own client (Env.ClientFor).
	Connections map[string]Connection
}

// Connection is a stored connection as Fetch receives it.
type Connection struct {
	ID string
	// Integration is the integration the stored connection belongs to, set by
	// the host; secrets are bound with it (ADR 0060).
	Integration string
	// Name is the stored connection's name, set by the host for the entries of
	// Card.Connections only (ADR 0063 Decision 6): a card that lists several
	// connections of one integration tells them apart with it. Part of the cache
	// key of those entries, so renaming one refetches.
	Name string
	// Options are canonical, validated against ConnectionSpec.Fields.
	Options     json.RawMessage
	InsecureTLS bool
	// Origin is derived by the host: the URLField value's origin or the
	// spec's fixed Origin (see Origin).
	Origin string
	// URL is the address the user typed (the URLField value) or, for a fixed
	// upstream, the Origin. The host builds a session login from it, so a
	// sub-path such as /qbittorrent is kept; integrations read their own
	// options. Empty means Origin.
	URL string
	// SecretRev is the revision of the bound secret, "" if none (M4d2); it
	// only takes part in the cache key.
	SecretRev string
}

// Secret is a connection's stored secret as the host injects it (ADR 0023):
// bound to the integration, its source and the origin it was saved for.
// Integrations never receive it; only the fetcher's transport does.
type Secret struct {
	// InsecureTLS records that the secret was saved for a connection that
	// skips certificate checks; one saved with checks on is never sent
	// without them.
	InsecureTLS bool
	Integration string
	// Source is where the integration came from when the secret was saved
	// (ADR 0023, #75): "" for a built-in, the plugin's source repository
	// (Registry.SecretSource) for a plugin. A plugin with the same id from
	// another repository does not get the secret.
	Source string
	Origin string
	Value  string
	// Rev changes on every save; it takes part in the cache key.
	Rev string
	// In is the placement the secret was saved under (ADR 0063 Decision 3):
	// SecretInAddress for an address, "" for any other, SecretInAmbiguous when
	// it cannot be told. The store does not return it: the lookup the host
	// builds from the store fills it (internal/savedsecret).
	In string
}

// SecretInAmbiguous is Secret.In of an entry whose placement could not be
// told from what the store records: it is neither an address nor a key.
const SecretInAmbiguous = "ambiguous"

// SecretSource looks up the secret saved for a connection id.
type SecretSource interface {
	Secret(connID string) (Secret, bool)
}

// Env is what the host gives an integration to fetch with.
type Env struct {
	// HTTP is built by the host with the outbound rules (ADR 0018).
	HTTP *http.Client
	// NewHTTP returns another client with the same rules as HTTP and state of
	// its own, for an integration that fetches several unrelated URLs typed
	// by the user (news sources): the "no local address after a public one"
	// rule then follows each URL's redirects alone. Nil means use HTTP.
	NewHTTP func() *http.Client
	// ClientFor returns the client of the connection a connection field
	// named key resolved to, holding that connection's secret alone, or an
	// *Error: missing_secret when it has none usable (no client is built, so
	// nothing is sent), not_configured for a key the card does not have (ADR
	// 0060). Nil for cards without Connections.
	ClientFor func(key string) (*http.Client, error)
	// ReadAddress fetches the address secret of connection connID with one GET
	// and returns the body alone: the integration never holds the address, a
	// response, a header or a URL, and every error is an *Error with a code and
	// no cause (ADR 0063 Decision 4). Nil for cards whose connections hold no
	// address secret.
	ReadAddress func(ctx context.Context, connID string, req AddressRequest) ([]byte, error)
	// Call sends one JSON-RPC request on a WebSocket the host opened and signed
	// in for the card's connection (ADR 0077): params is encoded as the
	// request's params, the result decoded into out (nil ignores it). Nil
	// unless the connection's secret is "wslogin"; the integration never holds
	// the socket or the key.
	Call      func(ctx context.Context, method string, params, out any) error
	UserAgent string
	Now       func() time.Time
	// Recorder keeps the history Record serves (ADR 0059). The host sets it
	// for card fetches only; nil elsewhere. Integrations call Record.
	Recorder func(series string, v float64) []ChartPoint
}

// AddressRequest is what an integration may choose of an address fetch: the
// Accept media-type list (printable ASCII, at most 200 bytes) and how many
// body bytes it accepts (at most MaxAddressBody).
type AddressRequest struct {
	Accept   string
	MaxBytes int64
}

// MaxAddressBody caps the body of an address fetch, the news limit (ADR 0063).
const MaxAddressBody = 2 << 20

// Value is what a card shows; Data has the shape of the card's view.
type Value struct {
	Stat *Stat           `json:"stat,omitempty"`
	Data json.RawMessage `json:"data"`
}

// Stat is the summary the "stat" variant shows (ADR 0017).
type Stat struct {
	Value string `json:"value"`
	Unit  string `json:"unit,omitempty"`
	Label string `json:"label,omitempty"`
	// LabelKeys name fixed words in the reader's language: keys of the
	// manifest's own I18n, shown joined by commas. Unknown keys are dropped;
	// when any remain, Label is dropped.
	// A space-separated string, not a slice, so a Stat stays comparable.
	LabelKeys string `json:"labelKeys,omitempty"`
	Condition string `json:"condition,omitempty"`
}

// Error is a fetch failure with a stable code the UI translates (ADR 0017).
type Error struct {
	Code   string
	Status int // upstream HTTP status, for "upstream_status"
	// Permission names the missing permission of "missing_permission": a
	// fixed string from built-in code, never upstream text (ADR 0066).
	Permission string
	Err        error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code
}

func (e *Error) Unwrap() error { return e.Err }

// Problem is one invalid option: full JSON path and a stable code, the same
// codes config uses (ADR 0005).
type Problem struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

// BoundTo reports whether the secret may be sent for conn of integration
// id installed from source (Registry.SecretSource): saved for that
// integration, source and origin, and not saved with certificate checks on
// for a connection that now skips them (ADR 0023).
func (s Secret) BoundTo(id, source string, conn Connection) bool {
	return s.Integration == id && s.Source == source && s.Origin == conn.Origin && (s.InsecureTLS || !conn.InsecureTLS)
}

// BoundToSpec is BoundTo for the placement the integration's secret spec asks
// for (ADR 0063 Decision 3). An address secret is used only if it was saved as
// an address, for this integration and source; it has no origin to compare, so
// the connection's origin must be empty too. Any other secret must not have
// been saved as an address (or be ambiguous).
func (s Secret) BoundToSpec(id, source string, conn Connection, spec *SecretSpec) bool {
	if spec != nil && spec.In == SecretInAddress {
		return s.In == SecretInAddress && s.Integration == id && s.Source == source && conn.Origin == "" && !conn.InsecureTLS
	}
	return s.In == "" && s.BoundTo(id, source, conn)
}

// Sourced is implemented by integrations installed from somewhere (plugins):
// Source names it, e.g. github.com/<owner>/<repo>. Secrets are bound to it
// (ADR 0023, #75).
type Sourced interface {
	Source() string
}
