package arr

import "testing"

// Lidarr's TrackedDownloadState (v1 OpenAPI) names its failures differently
// from Sonarr and Radarr (M5e AC1).
func TestQueueStateLidarr(t *testing.T) {
	for _, tt := range []struct {
		status, state, want string
	}{
		{"downloading", "downloadFailed", "error"},
		{"completed", "downloadFailedPending", "error"},
		{"completed", "importFailed", "error"},
		{"completed", "importBlocked", "warning"},
		{"completed", "importPending", "done"},
		{"downloading", "downloading", "active"},
		{"completed", "ignored", "done"},
	} {
		if got := QueueState(QueueRecord{Status: tt.status, TrackedDownloadState: tt.state}); got != tt.want {
			t.Errorf("%s/%s → %q, want %q", tt.status, tt.state, got, tt.want)
		}
	}
}
