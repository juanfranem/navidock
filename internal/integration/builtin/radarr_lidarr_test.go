package builtin

import "testing"

// M5e: Radarr and Lidarr are compiled in.
func TestRadarrAndLidarrAreBuiltIn(t *testing.T) {
	ids := map[string]bool{}
	for _, in := range All() {
		ids[in.Manifest().ID] = true
	}
	for _, id := range []string{"radarr", "lidarr"} {
		if !ids[id] {
			t.Errorf("%s is not in All()", id)
		}
	}
}
