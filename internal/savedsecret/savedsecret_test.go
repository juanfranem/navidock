package savedsecret

import (
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
)

func TestPlacementIsDerivedFromTheStore(t *testing.T) {
	address := secrets.Placement{In: integration.SecretInAddress}
	header := secrets.Placement{In: "header", Name: "X-Api-Key"}
	set := func(s *secrets.Store, id, integ string, p secrets.Placement) {
		t.Helper()
		if err := s.SetFrom(id, integ, "", "https://a.example", false, p, "value-"+id); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		setup func(s *secrets.Store)
		want  string
	}{
		{"address only", func(s *secrets.Store) { set(s, "c1", "cal", address) }, integration.SecretInAddress},
		{"two addresses", func(s *secrets.Store) { set(s, "c1", "cal", address); set(s, "c2", "cal", address) }, integration.SecretInAddress},
		{"key only", func(s *secrets.Store) { set(s, "c1", "cal", header) }, ""},
		{"unknown placement", func(s *secrets.Store) { set(s, "c1", "cal", secrets.Placement{}) }, ""},
		{"address and an entry with no recorded placement", func(s *secrets.Store) {
			set(s, "c1", "cal", secrets.Placement{})
			set(s, "c2", "cal", address)
		}, integration.SecretInAmbiguous},
		{"mixed", func(s *secrets.Store) { set(s, "c1", "cal", address); set(s, "c2", "cal", header) }, integration.SecretInAmbiguous},
		{"addresses of another integration do not count", func(s *secrets.Store) { set(s, "c1", "cal", header); set(s, "c2", "other", address) }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := secrets.NewMemory()
			tt.setup(s)
			got, ok := Source{Store: s}.Secret("c1")
			if !ok || got.In != tt.want || got.Value != "value-c1" {
				t.Fatalf("%+v %v, want In %q", got, ok, tt.want)
			}
		})
	}
	if _, ok := (Source{Store: secrets.NewMemory()}).Secret("none"); ok {
		t.Fatal("found a secret that was never saved")
	}
}
