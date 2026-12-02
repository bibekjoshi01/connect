package config

import "testing"

func TestAuthConfiguration(t *testing.T) {
	for _, tc := range []struct {
		raw              string
		enabled, invalid bool
	}{
		{"", false, false}, {"false", false, false}, {"true", true, false}, {"TRUE", false, true}, {"1", false, true}, {" true", false, true},
	} {
		cfg, err := LoadAuth(func(key string) string {
			if key == "AUTH_ENABLED" {
				return tc.raw
			}
			return ""
		})
		if (err != nil) != tc.invalid || cfg.Enabled != tc.enabled {
			t.Fatalf("unexpected auth configuration for %q", tc.raw)
		}
	}
	for _, legacy := range []string{"AUTH_RP_ID", "AUTH_RP_ORIGINS", "AUTH_ANDROID_ORIGINS"} {
		if _, err := LoadAuth(func(key string) string {
			if key == legacy {
				return "legacy"
			}
			return ""
		}); err == nil {
			t.Fatal("accepted legacy auth configuration")
		}
	}
}
