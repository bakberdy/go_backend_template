package config_test

import (
	"maps"
	"strings"
	"testing"

	"feature-toggle-service/internal/config"
)

func TestLoad(t *testing.T) {
	valid := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": "postgres://x", "USER_GROUP_SERVICE_URL": "http://localhost:8081",
	}
	keycloak := map[string]string{
		"AUTH_MODE": "keycloak", "OIDC_ISSUER": "http://localhost/realms/staff", "OIDC_CLIENT_SECRET": "secret",
		"APP_OIDC_ISSUER": "http://localhost/realms/app", "PUBLIC_URL": "http://localhost:8082",
	}
	production := map[string]string{
		"ENVIRONMENT": "production", "AUTH_MODE": "keycloak", "OIDC_ISSUER": "https://id.example.com/realms/staff",
		"OIDC_CLIENT_SECRET": "secret", "APP_OIDC_ISSUER": "https://id.example.com/realms/app", "USER_GROUP_SERVICE_URL": "https://groups.internal",
		"PUBLIC_URL": "https://toggles.example.com",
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
		{"user groups", nil, "USER_GROUP_SERVICE_URL", "", "USER_GROUP_SERVICE_URL must be"},
		{"user groups without a scheme", nil, "USER_GROUP_SERVICE_URL", "localhost:8081", "USER_GROUP_SERVICE_URL must be"},
		{"keycloak", keycloak, "", "", ""},
		{"public address", keycloak, "PUBLIC_URL", "", "PUBLIC_URL must be"},
		{"public address without a scheme", keycloak, "PUBLIC_URL", "toggles.example.com", "PUBLIC_URL must be"},
		{"issuer", keycloak, "OIDC_ISSUER", "", "OIDC_ISSUER must be"},
		{"issuer of the app users", keycloak, "APP_OIDC_ISSUER", "", "APP_OIDC_ISSUER must be"},
		{"secret", keycloak, "OIDC_CLIENT_SECRET", "", "OIDC_CLIENT_SECRET is required"},
		{"keys without a scheme", keycloak, "OIDC_KEYS_URL", "keycloak:8080/certs", "OIDC_KEYS_URL must be"},
		{"keys with another scheme", keycloak, "OIDC_KEYS_URL", "ftp://keycloak/certs", "OIDC_KEYS_URL must be"},
		{"keys of the app users without a scheme", keycloak, "APP_OIDC_KEYS_URL", "keycloak:8080/certs", "APP_OIDC_KEYS_URL must be"},
		{"own token without a scheme", keycloak, "OIDC_TOKEN_URL", "keycloak:8080/token", "OIDC_TOKEN_URL must be"},
		{"production", production, "", "", ""},
		{"production with other keys", production, "OIDC_KEYS_URL", "https://keycloak.internal/certs", ""},
		{"production needs https for its public address", production, "PUBLIC_URL", "http://toggles.example.com", "PUBLIC_URL must use https"},
		{"production needs https", production, "OIDC_ISSUER", "http://id.example.com/realms/staff", "OIDC_ISSUER must use https"},
		{"production needs https for the apps", production, "APP_OIDC_ISSUER", "http://id.example.com/realms/app", "APP_OIDC_ISSUER must use https"},
		{"production needs https for the keys", production, "OIDC_KEYS_URL", "http://keycloak:8080/certs", "OIDC_KEYS_URL must use https"},
		{"production needs https for the keys of the apps", production, "APP_OIDC_KEYS_URL", "http://keycloak:8080/certs", "APP_OIDC_KEYS_URL must use https"},
		{"production needs https for its own token", production, "OIDC_TOKEN_URL", "http://keycloak:8080/token", "OIDC_TOKEN_URL must use https"},
		{"production needs https for user groups", production, "USER_GROUP_SERVICE_URL", "http://groups:8081", "USER_GROUP_SERVICE_URL must use https"},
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
	if _, err := config.Load(func(string) string { return "" }); err == nil || strings.Count(err.Error(), "\n") != 3 {
		t.Errorf("error = %v, want all 4 problems at once", err)
	}
}

func TestDefaults(t *testing.T) {
	settings := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "keycloak", "DATABASE_URL": "postgres://x", "USER_GROUP_SERVICE_URL": "http://groups",
		"OIDC_ISSUER": "http://localhost:8180/realms/staff/", "OIDC_CLIENT_SECRET": "secret", "APP_OIDC_ISSUER": "http://localhost:8180/realms/app/",
		"PUBLIC_URL": "http://localhost:8082/",
	}
	want := config.Config{
		Environment: "development", AuthMode: "keycloak", DatabaseURL: "postgres://x", UserGroupServiceURL: "http://groups",
		HTTPAddr:         "127.0.0.1:8082", // only this computer may reach the service
		PublicURL:        "http://localhost:8082",
		OIDCIssuer:       "http://localhost:8180/realms/staff",
		OIDCKeysURL:      "http://localhost:8180/realms/staff/protocol/openid-connect/certs",
		OIDCTokenURL:     "http://localhost:8180/realms/staff/protocol/openid-connect/token",
		OIDCClientSecret: "secret",
		AppOIDCIssuer:    "http://localhost:8180/realms/app",
		AppOIDCKeysURL:   "http://localhost:8180/realms/app/protocol/openid-connect/certs",
	}
	check := func() {
		t.Helper()
		if got, err := config.Load(func(name string) string { return settings[name] }); err != nil || got != want {
			t.Errorf("settings = %+v, error %v\nwant %+v", got, err, want)
		}
	}
	check()

	settings["HTTP_ADDR"], settings["OIDC_KEYS_URL"] = ":80", "http://keycloak/certs"
	settings["OIDC_TOKEN_URL"], settings["APP_OIDC_KEYS_URL"] = "http://keycloak/token", "http://keycloak/app-certs"
	want.HTTPAddr, want.OIDCKeysURL = ":80", "http://keycloak/certs"
	want.OIDCTokenURL, want.AppOIDCKeysURL = "http://keycloak/token", "http://keycloak/app-certs"
	check()
}
