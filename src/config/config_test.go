package config

import "testing"

func TestLoad(t *testing.T) {
	for _, tt := range []struct {
		name, value, want string
		invalid           bool
	}{
		{name: "default", want: "127.0.0.1:8080"},
		{name: "ipv6", value: "[::1]:8081", want: "[::1]:8081"},
		{name: "localhost", value: "localhost:8080", want: "localhost:8080"},
		{name: "wildcard", value: ":8080", invalid: true},
		{name: "ipv4 wildcard", value: "0.0.0.0:8080", invalid: true},
		{name: "ipv6 wildcard", value: "[::]:8080", invalid: true},
		{name: "LAN address", value: "192.168.1.5:8080", invalid: true},
		{name: "remote hostname", value: "api.example.test:8080", invalid: true},
		{name: "missing port", value: "localhost", invalid: true},
		{name: "zero port", value: "127.0.0.1:0", invalid: true},
		{name: "overflow", value: "127.0.0.1:65536", invalid: true},
		{name: "nonnumeric", value: "127.0.0.1:http", invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(func(key string) string {
				if key == "DATABASE_URL" {
					return "postgres://connect:local@127.0.0.1/connect?sslmode=disable"
				}
				if key == "API_LISTEN_ADDR" {
					return tt.value
				}
				return ""
			})
			if (err != nil) != tt.invalid {
				t.Fatalf("error = %v, want invalid %v", err, tt.invalid)
			}
			if !tt.invalid && cfg.ListenAddr != tt.want {
				t.Fatalf("address = %q, want %q", cfg.ListenAddr, tt.want)
			}
		})
	}
}

func TestUnixSocketConfiguration(t *testing.T) {
	for _, tc := range []struct {
		env, addr string
		valid     bool
	}{
		{"production", "unix:/run/connect-server/api.sock", true},
		{"test", "unix:/run/connect-server/api.sock", true},
		{"development", "unix:/run/connect-server/api.sock", false},
		{"production", "unix:relative.sock", false},
		{"production", "unix:/run/../api.sock", false},
		{"production", "unix:/", false},
	} {
		t.Run(tc.env+tc.addr, func(t *testing.T) {
			cfg, err := Load(func(key string) string {
				switch key {
				case "APP_ENV":
					return tc.env
				case "API_LISTEN_ADDR":
					return tc.addr
				case "DATABASE_URL":
					return "postgres://connect:unused@localhost/connect?sslmode=verify-full"
				}
				return ""
			})
			if (err == nil) != tc.valid {
				t.Fatalf("socket configuration valid = %v, want %v", err == nil, tc.valid)
			}
			if tc.valid && cfg.SocketPath != "/run/connect-server/api.sock" {
				t.Fatal("wrong socket path")
			}
		})
	}
}
