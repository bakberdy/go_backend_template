package app_test

import (
	"context"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"feature-toggle-service/internal/app"
	"feature-toggle-service/test/support"
)

// client opens a connection for each request. A spare connection that sent no
// request would delay the end of the service by 5 seconds.
var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

// run runs the service until ctx ends.
func run(ctx context.Context, settings map[string]string, log *support.Log) error {
	return app.Run(ctx, func(name string) string { return settings[name] }, log.Logger())
}

// publicURL is another address than the real one of a service in these tests, as
// if a proxy stood before it.
const publicURL = "https://api.example.com/toggles"

// instance is a running service.
type instance struct {
	t       *testing.T
	address string
	log     *support.Log
	stop    func() // the end of the test does the same
}

// start starts the service on a free port, without sign-in unless settings say
// something else, and waits until it is ready.
func start(t *testing.T, settings map[string]string) *instance {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	all := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "none", "HTTP_ADDR": listener.Addr().String(), "USER_GROUP_SERVICE_URL": "http://127.0.0.1:1",
	}
	maps.Copy(all, settings)

	ctx, cancel := context.WithCancel(context.Background())
	i := &instance{t: t, address: "http://" + all["HTTP_ADDR"], log: &support.Log{}}
	var running sync.WaitGroup
	running.Go(func() { err = run(ctx, all, i.log) })
	i.stop = func() {
		cancel()
		running.Wait()
		if err != nil {
			t.Errorf("the service ended with an error: %v", err)
		}
	}
	t.Cleanup(i.stop)
	i.waitFor("/readyz", http.StatusNoContent, "")
	return i
}

