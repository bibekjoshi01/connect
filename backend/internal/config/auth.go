package config

import "errors"

type Auth struct{ Enabled bool }

// Authentication is opt-in; enabling it still requires TLS in the API process.
// Old RP configuration fails explicitly instead of silently selecting an auth model.
func LoadAuth(getenv func(string) string) (Auth, error) {
	for _, key := range []string{"AUTH_RP_ID", "AUTH_RP_ORIGINS", "AUTH_ANDROID_ORIGINS"} {
		if getenv(key) != "" {
			return Auth{}, errors.New("legacy WebAuthn configuration is retired; use AUTH_ENABLED with the reviewed v2 contract")
		}
	}
	switch getenv("AUTH_ENABLED") {
	case "", "false":
		return Auth{}, nil
	case "true":
		return Auth{Enabled: true}, nil
	default:
		return Auth{}, errors.New("AUTH_ENABLED must be true or false")
	}
}
