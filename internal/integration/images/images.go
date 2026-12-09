// Package images is the built-in "Container images" integration: the newest
// version tag of chosen public images on Docker Hub or GHCR (M20e, ADR 0074,
// 0075). Two fixed origins; the only user text sent upstream is the image path,
// validated by the reference grammar before use. No connection, no secret.
package images

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultHub   = "https://hub.docker.com"
	defaultGHCR  = "https://ghcr.io"
	hubWeb       = "https://hub.docker.com"
	ghcrWeb      = "https://ghcr.io"
	cardType     = "images.releases"
	maxImages    = 10
	maxRefBytes  = 255
	maxBodyBytes = 1 << 20
	parallel     = 3

	registryHub  = "hub"
	registryGHCR = "ghcr"
)

// componentPattern is the distribution reference grammar for one path
// component.
var componentPattern = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)

// entry is a validated image reference.
type entry struct {
	registry string // registryHub or registryGHCR
	path     string // "library/nginx", "owner/name[/more]"
}

// parseEntry applies ADR 0074 Decision 2.
func parseEntry(s string) (entry, bool) {
	if s == "" || len(s) > maxRefBytes {
		return entry{}, false
	}
	parts := strings.Split(s, "/")
	for _, p := range parts {
		if !componentPattern.MatchString(p) {
			return entry{}, false
		}
	}
	switch {
	case parts[0] == "ghcr.io":
		if len(parts) < 3 {
			return entry{}, false
		}
		return entry{registryGHCR, strings.Join(parts[1:], "/")}, true
	case parts[0] == "docker.io" && len(parts) > 1:
		parts = parts[1:]
	}
	if len(parts) > 2 || (len(parts) == 2 && strings.Contains(parts[0], ".")) {
		return entry{}, false // other hosts have a dot; Hub namespaces never do
	}
	if len(parts) == 1 {
		return entry{registryHub, "library/" + parts[0]}, true
	}
	return entry{registryHub, parts[0] + "/" + parts[1]}, true
}

// link is the row's URL, built from the validated entry only.
func (e entry) link() string {
	if e.registry == registryGHCR {
		return ghcrWeb + "/" + e.path
	}
	ns, name, _ := strings.Cut(e.path, "/")
	if ns == "library" {
		return hubWeb + "/_/" + name
	}
	return hubWeb + "/r/" + ns + "/" + name
}

// Images implements integration.Integration and OptionsValidator.
type Images struct {
	hub, ghcr string
}

// New returns the integration for the real registries.
func New() Images { return newWithBases(defaultHub, defaultGHCR) }

// newWithBases points the integration at other servers (tests only).
func newWithBases(hub, ghcr string) Images { return Images{hub: hub, ghcr: ghcr} }

// Manifest implements integration.Integration.
func (Images) Manifest() integration.Manifest {
	en, es := texts()
	return integration.Manifest{
		ID: "images", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		Cards: []integration.CardSpec{{
			// Public registries; versions change a few times a day at most.
			Type: cardType, LabelKey: "card", View: "list",
			TTL: 6 * time.Hour, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "images", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxImages,
					MaxLength: maxRefBytes, LabelKey: "images", HelpKey: "imagesHelp", Required: true},
			},
		}},
		I18n: map[string]map[string]string{"en": en, "es": es},
	}
}

type options struct {
	Images []string `json:"images"`
}

// ValidateOptions implements integration.OptionsValidator.
func (Images) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var problems []integration.Problem
	for i, s := range o.Images {
		if _, ok := parseEntry(s); !ok {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.images[%d]", path, i), Code: "invalid_format"})
		}
	}
	return problems
}

func texts() (en, es map[string]string) {
	en = map[string]string{
		"card":       "Container image releases",
		"images":     "Images",
		"imagesHelp": "Add each image as nginx, linuxserver/jellyfin, docker.io/linuxserver/jellyfin or ghcr.io/owner/name, with no tag. Only public images on Docker Hub and GitHub (ghcr.io) work. Up to 10.",
	}
	es = map[string]string{
		"card":       "Lanzamientos de imágenes de contenedor",
		"images":     "Imágenes",
		"imagesHelp": "Añade cada imagen como nginx, linuxserver/jellyfin, docker.io/linuxserver/jellyfin o ghcr.io/propietario/nombre, sin etiqueta. Solo funcionan imágenes públicas de Docker Hub y de GitHub (ghcr.io). Hasta 10.",
	}
	return en, es
}
