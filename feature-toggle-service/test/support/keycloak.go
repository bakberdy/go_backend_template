package support

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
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

// PasswordRefusal asks for a token with nothing but the password of a test user
// and returns the code with which Keycloak refuses it.
func PasswordRefusal(t *testing.T, realm, client, user string) string {
	t.Helper()
	answer := askForTokens(t, realm, url.Values{
		"grant_type": {"password"}, "client_id": {client}, "username": {user}, "password": {"local-password"},
	})
	refusal, _ := answer["error"].(string)
	return refusal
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
	browser := openSignIn(t, "app", url.Values{
		"client_id": {"mobile-app"}, "redirect_uri": {"com.acme.app:/oauth2redirect"},
		"code_challenge": {strings.Repeat("x", 43)}, "kc_action": {page},
	})
	browser.send(url.Values{"username": {"customer@example.com"}, "password": {"local-password"}})
	if browser.address == nil {
		t.Fatal("Keycloak sends the browser nowhere after the sign-in")
	}
	return browser.address
}

// PanelToken signs a test user of the realm staff in as the admin panel does, on
// Keycloak's page: with the password and a code from the authenticator app. The
// token is empty if the password alone was enough.
func PanelToken(t *testing.T, user string) string {
	t.Helper()
	const redirect = "http://localhost:3000/test"
	verifier := rand.Text() + rand.Text()
	challenge := sha256.Sum256([]byte(verifier))
	browser := openSignIn(t, "staff", url.Values{
		"client_id": {"admin-panel"}, "redirect_uri": {redirect},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
	})
	browser.send(url.Values{"username": {user}, "password": {"local-password"}})
	if browser.address != nil {
		return ""
	}
	// Each code works only once, and two wrong ones within a second lock the
	// account. If this one was used in the last run, the next one already works.
	for _, try := range []struct{ pause, ahead time.Duration }{{0, 0}, {time.Second, codeLife}, {codeLife, codeLife}} {
		if browser.address == nil {
			time.Sleep(try.pause)
			browser.send(url.Values{"otp": {code(time.Now().Add(try.ahead))}})
		}
	}
	if browser.address == nil {
		t.Fatal("Keycloak accepts no code of the authenticator app")
	}
	return token(t, "staff", "access_token", url.Values{
		"grant_type": {"authorization_code"}, "client_id": {"admin-panel"}, "redirect_uri": {redirect},
		"code": {browser.address.Query().Get("code")}, "code_verifier": {verifier},
	})
}

// codeLife is how long an authenticator app shows the same code.
const codeLife = 30 * time.Second

// code is what the authenticator app of the test users shows at this time.
func code(at time.Time) string {
	key, _ := base32.StdEncoding.DecodeString(strings.Repeat("LOCALKEY", 4)) // from staff-realm.json
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, at.Unix()/int64(codeLife.Seconds()))
	sum := mac.Sum(nil)
	digits := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", digits%1_000_000)
}

// browser is somebody on Keycloak's pages.
type browser struct {
	t       *testing.T
	cookies map[string]*http.Cookie
	page    []byte
	address *url.URL // where Keycloak sends the browser, or nil while it shows a page
}

func openSignIn(t *testing.T, realm string, query url.Values) *browser {
	t.Helper()
	query.Set("response_type", "code")
	query.Set("scope", "openid")
	query.Set("code_challenge_method", "S256")
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.visit("GET", KeycloakURL(t)+"/realms/"+realm+"/protocol/openid-connect/auth?"+query.Encode(), nil)
	return b
}

// send fills in the form of the page.
func (b *browser) send(form url.Values) {
	b.t.Helper()
	action := regexp.MustCompile(`<form[^>]+action="([^"]+)"`).FindSubmatch(b.page)
	if action == nil {
		b.t.Fatalf("Keycloak shows no form for %s", slices.Sorted(maps.Keys(form)))
	}
	b.visit("POST", html.UnescapeString(string(action[1])), form)
}

func (b *browser) visit(method, address string, form url.Values) {
	b.t.Helper()
	request, err := http.NewRequest(method, address, strings.NewReader(form.Encode()))
	if err != nil {
		b.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range b.cookies {
		request.AddCookie(cookie)
	}
	// Keycloak marks its cookies as secure, so a cookie jar wouldn't send them here.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := client.Do(request)
	if err != nil {
		b.t.Fatal(err)
	}
	defer answer.Body.Close()
	for _, cookie := range answer.Cookies() {
		b.cookies[cookie.Name] = cookie
	}
	if b.page, err = io.ReadAll(answer.Body); err != nil {
		b.t.Fatal(err)
	}
	if b.address, err = answer.Location(); err != nil {
		b.address = nil
	}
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
