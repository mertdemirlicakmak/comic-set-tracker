package config

import (
	"strings"
	"testing"
)

func TestLoad_PortValidation(t *testing.T) {
	tests := []struct {
		name    string
		port    string
		wantErr bool
	}{
		{name: "empty falls back to default", port: "", wantErr: false},
		{name: "typical", port: "8080", wantErr: false},
		{name: "lowest valid", port: "1", wantErr: false},
		{name: "highest valid", port: "65535", wantErr: false},
		{name: "zero would bind an ephemeral port", port: "0", wantErr: true},
		{name: "negative", port: "-1", wantErr: true},
		{name: "above the port range", port: "70000", wantErr: true},
		{name: "not a number", port: "http", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APP_ENV", EnvDev)
			t.Setenv("DATABASE_URL", "postgres://unused")
			t.Setenv("AUTH_TOKEN", "tok")
			t.Setenv("PORT", tt.port)

			cfg, err := Load()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Load() with PORT=%q succeeded, want error", tt.port)
				}
				if !strings.Contains(err.Error(), "PORT") {
					t.Errorf("error %q does not name PORT", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() with PORT=%q: %v", tt.port, err)
			}

			want := tt.port
			if want == "" {
				want = defaultPort
			}
			if cfg.Port != want {
				t.Errorf("Port = %q, want %q", cfg.Port, want)
			}
		})
	}
}
