package builtin

import (
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// M16a AC2 (ADR 0070): every built-in sets the category the spec maps it to.
func TestBuiltinCategories(t *testing.T) {
	groups := map[integration.Category][]string{
		integration.CategoryMedia:      {"jellyfin", "emby", "plex", "tautulli", "seerr", "audiobookshelf", "navidrome", "tdarr", "nowplaying"},
		integration.CategoryArr:        {"sonarr", "radarr", "lidarr", "arr", "prowlarr", "bazarr", "jackett"},
		integration.CategoryDownloads:  {"qbittorrent", "transmission", "sabnzbd", "nzbget", "deluge", "downloads"},
		integration.CategoryNetwork:    {"pihole", "adguard", "technitium", "speedtest", "dns", "unifi", "opnsense", "traefik"},
		integration.CategoryServer:     {"unraid", "proxmox", "portainer", "docker", "wud", "peanut", "truenas", "synology", "openmediavault"},
		integration.CategoryMonitoring: {"uptimekuma", "glances", "ntfy", "gotify", "scrutiny", "gatus", "healthchecks", "beszel"},
		integration.CategoryHome:       {"homeassistant", "frigate"},
		integration.CategoryApps:       {"immich", "paperless", "nextcloud"},
		integration.CategoryInfo:       {"news", "youtube", "aemet", "openmeteo", "github", "images", "calendar", "agenda"},
	}
	want := map[string]integration.Category{}
	for c, ids := range groups {
		for _, id := range ids {
			want[id] = c
		}
	}
	seen := map[string]bool{}
	for _, in := range All() {
		m := in.Manifest()
		seen[m.ID] = true
		w, ok := want[m.ID]
		if !ok {
			t.Errorf("%s: no category mapped in the test", m.ID)
			continue
		}
		if m.Category != w {
			t.Errorf("%s: category %q, want %q", m.ID, m.Category, w)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is mapped but not a built-in", id)
		}
	}
}
