package builtin

import "testing"

// M12c: the Upcoming card's integration is compiled in, next to the apps
// whose connections it reads (ADR 0060).
func TestArrUpcomingIsBuiltIn(t *testing.T) {
	ids := map[string]bool{}
	for _, in := range All() {
		ids[in.Manifest().ID] = true
	}
	for _, id := range []string{"arr", "sonarr", "radarr", "lidarr"} {
		if !ids[id] {
			t.Errorf("%s is not in All()", id)
		}
	}
}

// M18b: the DNS card's integration is compiled in, next to the servers whose
// connections it reads (ADR 0072).
func TestDNSIsBuiltIn(t *testing.T) {
	ids := map[string]bool{}
	for _, in := range All() {
		ids[in.Manifest().ID] = true
	}
	for _, id := range []string{"dns", "pihole", "adguard", "technitium"} {
		if !ids[id] {
			t.Errorf("%s is not in All()", id)
		}
	}
}

// M18a: the Downloads card's integration is compiled in, next to the clients
// whose connections it reads (ADR 0071).
func TestDownloadsIsBuiltIn(t *testing.T) {
	ids := map[string]bool{}
	for _, in := range All() {
		ids[in.Manifest().ID] = true
	}
	for _, id := range []string{"downloads", "qbittorrent", "transmission", "sabnzbd", "nzbget", "deluge"} {
		if !ids[id] {
			t.Errorf("%s is not in All()", id)
		}
	}
}
