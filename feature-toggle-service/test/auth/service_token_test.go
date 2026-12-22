package auth_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/test/support"
)

func TestServiceToken(t *testing.T) {
	var form url.Values
	status, seconds := http.StatusOK, 300
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			fmt.Fprintf(w, `{"access_token":"token-%d","token_type":"Bearer","expires_in":%d}`, seconds, seconds)
		} else {
			fmt.Fprint(w, `{"error":"unauthorized_client"}`)
		}
	}))
	defer server.Close()
	token := auth.NewServiceToken(server.URL, "local-secret")
	check := func(step, want string) {
		t.Helper()
		if got, err := token.Get(); got != want || (err == nil) != (want != "") {
			t.Errorf("%s: token = %q, error %v, want %q", step, got, err, want)
		}
	}
	check("before the first renewal", "")

	expires, err := token.Renew(t.Context())
	if left := time.Until(expires); err != nil || left < 290*time.Second || left > 300*time.Second {
		t.Fatalf("expires in %v, error %v", left, err)
	}
	if want := "client_id=feature-toggle-service&client_secret=local-secret&grant_type=client_credentials"; form.Encode() != want {
		t.Errorf("request = %s, want %s", form.Encode(), want)
	}
	check("after it", "token-300")

	status = http.StatusUnauthorized
	if _, err := token.Renew(t.Context()); err == nil || !strings.Contains(err.Error(), "unauthorized_client") || strings.Contains(err.Error(), "local-secret") {
		t.Errorf("error = %v, want the reason without the secret", err)
	}
	check("after a failed renewal", "token-300")

	status, seconds = http.StatusOK, 1
	if _, err := token.Renew(t.Context()); err != nil {
		t.Fatal(err)
	}
	check("after the next renewal", "token-1")
	time.Sleep(1100 * time.Millisecond)
	check("expired", "")
}

// Something in front of Keycloak may redirect the request. The secret must not
// go to the other address, and a token from there doesn't count.
func TestServiceTokenFollowsNoRedirect(t *testing.T) {
	var requests atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"foreign","token_type":"Bearer","expires_in":300}`)
	}))
	defer other.Close()
	for _, status := range []int{
		http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
	} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			requests.Store(0)
			server := httptest.NewServer(http.RedirectHandler(other.URL, status))
			defer server.Close()
			token := auth.NewServiceToken(server.URL, "local-secret")
			_, err := token.Renew(t.Context())
			if got, _ := token.Get(); err == nil || got != "" || requests.Load() != 0 {
				t.Errorf("token = %q, error %v, %d requests to the other address", got, err, requests.Load())
			}
		})
	}
}

// The token of the real Keycloak lets this service read groups, and nothing
// else.
func TestServiceTokenOfRealKeycloak(t *testing.T) {
	token := auth.NewServiceToken(support.KeycloakURL(t)+"/realms/staff/protocol/openid-connect/token", "local-secret")
	if _, err := token.Renew(t.Context()); err != nil {
		t.Fatal(err)
	}
	text, err := token.Get()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(text, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Audience any            `json:"aud"`
		Client   string         `json:"azp"`
		Roles    map[string]any `json:"resource_access"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Audience != "user-group-service" || claims.Client != "feature-toggle-service" ||
		fmt.Sprint(claims.Roles) != "map[user-group-service:map[roles:[group-reader]]]" {
		t.Errorf("claims = %+v", claims)
	}
}
