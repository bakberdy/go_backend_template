package support

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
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

// AskForPage signs the app user in as the app does, on Keycloak's page, and asks
// for another page of Keycloak, such as UPDATE_PASSWORD. It returns the address
// to which Keycloak sends the browser.
func AskForPage(t *testing.T, page string) *url.URL {
	t.Helper()
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	signIn, err := browser.Get(KeycloakURL(t) + "/realms/app/protocol/openid-connect/auth?" + url.Values{
		"client_id": {"mobile-app"}, "redirect_uri": {"com.acme.app:/oauth2redirect"}, "response_type": {"code"}, "scope": {"openid"},
		"code_challenge_method": {"S256"}, "code_challenge": {strings.Repeat("x", 43)}, "kc_action": {page},
	}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	defer signIn.Body.Close()
	body, err := io.ReadAll(signIn.Body)
	if err != nil {
		t.Fatal(err)
	}
	form := regexp.MustCompile(`<form[^>]+action="([^"]+)"`).FindSubmatch(body)
	if form == nil {
		t.Fatalf("Keycloak shows no sign-in form, status %d", signIn.StatusCode)
	}
	request, err := http.NewRequest("POST", html.UnescapeString(string(form[1])),
		strings.NewReader(url.Values{"username": {"customer@example.com"}, "password": {"local-password"}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range signIn.Cookies() {
		request.AddCookie(cookie)
	}
	answer, err := browser.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	address, err := answer.Location()
	if err != nil {
		t.Fatalf("Keycloak sends the browser nowhere after the sign-in, status %d", answer.StatusCode)
	}
	return address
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
