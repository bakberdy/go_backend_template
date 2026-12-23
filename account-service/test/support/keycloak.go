package support

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"testing"
)

// KeycloakURL returns the address of the development Keycloak, which is in the
// keycloak folder. The test is skipped when TEST_KEYCLOAK_URL is not set.
func KeycloakURL(t *testing.T) string {
	t.Helper()
	address := os.Getenv("TEST_KEYCLOAK_URL")
	if address == "" {
		t.Skip("TEST_KEYCLOAK_URL is not set")
	}
	return address
}

// PersonToken signs a test user in. kind is access_token, id_token or
// refresh_token.
func PersonToken(t *testing.T, realm, user, kind string) string {
	t.Helper()
	return token(t, realm, kind, url.Values{
		"grant_type": {"password"}, "client_id": {"local-cli"}, "scope": {"openid"},
		"username": {user}, "password": {"local-password"},
	})
}

// ServiceToken signs the feature toggle service in.
func ServiceToken(t *testing.T) string {
	t.Helper()
	return token(t, "staff", "access_token", url.Values{
		"grant_type": {"client_credentials"}, "client_id": {"feature-toggle-service"}, "client_secret": {"local-secret"},
	})
}

func token(t *testing.T, realm, kind string, form url.Values) string {
	t.Helper()
	response, err := http.PostForm(KeycloakURL(t)+"/realms/"+realm+"/protocol/openid-connect/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var answer map[string]any
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	value, ok := answer[kind].(string)
	if !ok {
		t.Fatalf("Keycloak gave no %s in realm %s: %v", kind, realm, answer["error_description"])
	}
	return value
}
