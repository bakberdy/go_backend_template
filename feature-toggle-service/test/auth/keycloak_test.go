package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/test/support"
)

const testIssuer = "https://id.example.com/realms/staff"

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func sign(t *testing.T, alg jose.SignatureAlgorithm, key any, claims map[string]any) string {
	t.Helper()
	return signAs(t, "key-1", alg, key, claims)
}

func signAs(t *testing.T, keyID string, alg jose.SignatureAlgorithm, key any, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: jose.JSONWebKey{Key: key, KeyID: keyID}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	token, err := signature.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func request(authorization string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	return r
}

func claimsWith(changes map[string]any) map[string]any {
	c := map[string]any{
		"iss": testIssuer, "sub": "user-1", "typ": "Bearer", "name": "Test Person", "preferred_username": "test", "azp": "admin-panel",
		"aud": []string{"account", "feature-toggle-service"}, "exp": time.Now().Add(time.Minute).Unix(),
		"resource_access": map[string]any{
			"feature-toggle-service": map[string]any{"roles": []string{auth.RoleViewer}},
			"other":                  map[string]any{"roles": []string{auth.RolePublisher}},
		},
	}
	maps.Copy(c, changes)
	return c
}

// keyServer offers public keys the way Keycloak does.
type keyServer struct {
	*httptest.Server
	keys      atomic.Pointer[jose.JSONWebKeySet]
	downloads atomic.Int32
}

func newKeyServer(t *testing.T, keyID string, key *rsa.PrivateKey) *keyServer {
	t.Helper()
	server := &keyServer{}
	server.offer(keyID, key)
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		server.downloads.Add(1)
		_ = json.NewEncoder(w).Encode(server.keys.Load())
	}))
	t.Cleanup(server.Close)
	return server
}

// offer replaces every key with this one.
func (s *keyServer) offer(keyID string, key *rsa.PrivateKey) {
	s.keys.Store(&jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: key.Public(), KeyID: keyID, Algorithm: "RS256", Use: "sig"},
	}})
}

func TestKeycloak(t *testing.T) {
	key := newKey(t)
	keys := newKeyServer(t, "key-1", key)
	keycloak := auth.NewKeycloak(testIssuer, keys.URL, publicURL)

	bearer := func(changes map[string]any) string {
		return "Bearer " + sign(t, jose.RS256, key, claimsWith(changes))
	}
	caller, err := keycloak.Authenticate(request(bearer(nil)))
	if err != nil {
		t.Fatal(err)
	}
	// Roles of other services must not count.
	if caller.ID != "user-1" || caller.Name != "Test Person" || caller.Username != "test" || caller.Client != "admin-panel" ||
		!slices.Equal(caller.Roles, []string{auth.RoleViewer}) {
		t.Fatalf("caller = %+v", caller)
	}
	// The user name can be an e-mail address, so it never fills in for the name.
	if caller, err := keycloak.Authenticate(request(bearer(map[string]any{"name": nil}))); err != nil || caller.Name != "" || caller.Username != "test" {
		t.Errorf("without a name: caller = %+v, error %v", caller, err)
	}

	refused := map[string]string{
		"no token":         "",
		"other scheme":     "Basic " + sign(t, jose.RS256, key, claimsWith(nil)),
		"not a token":      "Bearer abc",
		"expired":          bearer(map[string]any{"exp": time.Now().Add(-time.Minute).Unix()}),
		"other realm":      bearer(map[string]any{"iss": "https://id.example.com/realms/app"}),
		"other service":    bearer(map[string]any{"aud": "user-group-service"}),
		"ID token":         bearer(map[string]any{"typ": "ID"}),
		"no client":        bearer(map[string]any{"azp": ""}),
		"foreign key":      "Bearer " + sign(t, jose.RS256, newKey(t), claimsWith(nil)),
		"shared secret":    "Bearer " + sign(t, jose.HS256, []byte("0123456789abcdef0123456789abcdef"), claimsWith(nil)),
		"other algorithms": "Bearer " + sign(t, jose.PS256, key, claimsWith(nil)),
	}
	for name, authorization := range refused {
		t.Run(name, func(t *testing.T) {
			if _, err := keycloak.Authenticate(request(authorization)); !errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, auth.ErrUnavailable) {
				t.Fatalf("error = %v, want ErrUnauthenticated", err)
			}
		})
	}

	// Known keys keep working while Keycloak is down.
	keys.Close()
	if _, err := keycloak.Authenticate(request(bearer(nil))); err != nil {
		t.Fatalf("known key without Keycloak: %v", err)
	}
}