// send returns the status and the body of an answer. Headers are names followed
// by values.
func (i *instance) send(method, path, body string, headers ...string) (int, string) {
	i.t.Helper()
	request, err := http.NewRequest(method, i.address+path, strings.NewReader(body))
	if err != nil {
		i.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Platform", "ios")
	request.Header.Set("X-App-Version", "1.5.0")
	for n := 0; n < len(headers); n += 2 {
		request.Header.Set(headers[n], headers[n+1])
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err.Error() // the service may not listen yet
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		i.t.Fatal(err)
	}
	return response.StatusCode, string(answer)
}

// want sends a request and checks the status and a part of the answer.
func (i *instance) want(status int, part, method, path, body string, headers ...string) {
	i.t.Helper()
	if got, answer := i.send(method, path, body, headers...); got != status || !strings.Contains(answer, part) {
		i.t.Errorf("%s %s = %d %s, want %d with %s", method, path, got, answer, status, part)
	}
}

// waitFor repeats a GET request until it has this answer, for at most 10
// seconds, and returns how long it took.
func (i *instance) waitFor(path string, status int, part string, headers ...string) time.Duration {
	i.t.Helper()
	begin := time.Now()
	for {
		got, answer := i.send("GET", path, "", headers...)
		if got == status && strings.Contains(answer, part) {
			return time.Since(begin)
		}
		if time.Since(begin) > 10*time.Second {
			i.t.Fatalf("%s = %d %s after 10 seconds, want %d with %s", path, got, answer, status, part)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

const (
	category   = `{"key":"seasonal","name":"Seasonal"}`
	forTesters = `[{"when":{"groups":["testers"]},"value":true}]`
	on, off    = `"badge":{"type":"bool","value":true}`, `"badge":{"type":"bool","value":false}`
)

// addToggle creates the toggle badge, which is off by default, with its
// category.
func (i *instance) addToggle(rules string) {
	i.t.Helper()
	i.want(201, "", "POST", "/admin/categories", category)
	i.want(201, "", "POST", "/admin/feature-toggles", support.ToggleBody("badge", rules, 0))
}

func TestStartsOnAnEmptyDatabaseAndStops(t *testing.T) {
	t.Parallel()
	service := start(t, map[string]string{"DATABASE_URL": support.DatabaseURL(t)})
	service.want(200, `{"toggles":[]}`, "GET", "/admin/feature-toggles", "")
	service.want(200, `{"revision":0,"toggles":{}}`, "GET", "/feature-toggles", "")
	service.stop()
	for _, line := range []string{"sign-in is off", "service finished"} {
		if !strings.Contains(service.log.String(), line) {
			t.Errorf("the log has no %q: %s", line, service.log)
		}
	}
}

// The keys of Keycloak are loaded at the first token, so the service doesn't
// wait for Keycloak.
func TestAsksForSignInWithoutKeycloak(t *testing.T) {
	t.Parallel()
	service := start(t, map[string]string{
		"AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t),
		"OIDC_ISSUER": "https://127.0.0.1:1/realms/staff", "OIDC_CLIENT_SECRET": "local-secret", "APP_OIDC_ISSUER": "https://127.0.0.1:1/realms/app",
		"PUBLIC_URL": publicURL,
	})
	for _, path := range []string{"/admin/feature-toggles", "/internal/feature-toggles/badge"} {
		service.want(401, "unauthenticated", "GET", path, "")
	}
	service.want(200, `"revision":0`, "GET", "/feature-toggles", "")
	service.stop()
	if log := service.log.String(); strings.Contains(log, "sign-in is off") || !strings.Contains(log, "no token from Keycloak") {
		t.Errorf("log = %s", log)
	}
}

// keycloakSettings are the settings for the development realms.
func keycloakSettings(t *testing.T) map[string]string {
	t.Helper()
	keycloak := support.KeycloakURL(t)
	return map[string]string{
		"AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t), "OIDC_CLIENT_SECRET": "local-secret",
		"OIDC_ISSUER": keycloak + "/realms/staff", "APP_OIDC_ISSUER": keycloak + "/realms/app", "PUBLIC_URL": publicURL,
	}
}

func TestSignInWithRealKeycloak(t *testing.T) {
	t.Parallel()
	settings := keycloakSettings(t)
	person := func(realm, name string) string {
		return "Bearer " + support.PersonToken(t, realm, name, "access_token")
	}
	viewer, editor, customer := person("staff", "viewer"), person("staff", "editor"), person("app", "customer@example.com")
	service := "Bearer " + support.ServiceToken(t, "local-service")
	groups := support.StartUserGroupService(t, support.Subject(t, customer))
	settings["USER_GROUP_SERVICE_URL"] = groups.URL
	one := start(t, settings)

	one.want(201, "", "POST", "/admin/categories", category, "Authorization", editor)
	one.want(201, "", "POST", "/admin/feature-toggles", support.ToggleBody("badge", forTesters, 0), "Authorization", editor)
	one.want(200, `"changed_by":{"id":"`+support.Subject(t, editor)+`","name":"Egor Test"}`, "GET", "/admin/feature-toggles/badge/history", "", "Authorization", viewer)
	one.waitFor("/feature-toggles", 200, off)

	const (
		admin    = "/admin/feature-toggles"
		apps     = "/feature-toggles"
		internal = "/internal/feature-toggles/badge?platform=ios&app_version=1"
	)
	for _, tt := range []struct {
		name, token, path string
		status            int
		part              string
	}{
		{"app user", customer, apps, 200, on},
		{"nobody", "", apps, 200, off},
		{"wrong token", "Bearer wrong", apps, 401, "unauthenticated"},
		{"employee", viewer, apps, 401, "unauthenticated"},
		{"service", service, apps, 401, "unauthenticated"},
		{"app user", customer, admin, 401, "unauthenticated"},
		{"app user", customer, internal, 401, "unauthenticated"},
		{"nobody", "", admin, 401, "unauthenticated"},
		{"viewer", viewer, admin, 200, "badge"},
		{"viewer", viewer, internal, 403, "forbidden"},
		{"service", service, internal, 200, `"value":false`},
		{"service", service, internal + "&user_id=" + support.Subject(t, customer), 200, `"value":true`},
		{"service", service, admin, 403, "forbidden"},
	} {
		t.Run(tt.name+" "+tt.path, func(t *testing.T) {
			headers := []string{"X-Debug-User-Id", support.Subject(t, customer)} // counts only without sign-in
			if tt.token != "" {
				headers = append(headers, "Authorization", tt.token)
			}
			if status, answer := one.send("GET", tt.path, "", headers...); status != tt.status || !strings.Contains(answer, tt.part) {
				t.Errorf("answer = %d %s, want %d with %s", status, answer, tt.status, tt.part)
			}
		})
	}
	one.want(403, "forbidden", "POST", "/admin/categories", `{"key":"x","name":"X"}`, "Authorization", viewer)

	// The user group service gets the token of this service, never that of a user.
	for _, token := range groups.Tokens() {
		if got := support.Subject(t, token); got != support.Subject(t, "Bearer "+support.ServiceToken(t, "feature-toggle-service")) {
			t.Errorf("the user group service got the token of %s", got)
		}
	}
	log := one.log.String()
	for _, secret := range append(groups.Tokens(), customer, editor, "local-secret", support.Subject(t, customer)) {
		if strings.Contains(log, strings.TrimPrefix(secret, "Bearer ")) {
			t.Errorf("the log has a token, a secret or a user: %s", log)
		}
	}
}

// TestTokenOfADevice signs an app user in on a phone. Keycloak ties the token to
// the key of the phone, and the service wants a signature of that key.
func TestTokenOfADevice(t *testing.T) {
	t.Parallel()
	phone, thief := support.NewDevice(t), support.NewDevice(t)
	token := phone.Token("app", "customer@example.com")
	settings := keycloakSettings(t)
	settings["USER_GROUP_SERVICE_URL"] = support.StartUserGroupService(t, support.Subject(t, token)).URL
	one := start(t, settings)
	editor := "Bearer " + support.PersonToken(t, "staff", "editor", "access_token")
	one.want(201, "", "POST", "/admin/categories", category, "Authorization", editor)
	one.want(201, "", "POST", "/admin/feature-toggles", support.ToggleBody("badge", forTesters, 0), "Authorization", editor)
	one.waitFor("/feature-toggles", 200, off)

	const address = publicURL + "/feature-toggles"
	proof := phone.Sign("GET", address, token, nil)
	one.want(200, on, "GET", "/feature-toggles", "", "Authorization", "DPoP "+token, "DPoP", proof)
	viewer, admin := phone.Token("staff", "viewer"), "/admin/feature-toggles"
	one.want(200, "badge", "GET", admin, "", "Authorization", "DPoP "+viewer, "DPoP", phone.Sign("GET", publicURL+admin, viewer, nil))
	for name, headers := range map[string][]string{
		"copied token":                         {"Authorization", "DPoP " + token},
		"copied token as a plain one":          {"Authorization", "Bearer " + token},
		"copied token with the key of a thief": {"Authorization", "DPoP " + token, "DPoP", thief.Sign("GET", address, token, nil)},
		"signature for another request":        {"Authorization", "DPoP " + token, "DPoP", phone.Sign("GET", one.address+"/feature-toggles", token, nil)},
	} {
		t.Run(name, func(t *testing.T) {
			if status, answer := one.send("GET", "/feature-toggles", "", headers...); status != 401 || !strings.Contains(answer, "unauthenticated") {
				t.Errorf("answer = %d %s, want 401", status, answer)
			}
		})
	}
	log := one.log.String()
	for _, secret := range []string{token, proof, phone.Thumbprint(), support.Subject(t, token)} {
		if strings.Contains(log, secret) {
			t.Errorf("the log has a token, a signature, a key or a user: %s", log)
		}
	}
}

// Without Keycloak, tokens that it has signed before go on working.
func TestTokensWorkWhileKeycloakIsDown(t *testing.T) {
	t.Parallel()
	settings := keycloakSettings(t)
	address, err := url.Parse(support.KeycloakURL(t))
	if err != nil {
		t.Fatal(err)
	}
	proxy := support.StartProxy(t, address.Host)
	for _, realm := range []struct{ prefix, name string }{{"", "staff"}, {"APP_", "app"}} {
		settings[realm.prefix+"OIDC_KEYS_URL"] = "http://" + proxy.Address + "/realms/" + realm.name + "/protocol/openid-connect/certs"
	}
	one := start(t, settings)
	viewer := "Bearer " + support.PersonToken(t, "staff", "viewer", "access_token")
	customer := "Bearer " + support.PersonToken(t, "app", "customer@example.com", "access_token")
	one.want(200, "", "GET", "/admin/feature-toggles", "", "Authorization", viewer)
	one.want(200, "", "GET", "/feature-toggles", "", "Authorization", customer)
	proxy.Cut(true)
	editor := "Bearer " + support.PersonToken(t, "staff", "editor", "access_token") // of someone new
	for _, token := range []string{viewer, editor} {
		one.want(200, "", "GET", "/admin/feature-toggles", "", "Authorization", token)
	}
	one.want(200, "", "GET", "/feature-toggles", "", "Authorization", customer)
}

// Without the database the apps get answers and people can't change anything.
func TestDatabaseGoesDownAndComesBack(t *testing.T) {
	t.Parallel()
	address, err := url.Parse(support.DatabaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	proxy := support.StartProxy(t, address.Host)
	address.Host = proxy.Address
	one := start(t, map[string]string{"DATABASE_URL": address.String()})
	one.addToggle(`[]`)
	one.waitFor("/feature-toggles", 200, off)

	proxy.Cut(true)
	change := support.ToggleBody("badge", `[{"when":{},"value":true}]`, 1)
	for range 3 {
		one.want(200, off, "GET", "/feature-toggles", "")
		one.want(200, `"value":false`, "GET", "/internal/feature-toggles/badge?platform=ios&app_version=1", "")
		one.want(204, "", "GET", "/readyz", "")
		one.want(500, "internal", "PUT", "/admin/feature-toggles/badge", change)
		one.want(500, "internal", "GET", "/admin/feature-toggles", "")
		time.Sleep(time.Second)
	}
	proxy.Cut(false)
	one.want(200, `"revision":2`, "PUT", "/admin/feature-toggles/badge", change)
	one.want(200, on, "GET", "/feature-toggles", "")
	for range 100 { // the next refresh is up to 2 seconds away
		if strings.Contains(one.log.String(), "refreshed again") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if log := one.log.String(); strings.Count(log, "can't be refreshed") != 1 || !strings.Contains(log, "refreshed again") {
		t.Errorf("the log should have one failure and its end: %s", log)
	}
}

// Without the user group service the apps get answers after a short wait, and
// known users keep their groups.
func TestUserGroupServiceGoesDown(t *testing.T) {
	t.Parallel()
	groups := support.StartUserGroupService(t, "anna")
	proxy := support.StartProxy(t, strings.TrimPrefix(groups.URL, "http://"))
	one := start(t, map[string]string{"DATABASE_URL": support.DatabaseURL(t), "USER_GROUP_SERVICE_URL": "http://" + proxy.Address})
	one.addToggle(forTesters)
	one.want(200, on, "GET", "/feature-toggles", "", "X-Debug-User-Id", "anna")
	one.want(200, off, "GET", "/feature-toggles", "", "X-Debug-User-Id", "boris")

	proxy.Cut(true)
	time.Sleep(10 * time.Second) // until the groups of Anna aren't fresh any more
	for _, tt := range []struct{ user, value string }{{"anna", on}, {"boris", off}, {"new", off}, {"", off}} {
		begin := time.Now()
		one.want(200, tt.value, "GET", "/feature-toggles", "", "X-Debug-User-Id", tt.user)
		if took := time.Since(begin); took > 500*time.Millisecond {
			t.Errorf("the answer for %q took %v", tt.user, took)
		}
	}
	// A change that adds a group is refused, but a toggle can always be switched off.
	one.want(503, "groups_unavailable", "POST", "/admin/feature-toggles", support.ToggleBody("other", forTesters, 0))
	one.want(200, `"revision":2`, "PUT", "/admin/feature-toggles/badge", support.ToggleBody("badge", `[]`, 1))
	one.want(200, off, "GET", "/feature-toggles", "", "X-Debug-User-Id", "anna")
	if log := one.log.String(); !strings.Contains(log, "can't be read") || strings.Contains(log, "anna") {
		t.Errorf("the log has no failed lookup or names a user: %s", log)
	}
}

// wantError runs a service that can't start. It must end by itself, without
// telling the password of the database, which always contains "secret".
func wantError(t *testing.T, reason string, changes map[string]string) {
	t.Helper()
	settings := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": "postgres://user:%40secret@127.0.0.1:1/nothing",
		"USER_GROUP_SERVICE_URL": "http://127.0.0.1:1",
	}
	maps.Copy(settings, changes)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	log := &support.Log{}
	err := run(ctx, settings, log)
	if err == nil || !strings.HasPrefix(err.Error(), reason+": ") || ctx.Err() != nil {
		t.Errorf("error = %v, want %q", err, reason)
	}
	if err != nil && strings.Contains(err.Error()+log.String(), "secret") {
		t.Errorf("the password of the database is in the error or in the log: %v %s", err, log)
	}
}

func TestNeedsSignInInProduction(t *testing.T) {
	t.Parallel()
	wantError(t, "configuration", map[string]string{"ENVIRONMENT": "production"})
}

func TestNeedsADatabase(t *testing.T) {
	t.Parallel()
	wantError(t, "migrate database", nil)
}

func TestNeedsAnEncryptedDatabaseInProduction(t *testing.T) {
	t.Parallel()
	const (
		address  = "postgres://user:secret@127.0.0.1:1/nothing"
		refused  = "open database: DATABASE_URL must use TLS with a checked certificate in production"
		accepted = "migrate database" // it goes on, but no database answers
	)
	for _, tt := range []struct{ name, address, reason string }{
		{"the default", address, refused},
		{"disable", address + "?sslmode=disable", refused},
		{"allow", address + "?sslmode=allow", refused},
		{"prefer", address + "?sslmode=prefer", refused},
		{"require", address + "?sslmode=require", refused},
		{"verify-ca", address + "?sslmode=verify-ca", refused},
		{"verify-full", address + "?sslmode=verify-full", accepted},
		{"two servers", "host=127.0.0.1,localhost port=1 user=user password=secret sslmode=verify-full", accepted},
		{"a socket as the second server", "host=127.0.0.1,/tmp port=1 user=user password=secret sslmode=verify-full", refused},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wantError(t, tt.reason, map[string]string{
				"ENVIRONMENT": "production", "AUTH_MODE": "keycloak", "OIDC_ISSUER": "https://127.0.0.1:1/realms/staff",
				"OIDC_CLIENT_SECRET": "local", "APP_OIDC_ISSUER": "https://127.0.0.1:1/realms/app",
				"USER_GROUP_SERVICE_URL": "https://127.0.0.1:1", "DATABASE_URL": tt.address, "PUBLIC_URL": publicURL,
			})
		})
	}
}

// If a special character isn't encoded, a part of the password counts as another
// part of the address.
func TestAWrongDatabaseAddressStaysSecret(t *testing.T) {
	t.Parallel()
	for _, address := range []string{
		"postgres://user:a@secret@127.0.0.1:1/nothing",
		"postgres://user:/secret@127.0.0.1:1/nothing",
		"postgres://user:a/secret@127.0.0.1:1/nothing",
		"postgres://user:1/secret?a=b@127.0.0.1:1/nothing",
		"postgres://user:a@secret?a=b@127.0.0.1:1/nothing",
		"host=127.0.0.1 port=1 user=user password=a secret",
	} {
		t.Run(address, func(t *testing.T) {
			wantError(t, "open database: DATABASE_URL is wrong", map[string]string{"DATABASE_URL": address})
		})
	}
}

func TestNeedsAFreePort(t *testing.T) {
	t.Parallel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	wantError(t, "serve", map[string]string{"HTTP_ADDR": listener.Addr().String(), "DATABASE_URL": support.DatabaseURL(t)})
}
