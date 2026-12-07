package plugin

import (
	"maps"
	"testing"
)

func TestHostRisk(t *testing.T) {
	for _, tc := range []struct{ host, want string }{
		{"api.example.org", ""},
		{"*.example.org", ""},
		{"*.home.arpa", RiskPrivate},
		{"*.nas.home.arpa", RiskPrivate},
		{"nas.home.arpa", RiskPrivate},
		{"nas.local", RiskPrivate},
		{"*.lab.internal", RiskPrivate},
		{"*.internal", RiskWildcard},
		{"*.dev.localhost", RiskLoopback},
		{"local.example.org", ""},
		{"*.lan", RiskWildcard},
		{"*.com", RiskWildcard},
		{"*.LOCAL", RiskWildcard},
		{"localhost", RiskLoopback},
		{"nas.localhost", RiskLoopback},
		{"127.0.0.1", RiskLoopback},
		{"127.8.9.10", RiskLoopback},
		{"::1", RiskLoopback},
		{"10.0.0.5", RiskPrivate},
		{"172.16.3.4", RiskPrivate},
		{"192.168.1.1", RiskPrivate},
		{"169.254.169.254", RiskPrivate},
		{"100.100.1.2", RiskPrivate},
		{"0.0.0.0", RiskPrivate},
		{"fd00::1", RiskPrivate},
		{"fe80::1", RiskPrivate},
		{"8.8.8.8", ""},
		{"2001:4860:4860::8888", ""},
		{"not a host", ""},
	} {
		if got := HostRisk(tc.host); got != tc.want {
			t.Errorf("HostRisk(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestHostRisks(t *testing.T) {
	got := HostRisks([]string{"api.example.org", "*.lan", "192.168.1.1"})
	want := map[string]string{"*.lan": RiskWildcard, "192.168.1.1": RiskPrivate}
	if !maps.Equal(got, want) {
		t.Fatalf("HostRisks = %v, want %v", got, want)
	}
	if got := HostRisks(nil); got == nil || len(got) != 0 {
		t.Fatalf("HostRisks(nil) = %#v, want an empty map", got)
	}
}
