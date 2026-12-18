package update

import "testing"

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		latest, installed string
		want              bool
	}{
		{"v1.0.0", "v0.99.99", true},
		{"v1.10.0", "v1.9.11", true},
		{"v1.2.10", "v1.2.9", true},
		{"v1.2.3", "v1.2.3", false},
		{"v1.2.4", "v1.3.0", false},
		{"v0.8.3", "v1.0.0", false},
		{"v3.0.0", "dev", false},
		{"dev", "v0.0.0", false},
		{"v2.0.0-beta", "v1.0.0", false},
		{"v2.0.0+meta", "v1.0.0", false},
		{"v02.0.0", "v1.0.0", false},
		{"2.0.0", "v1.0.0", false},
		{"v2.0", "v1.0.0", false},
		{"v2.0.0.0", "v1.0.0", false},
		{"v18446744073709551616.0.0", "v1.0.0", false},
	} {
		if got := Newer(tc.latest, tc.installed); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v", tc.latest, tc.installed, got)
		}
	}
}
