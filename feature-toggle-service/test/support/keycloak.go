package support

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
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

// ServiceToken signs a service in: local-service, which may read toggles, or
// feature-toggle-service itself.
func ServiceToken(t *testing.T, client string) string {
	t.Helper()
	return token(t, "staff", "access_token", url.Values{
		"grant_type": {"client_credentials"}, "client_id": {client}, "client_secret": {"local-secret"},
	})
}

// Renew exchanges a refresh token of a test user for the next one, or returns
// the code with which Keycloak refuses it.
func Renew(t *testing.T, realm, refreshToken string) (next, refusal string) {
	t.Helper()
	answer := askForTokens(t, realm, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {"local-cli"}, "refresh_token": {refreshToken},
	})
	next, _ = answer["refresh_token"].(string)
	refusal, _ = answer["error"].(string)
	return next, refusal
}

func token(t *testing.T, realm, kind string, form url.Values) string {
	t.Helper()
	answer := askForTokens(t, realm, form)
	value, ok := answer[kind].(string)
	if !ok {
		t.Fatalf("Keycloak gave no %s in realm %s: %v", kind, realm, answer["error_description"])
	}
	return value
}

func askForTokens(t *testing.T, realm string, form url.Values) (answer map[string]any) {
	t.Helper()
	response, err := http.PostForm(KeycloakURL(t)+"/realms/"+realm+"/protocol/openid-connect/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	return answer
}

// Subject returns the user or service that a token names. The token may stand
// behind the word Bearer.
func Subject(t *testing.T, token string) string {
	t.Helper()
	_, rest, _ := strings.Cut(token, ".")
	encoded, _, _ := strings.Cut(rest, ".")
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Subject string `json:"sub"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Subject == "" {
		t.Fatalf("the token names nobody, error %v", err)
	}
	return claims.Subject
}
