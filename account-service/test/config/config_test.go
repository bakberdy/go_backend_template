package config_test

import (
	"maps"
	"strings"
	"testing"

	"account-service/internal/config"
)

func TestLoad(t *testing.T) {
	valid := map[string]string{"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": "postgres://x"}
	keycloak := map[string]string{"AUTH_MODE": "keycloak", "APP_OIDC_ISSUER": "http://localhost/realms/app", "PUBLIC_URL": "http://localhost:8083"}
	production := map[string]string{
		"ENVIRONMENT": "production", "AUTH_MODE": "keycloak", "APP_OIDC_ISSUER": "https://id.example.com/realms/app",
		"PUBLIC_URL": "https://account.example.com",
	}
	for _, tt := range []struct {
		name          string
		base          map[string]string // on top of valid
		change, value string
		wantErr       string
	}{
		{"no sign-in", nil, "", "", ""},
		{"no sign-in in production", production, "AUTH_MODE", "none", "AUTH_MODE=none is allowed only with ENVIRONMENT=development"},
		{"auth mode has no default", nil, "AUTH_MODE", "", "AUTH_MODE must be"},
		{"environment has no default", keycloak, "ENVIRONMENT", "", "ENVIRONMENT must be"},
		{"database", nil, "DATABASE_URL", "", "DATABASE_URL is required"},
		{"keycloak", keycloak, "", "", ""},
		{"public address", keycloak, "PUBLIC_URL", "", "PUBLIC_URL must be"},
		{"public address without a scheme", keycloak, "PUBLIC_URL", "account.example.com", "PUBLIC_URL must be"},
		{"issuer", keycloak, "APP_OIDC_ISSUER", "", "APP_OIDC_ISSUER must be"},
		{"keys", keycloak, "APP_OIDC_KEYS_URL", "http://keycloak:8080/certs", ""},
		{"keys without a scheme", keycloak, "APP_OIDC_KEYS_URL", "keycloak:8080/certs", "APP_OIDC_KEYS_URL must be"},
		{"keys with another scheme", keycloak, "APP_OIDC_KEYS_URL", "ftp://keycloak/certs", "APP_OIDC_KEYS_URL must be"},
		{"production", production, "", "", ""},
		{"production with other keys", production, "APP_OIDC_KEYS_URL", "https://keycloak.internal/certs", ""},
		{"production needs https for its public address", production, "PUBLIC_URL", "http://account.example.com", "PUBLIC_URL must use https"},
		{"production needs https", production, "APP_OIDC_ISSUER", "http://id.example.com/realms/app", "APP_OIDC_ISSUER must use https"},
		{"production needs https for the keys", production, "APP_OIDC_KEYS_URL", "http://keycloak:8080/certs", "APP_OIDC_KEYS_URL must use https"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			settings := maps.Clone(valid)
			maps.Copy(settings, tt.base)
			if tt.change != "" {
				settings[tt.change] = tt.value
			}
			_, err := config.Load(func(name string) string { return settings[name] })
			if tt.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.HasPrefix(err.Error(), tt.wantErr) || strings.Contains(err.Error(), "\n")) {
				t.Fatalf("error = %v, want only %q", err, tt.wantErr)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	settings := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "keycloak", "DATABASE_URL": "postgres://x",
		"APP_OIDC_ISSUER": "http://localhost:8180/realms/app/", "PUBLIC_URL": "http://localhost:8083/",
	}
	load := func() config.Config {
		c, err := config.Load(func(key string) string { return settings[key] })
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := load()
	if c.HTTPAddr != "127.0.0.1:8083" {
		t.Errorf("the service listens on %s, but only this computer may reach it by default", c.HTTPAddr)
	}
	if c.AppOIDCIssuer != "http://localhost:8180/realms/app" || c.AppOIDCKeysURL != c.AppOIDCIssuer+"/protocol/openid-connect/certs" {
		t.Errorf("issuer %s, keys %s", c.AppOIDCIssuer, c.AppOIDCKeysURL)
	}
	if c.PublicURL != "http://localhost:8083" {
		t.Errorf("public address %s, want it without the last slash", c.PublicURL)
	}

	settings["HTTP_ADDR"], settings["APP_OIDC_KEYS_URL"] = ":80", "http://keycloak/certs"
	if c := load(); c.HTTPAddr != ":80" || c.AppOIDCKeysURL != "http://keycloak/certs" {
		t.Errorf("own settings are ignored: %+v", c)
	}
}
