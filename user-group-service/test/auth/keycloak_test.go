package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"user-group-service/internal/auth"
	"user-group-service/test/support"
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
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: jose.JSONWebKey{Key: key, KeyID: "key-1"}}, nil)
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
		"iss": testIssuer, "sub": "user-1", "typ": "Bearer", "name": "Test Person",
		"aud": []string{"account", "user-group-service"}, "exp": time.Now().Add(time.Minute).Unix(),
		"resource_access": map[string]any{
			"user-group-service": map[string]any{"roles": []string{auth.RoleViewer}},
			"other":              map[string]any{"roles": []string{auth.RolePublisher}},
		},
	}
	maps.Copy(c, changes)
	return c
}

func TestKeycloak(t *testing.T) {
	key := newKey(t)
	keys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: key.Public(), KeyID: "key-1", Algorithm: "RS256", Use: "sig"},
		}})
	}))
	defer keys.Close()
	keycloak := auth.NewKeycloak(testIssuer, keys.URL)

	bearer := func(changes map[string]any) string {
		return "Bearer " + sign(t, jose.RS256, key, claimsWith(changes))
	}
	caller, err := keycloak.Authenticate(request(bearer(nil)))
	if err != nil {
		t.Fatal(err)
	}
	// Roles of other services must not count.
	if caller.ID != "user-1" || caller.Name != "Test Person" || !slices.Equal(caller.Roles, []string{auth.RoleViewer}) {
		t.Fatalf("caller = %+v", caller)
	}

	refused := map[string]string{
		"no token":         "",
		"other scheme":     "Basic abc",
		"not a token":      "Bearer abc",
		"expired":          bearer(map[string]any{"exp": time.Now().Add(-time.Minute).Unix()}),
		"other realm":      bearer(map[string]any{"iss": "https://id.example.com/realms/app"}),
		"other service":    bearer(map[string]any{"aud": "feature-toggle-service"}),
		"ID token":         bearer(map[string]any{"typ": "ID"}),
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

func TestKeycloakDown(t *testing.T) {
	keys := httptest.NewServer(http.NotFoundHandler())
	keys.Close()
	token := "Bearer " + sign(t, jose.RS256, newKey(t), claimsWith(nil))
	if _, err := auth.NewKeycloak(testIssuer, keys.URL).Authenticate(request(token)); !errors.Is(err, auth.ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

// TestRealKeycloak checks tokens of the development realms in the keycloak
// folder.
func TestRealKeycloak(t *testing.T) {
	issuer := support.KeycloakURL(t) + "/realms/staff"
	keycloak := auth.NewKeycloak(issuer, issuer+"/protocol/openid-connect/certs")

	for _, tt := range []struct{ token, name, role string }{
		{support.PersonToken(t, "staff", "viewer", "access_token"), "Vera Test", auth.RoleViewer},
		{support.PersonToken(t, "staff", "editor", "access_token"), "Egor Test", auth.RoleEditor},
		{support.PersonToken(t, "staff", "publisher", "access_token"), "Petra Test", auth.RolePublisher},
		{support.ServiceToken(t), "service-account-feature-toggle-service", auth.RoleGroupReader},
	} {
		caller, err := keycloak.Authenticate(request("Bearer " + tt.token))
		if err != nil || caller.ID == "" || caller.Name != tt.name || !slices.Equal(caller.Roles, []string{tt.role}) {
			t.Errorf("%s: caller = %+v, error %v", tt.name, caller, err)
		}
	}
	for name, token := range map[string]string{
		"app user":      support.PersonToken(t, "app", "customer@example.com", "access_token"),
		"ID token":      support.PersonToken(t, "staff", "publisher", "id_token"),
		"refresh token": support.PersonToken(t, "staff", "publisher", "refresh_token"),
	} {
		if _, err := keycloak.Authenticate(request("Bearer " + token)); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: error %v, want ErrUnauthenticated", name, err)
		}
	}
}
