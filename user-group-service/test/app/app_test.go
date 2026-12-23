package app_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"user-group-service/internal/app"
	"user-group-service/test/support"
)

// client opens a connection for each request. A spare connection that sent no
// request would delay the end of the service by 5 seconds.
var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

// publicURL is another address than the real one of a service in these tests, as
// if a proxy stood before it.
const publicURL = "https://api.example.com/groups"

// run runs the service until ctx ends and returns its log.
func run(ctx context.Context, settings map[string]string) (string, error) {
	var log bytes.Buffer
	getenv := func(name string) string { return settings[name] }
	err := app.Run(ctx, getenv, slog.New(slog.NewJSONHandler(&log, nil)))
	return log.String(), err
}

// start starts the service on a free port and waits until it is ready. stop
// ends it and returns its log; the end of the test does the same.
func start(t *testing.T, settings map[string]string) (address string, stop func() string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	settings["HTTP_ADDR"] = listener.Addr().String()
	address = "http://" + settings["HTTP_ADDR"]

	ctx, cancel := context.WithCancel(context.Background())
	var log string
	var running sync.WaitGroup
	running.Go(func() { log, err = run(ctx, settings) })
	stop = func() string {
		cancel()
		running.Wait()
		if err != nil {
			t.Errorf("the service ended with an error: %v", err)
		}
		return log
	}
	t.Cleanup(func() { stop() })

	for range 200 {
		if response, err := client.Get(address + "/readyz"); err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusNoContent {
				return address, stop
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the service isn't ready after 10 seconds")
	return "", nil
}

// send returns the status and the body of an answer. The token may be empty.
func send(t *testing.T, method, address, token, body string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(answer)
}

// get returns the status of a GET request.
func get(t *testing.T, address, token string) int {
	t.Helper()
	status, _ := send(t, "GET", address, token, "")
	return status
}

func TestStartsOnAnEmptyDatabaseAndStops(t *testing.T) {
	t.Parallel()
	address, stop := start(t, map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": support.DatabaseURL(t),
	})
	if status := get(t, address+"/admin/groups", ""); status != http.StatusOK {
		t.Errorf("groups without sign-in = %d, want 200", status)
	}
	log := stop()
	if !strings.Contains(log, "sign-in is off") || !strings.Contains(log, "service finished") {
		t.Errorf("log = %s", log)
	}
}

// The keys of Keycloak are loaded at the first token, so the service doesn't
// wait for Keycloak.
func TestAsksForSignInWithoutKeycloak(t *testing.T) {
	t.Parallel()
	address, stop := start(t, map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t),
		"OIDC_ISSUER": "https://127.0.0.1:1/realms/staff", "PUBLIC_URL": publicURL,
	})
	for _, path := range []string{"/admin/groups", "/internal/users/user-1/groups"} {
		if status := get(t, address+path, ""); status != http.StatusUnauthorized {
			t.Errorf("%s without a token = %d, want 401", path, status)
		}
	}
	if log := stop(); strings.Contains(log, "sign-in is off") {
		t.Errorf("log = %s", log)
	}
}

func TestSignInWithRealKeycloak(t *testing.T) {
	t.Parallel()
	address, _ := start(t, map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t),
		"OIDC_ISSUER": support.KeycloakURL(t) + "/realms/staff", "PUBLIC_URL": publicURL,
	})
	viewer, service := support.PersonToken(t, "staff", "viewer", "access_token"), support.ServiceToken(t)
	for _, tt := range []struct {
		name, token, path string
		want              int
	}{
		{"viewer", viewer, "/admin/groups", 200},
		{"viewer", viewer, "/internal/users/user-1/groups", 403},
		{"service", service, "/internal/users/user-1/groups", 200},
		{"service", service, "/admin/groups", 403},
	} {
		if status := get(t, address+tt.path, tt.token); status != tt.want {
			t.Errorf("%s: %s = %d, want %d", tt.name, tt.path, status, tt.want)
		}
	}
}

// TestTokenOfADevice signs an employee in on a phone. Keycloak ties the token to
// the key of the phone, and the service wants a signature of that key.
func TestTokenOfADevice(t *testing.T) {
	t.Parallel()
	address, _ := start(t, map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t),
		"OIDC_ISSUER": support.KeycloakURL(t) + "/realms/staff", "PUBLIC_URL": publicURL,
	})
	phone, thief := support.NewDevice(t), support.NewDevice(t)
	token := phone.Token("staff", "viewer")
	const path = "/admin/groups"
	for _, tt := range []struct {
		name, scheme, proof string
		want                int
	}{
		{"the phone", "DPoP ", phone.Sign("GET", publicURL+path, token, nil), 200},
		{"copied token", "DPoP ", "", 401},
		{"copied token as a plain one", "Bearer ", "", 401},
		{"copied token with the key of a thief", "DPoP ", thief.Sign("GET", publicURL+path, token, nil), 401},
		{"signature for another request", "DPoP ", phone.Sign("GET", address+path, token, nil), 401},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request, err := http.NewRequest("GET", address+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", tt.scheme+token)
			if tt.proof != "" {
				request.Header.Set("DPoP", tt.proof)
			}
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != tt.want {
				t.Errorf("status %d, want %d", response.StatusCode, tt.want)
			}
		})
	}
}

// The token says which service uses a group. An admin sees that name when the
// group can't be archived.
func TestUsesNameTheServiceOfTheToken(t *testing.T) {
	t.Parallel()
	address, _ := start(t, map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t),
		"OIDC_ISSUER": support.KeycloakURL(t) + "/realms/staff", "PUBLIC_URL": publicURL,
	})
	editor, service := support.PersonToken(t, "staff", "editor", "access_token"), support.ServiceToken(t)
	for _, step := range []struct {
		method, path, token, body string
		status                    int
		answer                    string // a part of it
	}{
		{"POST", "/admin/groups", editor, `{"key":"testers","name":"Testers"}`, 201, `"testers"`},
		{"POST", "/internal/group-uses", service, `{"item":"badge","groups":["testers"]}`, 204, ""},
		{"POST", "/admin/groups/testers/archive", editor, "", 409, `[{"service":"feature-toggle-service","item":"badge"}]`},
		{"PUT", "/internal/group-uses", service, `{"uses":{}}`, 200, `"unknown_groups":[]`},
		{"POST", "/admin/groups/testers/archive", editor, "", 200, `"archived":true`},
	} {
		status, answer := send(t, step.method, address+step.path, step.token, step.body)
		if status != step.status || !strings.Contains(answer, step.answer) {
			t.Fatalf("%s %s = %d %s, want %d with %s", step.method, step.path, status, answer, step.status, step.answer)
		}
	}
}

// wantError runs a service that can't start. It must end by itself, without
// telling the password of the database, which always contains "secret".
func wantError(t *testing.T, reason string, changes map[string]string) {
	t.Helper()
	settings := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": "postgres://user:%40secret@127.0.0.1:1/nothing",
	}
	maps.Copy(settings, changes)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	log, err := run(ctx, settings)
	if err == nil || !strings.HasPrefix(err.Error(), reason+": ") || ctx.Err() != nil {
		t.Errorf("error = %v, want %q", err, reason)
	}
	if err != nil && strings.Contains(err.Error()+log, "secret") {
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
				"DATABASE_URL": tt.address, "PUBLIC_URL": publicURL,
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
