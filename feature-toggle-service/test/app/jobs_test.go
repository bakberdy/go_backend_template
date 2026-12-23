package app_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"feature-toggle-service/test/support"
)

func TestChangeReachesOtherInstances(t *testing.T) {
	t.Parallel()
	settings := map[string]string{"DATABASE_URL": support.DatabaseURL(t)}
	first, second := start(t, settings), start(t, settings)
	first.addToggle(`[]`)
	first.want(200, off, "GET", "/feature-toggles", "") // the instance that saves knows it at once
	second.waitFor("/feature-toggles", 200, off)

	second.want(200, "", "PUT", "/admin/feature-toggles/badge", support.ToggleBody("badge", `[{"when":{},"value":true}]`, 1))
	t.Logf("the change was there after %v", first.waitFor("/feature-toggles", 200, on))
}

// At the start the service sends everything it uses. That repairs what an
// earlier message has missed.
func TestGroupUsesAreSentAtTheStart(t *testing.T) {
	t.Parallel()
	groups := support.StartUserGroupService(t, "anna")
	settings := map[string]string{"DATABASE_URL": support.DatabaseURL(t), "USER_GROUP_SERVICE_URL": groups.URL}
	first := start(t, settings)
	first.addToggle(forTesters)
	first.stop()
	groups.WantUses(t, `{"badge":["testers"]}`)

	lost := map[string][]string{"deleted": {"testers"}}
	if _, err := groups.ReplaceUses(t.Context(), lost); err != nil {
		t.Fatal(err)
	}
	before := len(groups.Calls())
	start(t, settings)
	for range 100 {
		if len(groups.Calls()) > before {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	groups.WantUses(t, `{"badge":["testers"]}`)
}

// The token is renewed before it expires, and a failed attempt is repeated.
func TestTokenIsRenewed(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	keycloak := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		count := asked.Add(1)
		if count == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":"token-%d","token_type":"Bearer","expires_in":3}`, count)
	}))
	defer keycloak.Close()
	groups := support.StartUserGroupService(t, "anna")
	service := start(t, map[string]string{
		"AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t), "USER_GROUP_SERVICE_URL": groups.URL, "OIDC_CLIENT_SECRET": "local-secret",
		"OIDC_ISSUER": "http://127.0.0.1:1/realms/staff", "OIDC_TOKEN_URL": keycloak.URL, "APP_OIDC_ISSUER": "http://127.0.0.1:1/realms/app",
		"PUBLIC_URL": publicURL,
	})
	begin := time.Now()
	for asked.Load() < 4 && time.Since(begin) < 15*time.Second {
		time.Sleep(50 * time.Millisecond)
	}
	// 5 seconds after the failure, and then after two thirds of 3 seconds each.
	if took := time.Since(begin); took < 8*time.Second || took > 11*time.Second {
		t.Errorf("4 attempts took %v, want about 9 seconds", took)
	}
	service.stop()
	if log := service.log.String(); !strings.Contains(log, "no token from Keycloak") || !strings.Contains(log, "503") {
		t.Errorf("the log has no failed attempt: %s", log)
	}
	if tokens := groups.Tokens(); slices.Contains(tokens, "Bearer ") || slices.Contains(tokens, "") {
		t.Errorf("a request had no token: %v", tokens)
	}
}
