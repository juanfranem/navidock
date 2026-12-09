package docscheck_test

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Unraid Community Applications files (docs/user/install.md#unraid):
// ca_profile.xml and templates/navidock.xml. CA reads them from the main
// branch, so every raw URL they hold must name a file in this repository.
const rawPrefix = "https://raw.githubusercontent.com/juanfranem/navidock/main/"

type caProfile struct {
	XMLName xml.Name `xml:"CommunityApplications"`
	Profile string   `xml:"Profile"`
	Icon    string   `xml:"Icon"`
	WebPage string   `xml:"WebPage"`
}

type caConfig struct {
	Name     string `xml:"Name,attr"`
	Target   string `xml:"Target,attr"`
	Default  string `xml:"Default,attr"`
	Mode     string `xml:"Mode,attr"`
	Type     string `xml:"Type,attr"`
	Required string `xml:"Required,attr"`
	Value    string `xml:",chardata"`
}

type caTemplate struct {
	XMLName     xml.Name   `xml:"Container"`
	Version     string     `xml:"version,attr"`
	Name        string     `xml:"Name"`
	Repository  string     `xml:"Repository"`
	Network     string     `xml:"Network"`
	Shell       *string    `xml:"Shell"`
	Privileged  string     `xml:"Privileged"`
	ExtraParams string     `xml:"ExtraParams"`
	Icon        string     `xml:"Icon"`
	WebUI       string     `xml:"WebUI"`
	Overview    string     `xml:"Overview"`
	Support     string     `xml:"Support"`
	Project     string     `xml:"Project"`
	TemplateURL string     `xml:"TemplateURL"`
	Category    string     `xml:"Category"`
	License     string     `xml:"License"`
	Screenshots []string   `xml:"Screenshot"`
	Configs     []caConfig `xml:"Config"`
}

func decodeXML(t *testing.T, root, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// checkRaw fails unless url is a raw main-branch URL of a file that exists here.
func checkRaw(t *testing.T, root, field, url string) {
	t.Helper()
	rel, ok := strings.CutPrefix(url, rawPrefix)
	if !ok {
		t.Errorf("%s %q does not start with %s", field, url, rawPrefix)
		return
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Errorf("%s %q: no file %s in the repository", field, url, rel)
	}
}

func TestUnraidProfile(t *testing.T) {
	root := repoRoot(t)
	var p caProfile
	decodeXML(t, root, "ca_profile.xml", &p)
	if strings.TrimSpace(p.Profile) == "" {
		t.Error("ca_profile.xml: <Profile> is empty; CA blocks the submission")
	}
	checkRaw(t, root, "ca_profile.xml <Icon>", p.Icon)
	if p.WebPage != "https://github.com/juanfranem/navidock" {
		t.Errorf("ca_profile.xml <WebPage> = %q", p.WebPage)
	}
}

func TestUnraidTemplate(t *testing.T) {
	root := repoRoot(t)
	const name = "templates/navidock.xml"
	var c caTemplate
	decodeXML(t, root, name, &c)

	if c.Version != "2" {
		t.Errorf("Container version = %q, want 2", c.Version)
	}
	// The major tag: 1.x.y updates, never a breaking 2.0 (install.md#image-tags).
	if !regexp.MustCompile(`^ghcr\.io/juanfranem/navidock:\d+$`).MatchString(c.Repository) {
		t.Errorf("Repository = %q, want ghcr.io/juanfranem/navidock:<major>", c.Repository)
	}
	if c.TemplateURL != rawPrefix+name {
		t.Errorf("TemplateURL = %q, want %s", c.TemplateURL, rawPrefix+name)
	}
	checkRaw(t, root, "Icon", c.Icon)
	for _, s := range c.Screenshots {
		checkRaw(t, root, "Screenshot", s)
	}
	for field, v := range map[string]string{
		"Name": c.Name, "Overview": c.Overview, "Support": c.Support,
		"Project": c.Project, "Category": c.Category, "License": c.License,
	} {
		if strings.TrimSpace(v) == "" {
			t.Errorf("<%s> is empty", field)
		}
	}
	// Safe defaults: no privileges, no host network, no shell (distroless).
	if c.Privileged != "false" {
		t.Errorf("Privileged = %q, want false", c.Privileged)
	}
	if c.Network != "bridge" {
		t.Errorf("Network = %q, want bridge", c.Network)
	}
	if c.Shell != nil {
		t.Error("<Shell> is set, but the image has no shell (distroless)")
	}
	if c.ExtraParams != "--user 99:100" {
		t.Errorf("ExtraParams = %q, want --user 99:100 (Unraid shares are owned by 99:100)", c.ExtraParams)
	}
	if c.WebUI != "http://[IP]:[PORT:8080]/" {
		t.Errorf("WebUI = %q", c.WebUI)
	}

	// The port and the volume the Dockerfile declares; every variable is documented.
	cfgDoc, err := os.ReadFile(filepath.Join(root, "docs", "user", "configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	var port, data bool
	for _, cfg := range c.Configs {
		switch cfg.Type {
		case "Port":
			port = port || (cfg.Target == "8080" && cfg.Mode == "tcp" && cfg.Required == "true")
		case "Path":
			data = data || (cfg.Target == "/data" && cfg.Mode == "rw" && cfg.Required == "true" &&
				cfg.Default == "/mnt/user/appdata/navidock")
		case "Variable":
			if !strings.HasPrefix(cfg.Target, "NAVIDOCK_") || !strings.Contains(string(cfgDoc), "`"+cfg.Target+"`") {
				t.Errorf("variable %s is not a NAVIDOCK_* setting documented in configuration.md", cfg.Target)
			}
			// Proxy trust and secure cookies start off: a prefilled proxy range
			// would let other containers forge the signed-in user.
			switch cfg.Target {
			case "NAVIDOCK_TRUSTED_PROXIES", "NAVIDOCK_AUTH_HEADER":
				if cfg.Default != "" || strings.TrimSpace(cfg.Value) != "" {
					t.Errorf("variable %s must start empty, got default %q value %q", cfg.Target, cfg.Default, cfg.Value)
				}
			case "NAVIDOCK_SECURE_COOKIES":
				if cfg.Value != "false" {
					t.Errorf("variable %s = %q, want false", cfg.Target, cfg.Value)
				}
			}
		default:
			t.Errorf("Config %q has unexpected Type %q", cfg.Name, cfg.Type)
		}
	}
	if !port {
		t.Error("no required tcp Port config with Target 8080")
	}
	if !data {
		t.Error("no required rw Path config /data -> /mnt/user/appdata/navidock")
	}
}
