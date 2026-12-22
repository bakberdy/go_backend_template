package config_test

import (
	"strings"
	"testing"

	"user-group-service/internal/config"
)

func TestLoad(t *testing.T) {
	valid := map[string]string{"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": "postgres://x"}
	tests := []struct {
		name    string
		change  map[string]string
		wantErr string
	}{
		{"valid", nil, ""},
		{"no sign-in in production", map[string]string{"ENVIRONMENT": "production"}, "only with ENVIRONMENT=development"},
		{"auth mode has no default", map[string]string{"AUTH_MODE": ""}, "AUTH_MODE must be"},
		{"keycloak", map[string]string{"AUTH_MODE": "keycloak", "OIDC_ISSUER": "http://localhost/realms/staff"}, ""},
		{"keycloak in production", map[string]string{"ENVIRONMENT": "production", "AUTH_MODE": "keycloak", "OIDC_ISSUER": "https://id.example.com/realms/staff"}, ""},
		{"keycloak needs an issuer", map[string]string{"AUTH_MODE": "keycloak"}, "OIDC_ISSUER must be"},
		{"production needs https", map[string]string{"ENVIRONMENT": "production", "AUTH_MODE": "keycloak", "OIDC_ISSUER": "http://id.example.com/realms/staff"}, "https in production"},
		{"environment has no default", map[string]string{"ENVIRONMENT": ""}, "ENVIRONMENT must be"},
		{"database is required", map[string]string{"DATABASE_URL": ""}, "DATABASE_URL is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.Load(func(key string) string {
				if value, ok := tt.change[key]; ok {
					return value
				}
				return valid[key]
			})
			if tt.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	settings := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "keycloak", "DATABASE_URL": "postgres://x",
		"OIDC_ISSUER": "http://localhost:8180/realms/staff/",
	}
	load := func() config.Config {
		c, err := config.Load(func(key string) string { return settings[key] })
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := load()
	if c.HTTPAddr != "127.0.0.1:8081" {
		t.Errorf("the service listens on %s, but only this computer may reach it by default", c.HTTPAddr)
	}
	if c.OIDCIssuer != "http://localhost:8180/realms/staff" || c.OIDCKeysURL != c.OIDCIssuer+"/protocol/openid-connect/certs" {
		t.Errorf("issuer %s, keys %s", c.OIDCIssuer, c.OIDCKeysURL)
	}

	settings["HTTP_ADDR"], settings["OIDC_KEYS_URL"] = ":80", "http://keycloak/certs"
	if c := load(); c.HTTPAddr != ":80" || c.OIDCKeysURL != "http://keycloak/certs" {
		t.Errorf("own settings are ignored: %+v", c)
	}
}
