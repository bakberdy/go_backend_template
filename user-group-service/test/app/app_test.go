package app_test

import (
	"bytes"
	"context"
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

// get returns the status of a request. The token may be empty.
func get(t *testing.T, address, token string) int {
	t.Helper()
	request, err := http.NewRequest("GET", address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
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
		"ENVIRONMENT": "production", "AUTH_MODE": "keycloak", "DATABASE_URL": support.DatabaseURL(t),
		"OIDC_ISSUER": "https://127.0.0.1:1/realms/staff",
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
		"OIDC_ISSUER": support.KeycloakURL(t) + "/realms/staff",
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

// wantError runs a service that can't start. It must end by itself.
func wantError(t *testing.T, reason string, changes map[string]string) {
	t.Helper()
	settings := map[string]string{
		"ENVIRONMENT": "development", "AUTH_MODE": "none", "DATABASE_URL": "postgres://user@127.0.0.1:1/nothing",
	}
	maps.Copy(settings, changes)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if _, err := run(ctx, settings); err == nil || !strings.HasPrefix(err.Error(), reason+": ") || ctx.Err() != nil {
		t.Errorf("error = %v, want %q", err, reason)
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

func TestNeedsAFreePort(t *testing.T) {
	t.Parallel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	wantError(t, "serve", map[string]string{"HTTP_ADDR": listener.Addr().String(), "DATABASE_URL": support.DatabaseURL(t)})
}