func TestSecondFactor(t *testing.T) {
	t.Parallel()
	key := newKey(t)
	keycloak := auth.NewKeycloak(testIssuer, newKeyServer(t, "key-1", key).URL, publicURL)
	authenticate := func(changes map[string]any) (auth.Caller, error) {
		return keycloak.Authenticate(request("Bearer " + sign(t, jose.RS256, key, claimsWith(changes))))
	}

	for _, tt := range []struct {
		name   string
		claims map[string]any
		want   bool
	}{
		{"passkey", map[string]any{"amr": []string{"pwd", "pop"}}, true},
		{"authenticator app", map[string]any{"amr": []string{"pwd", "otp"}}, true},
		{"password alone", map[string]any{"amr": []string{"pwd"}}, false},
		{"unknown method", map[string]any{"amr": []string{"pwd", "OTP", "sms"}}, false},
		{"nothing in it", map[string]any{"amr": []string{}}, false},
		{"null", map[string]any{"amr": nil}, false},
		{"no claim", nil, false},
	} {
		if caller, err := authenticate(tt.claims); err != nil || caller.SecondFactor != tt.want {
			t.Errorf("%s: second factor %v, error %v, want %v", tt.name, caller.SecondFactor, err, tt.want)
		}
	}
	if _, err := authenticate(map[string]any{"amr": "otp"}); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("a text instead of a list: error %v, want ErrUnauthenticated", err)
	}
}

func TestNewKeysWorkWithoutARestart(t *testing.T) {
	t.Parallel()
	oldKey, newKey := newKey(t), newKey(t)
	keys := newKeyServer(t, "old", oldKey)
	keycloak := auth.NewKeycloak(testIssuer, keys.URL, publicURL)
	if _, err := keycloak.Authenticate(request("Bearer " + signAs(t, "old", jose.RS256, oldKey, claimsWith(nil)))); err != nil {
		t.Fatal(err)
	}

	keys.offer("new", newKey)
	token := "Bearer " + signAs(t, "new", jose.RS256, newKey, claimsWith(nil))
	var err error
	for range 50 { // new keys are downloaded at most once a second
		if _, err = keycloak.Authenticate(request(token)); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("a token with the new key is refused after 5 seconds: %v", err)
}

// Anybody can send tokens with unknown keys. They must not become as many
// requests to Keycloak.
func TestUnknownKeysAskKeycloakRarely(t *testing.T) {
	t.Parallel()
	key, foreign := newKey(t), newKey(t)
	keys := newKeyServer(t, "key-1", key)
	keycloak := auth.NewKeycloak(testIssuer, keys.URL, publicURL)

	tokens := make([]string, 100)
	for i := range tokens {
		tokens[i] = "Bearer " + signAs(t, fmt.Sprint("unknown-", i), jose.RS256, foreign, claimsWith(nil))
	}
	start := time.Now()
	for _, token := range tokens {
		if _, err := keycloak.Authenticate(request(token)); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("error = %v, want ErrUnauthenticated", err)
		}
	}
	if most := 1 + int32(time.Since(start)/time.Second); keys.downloads.Load() > most {
		t.Errorf("%d tokens caused %d downloads, want at most %d", len(tokens), keys.downloads.Load(), most)
	}
	if _, err := keycloak.Authenticate(request("Bearer " + sign(t, jose.RS256, key, claimsWith(nil)))); err != nil {
		t.Errorf("a right token is refused after the wrong ones: %v", err)
	}
}

