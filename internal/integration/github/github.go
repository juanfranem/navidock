// Package github is the built-in "GitHub" integration: the latest release of
// chosen repositories from the public GitHub REST API (M20a). One fixed
// origin; the only user text sent upstream is owner/repo, validated before it
// goes into the path. An optional token (connection secret, header) raises the
// anonymous rate limit.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultBase  = "https://api.github.com"
	webBase      = "https://github.com"
	cardType     = "github.releases"
	maxRepos     = 10
	maxBodyBytes = 1 << 20
	parallel     = 3
)

var (
	ownerPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}$`)
	repoPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// GitHub implements integration.Integration, OptionsValidator and
// ConnectionTester.
type GitHub struct {
	base   *url.URL
	origin string
}

// New returns the GitHub integration for the real service.
func New() GitHub { return newWithBase(defaultBase) }

// newWithBase points the integration at another server (tests only); the
// connection's fixed origin follows it, so the host injects the token there.
func newWithBase(base string) GitHub {
	u, err := url.Parse(base)
	if err != nil {
		panic(err)
	}
	origin, ok := integration.Origin(u)
	if !ok {
		panic("github: no origin for " + base)
	}
	return GitHub{base: u, origin: origin}
}

// Manifest implements integration.Integration.
func (g GitHub) Manifest() integration.Manifest {
	en, es := texts()
	return integration.Manifest{
		ID: "github", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields:   []integration.Field{},
			Origin:   g.origin,
			Secret: &integration.SecretSpec{
				LabelKey: "token", HelpKey: "tokenHelp",
				In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ", Optional: true,
			},
		},
		Cards: []integration.CardSpec{{
			// Public API, 60 requests/hour anonymous: one request per repo, once an hour.
			Type: cardType, LabelKey: "card", View: "list",
			TTL: time.Hour, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "account", Required: true},
				{Key: "repos", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxRepos,
					MaxLength: 140, LabelKey: "repos", HelpKey: "reposHelp", Required: true},
			},
		}},
		I18n: map[string]map[string]string{"en": en, "es": es},
	}
}

type options struct {
	Repos []string `json:"repos"`
}

// splitRepo returns owner and repo of "owner/repo" when both are well formed.
func splitRepo(s string) (owner, repo string, ok bool) {
	owner, repo, found := strings.Cut(s, "/")
	if !found || !ownerPattern.MatchString(owner) || !repoPattern.MatchString(repo) || repo == "." || repo == ".." {
		return "", "", false
	}
	return owner, repo, true
}

// ValidateOptions implements integration.OptionsValidator: every entry must be
// an owner/repo name GitHub could have, so it goes into the path as is.
func (GitHub) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var problems []integration.Problem
	for i, r := range o.Repos {
		if _, _, ok := splitRepo(r); !ok {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.repos[%d]", path, i), Code: "invalid_format"})
		}
	}
	return problems
}

// Fetch implements integration.Integration.
func (g GitHub) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
}

// TestConnection implements integration.ConnectionTester.
func (g GitHub) TestConnection(context.Context, integration.Connection, integration.Env) error {
	return nil
}

func texts() (en, es map[string]string) {
	en = map[string]string{
		"connection": "GitHub",
		"account":    "GitHub",
		"token":      "Access token (optional)",
		"tokenHelp":  "Leave empty to use GitHub anonymously (60 requests per hour for your whole network). A personal access token with no permissions (GitHub > Settings > Developer settings > Personal access tokens) raises that to 5,000. It may expire: create a new one then.",
		"card":       "GitHub releases",
		"repos":      "Repositories",
		"reposHelp":  "One per line as owner/name, e.g. jellyfin/jellyfin. Up to 10.",
	}
	es = map[string]string{
		"connection": "GitHub",
		"account":    "GitHub",
		"token":      "Token de acceso (opcional)",
		"tokenHelp":  "Déjalo vacío para usar GitHub sin cuenta (60 peticiones por hora para toda tu red). Un token personal sin permisos (GitHub > Settings > Developer settings > Personal access tokens) lo sube a 5000. Puede caducar: crea uno nuevo entonces.",
		"card":       "Versiones de GitHub",
		"repos":      "Repositorios",
		"reposHelp":  "Uno por línea como propietario/nombre, p. ej. jellyfin/jellyfin. Hasta 10.",
	}
	return en, es
}