func TestKeycloakDown(t *testing.T) {
	keys := httptest.NewServer(http.NotFoundHandler())
	keys.Close()
	token := "Bearer " + sign(t, jose.RS256, newKey(t), claimsWith(nil))
	if _, err := auth.NewKeycloak(testIssuer, keys.URL, publicURL).Authenticate(request(token)); !errors.Is(err, auth.ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

// TestRealKeycloak checks tokens of the development realms in the keycloak
// folder. Each realm refuses the tokens of the other one.
func TestRealKeycloak(t *testing.T) {
	realm := func(name string) *auth.Keycloak {
		issuer := support.KeycloakURL(t) + "/realms/" + name
		return auth.NewKeycloak(issuer, issuer+"/protocol/openid-connect/certs", publicURL)
	}
	staff, app := realm("staff"), realm("app")
	customer := support.PersonToken(t, "app", "customer@example.com", "access_token")
	viewer := support.PersonToken(t, "staff", "viewer", "access_token")

	for _, tt := range []struct {
		realm                         *auth.Keycloak
		token, name, username, client string
		roles                         []string
	}{
		{staff, viewer, "Vera Test", "viewer", "local-cli", []string{auth.RoleViewer}},
		{staff, support.PersonToken(t, "staff", "editor", "access_token"), "Egor Test", "editor", "local-cli", []string{auth.RoleEditor}},
		{staff, support.PersonToken(t, "staff", "publisher", "access_token"), "Petra Test", "publisher", "local-cli", []string{auth.RolePublisher}},
		{staff, support.ServiceToken(t, "local-service"), "", "service-account-local-service", "local-service", []string{auth.RoleToggleReader}},
		{app, customer, "Clara Test", "customer@example.com", "local-cli", nil},
	} {
		caller, err := tt.realm.Authenticate(request("Bearer " + tt.token))
		employee := tt.realm == staff && tt.client == "local-cli"
		if err != nil || caller.ID == "" || caller.Name != tt.name || caller.Username != tt.username || caller.Client != tt.client || !slices.Equal(caller.Roles, tt.roles) || caller.SecondFactor != employee {
			t.Errorf("%s: caller = %+v, error %v", tt.username, caller, err)
		}
	}
	for _, tt := range []struct {
		name  string
		realm *auth.Keycloak
		token string
	}{
		{"app user in the realm of the staff", staff, customer},
		{"ID token", staff, support.PersonToken(t, "staff", "publisher", "id_token")},
		{"refresh token", staff, support.PersonToken(t, "staff", "publisher", "refresh_token")},
		{"service without a role here", staff, support.ServiceToken(t, "feature-toggle-service")},
		{"employee in the realm of the app users", app, viewer},
		{"ID token of an app user", app, support.PersonToken(t, "app", "customer@example.com", "id_token")},
	} {
		if _, err := tt.realm.Authenticate(request("Bearer " + tt.token)); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: error %v, want ErrUnauthenticated", tt.name, err)
		}
	}
}

// TestRefreshTokensWorkOnce checks a setting of both development realms: a
// refresh token that was already used is refused, and its session ends. In a
// Keycloak created before this setting, switch it on by hand: keycloak/README.md
// says where.
func TestRefreshTokensWorkOnce(t *testing.T) {
	for realm, person := range map[string]string{"staff": "viewer", "app": "customer@example.com"} {
		t.Run(realm, func(t *testing.T) {
			first := support.PersonToken(t, realm, person, "refresh_token")
			second, refusal := support.Renew(t, realm, first)
			if second == "" || second == first {
				t.Fatalf("the first renewal gave no new token, refusal %q", refusal)
			}
			for _, used := range []struct{ name, token string }{
				{"the used token", first},
				{"the new token of the same session", second},
			} {
				if next, refusal := support.Renew(t, realm, used.token); next != "" || refusal != "invalid_grant" {
					t.Errorf("%s: renewed %v, refusal %q, want invalid_grant", used.name, next != "", refusal)
				}
			}
		})
	}
}

// TestAppUsersChangeOnlyTheirPassword checks the development realm app: whoever
// knows the password of an account opens the page for a new password, but no
// other, and doesn't reach the account pages. In a Keycloak created before this
// setting, close them by hand: keycloak/README.md says where.
func TestAppUsersChangeOnlyTheirPassword(t *testing.T) {
	if address := support.AskForPage(t, "UPDATE_PASSWORD"); address.Query().Get("execution") != "UPDATE_PASSWORD" {
		t.Errorf("the page for a new password doesn't open, but %s", address)
	}
	for _, page := range []string{
		"UPDATE_EMAIL", "UPDATE_PROFILE", "CONFIGURE_TOTP", "CONFIGURE_RECOVERY_AUTHN_CODES",
		"webauthn-register", "webauthn-register-passwordless", "delete_credential", "delete_account", "idp_link",
	} {
		if address := support.AskForPage(t, page); address.Query().Get("kc_action_status") != "error" {
			t.Errorf("%s: Keycloak sends the browser to %s, want the app with an error", page, address)
		}
	}

	wantNoAccountPages(t, "app", support.PersonToken(t, "app", "customer@example.com", "access_token"))
}

// TestStaffNeedASecondFactor checks the development realm staff: a password alone
// gives no token and doesn't reach the pages that could take the second factor
// away. A Keycloak created before this setting has to start again from nothing:
// keycloak/README.md says how.
func TestStaffNeedASecondFactor(t *testing.T) {
	token := support.PanelToken(t, "viewer")
	if token == "" {
		t.Fatal("the password alone signs in at the admin panel")
	}
	issuer := support.KeycloakURL(t) + "/realms/staff"
	caller, err := auth.NewKeycloak(issuer, issuer+"/protocol/openid-connect/certs", publicURL).Authenticate(request("Bearer " + token))
	if err != nil || caller.Name != "Vera Test" || caller.Client != "admin-panel" || !caller.SecondFactor {
		t.Errorf("password and code: caller = %+v, error %v", caller, err)
	}

	for _, client := range []string{"admin-cli", "admin-panel", "security-admin-console"} {
		if refusal := support.PasswordRefusal(t, "staff", client, "viewer"); refusal == "" {
			t.Errorf("%s gives a token for the password alone", client)
		}
	}
	wantNoAccountPages(t, "staff", token)
	wantNoAccountPages(t, "staff", support.PersonToken(t, "staff", "viewer", "access_token"))
}

// wantNoAccountPages checks that Keycloak's account pages and their API are
// switched off in a realm.
func wantNoAccountPages(t *testing.T, realm, token string) {
	t.Helper()
	for _, page := range []string{"", "/sessions/devices", "/credentials"} {
		r, err := http.NewRequest("GET", support.KeycloakURL(t)+"/realms/"+realm+"/account"+page, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Accept", "application/json")
		answer, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		answer.Body.Close()
		if answer.StatusCode != http.StatusNotFound {
			t.Errorf("realm %s, account%s: status %d, want 404", realm, page, answer.StatusCode)
		}
	}
}
