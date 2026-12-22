package usergroupclient_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/internal/usergroupclient"
)

func token() (string, error) { return "secret-token", nil }

// answering returns the address of a server that gives always the same answer,
// and the last request it got.
func answering(t *testing.T, status int, answer string) (address string, last *string) {
	t.Helper()
	last = new(string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*last = fmt.Sprintf("%s %s %s %s", r.Method, r.RequestURI, r.Header.Get("Authorization"), body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(server.Close)
	return server.URL, last
}

func TestRequests(t *testing.T) {
	type result struct {
		groups []string
		err    error
	}
	groupsOfUser := func(c *usergroupclient.Client) result {
		groups, err := c.GroupsOfUser(t.Context(), "a/b?c")
		return result{groups, err}
	}
	addUses := func(c *usergroupclient.Client) result {
		return result{nil, c.AddUses(t.Context(), "badge", []string{"beta", "testers"})}
	}
	replaceUses := func(c *usergroupclient.Client) result {
		groups, err := c.ReplaceUses(t.Context(), map[string][]string{"badge": {"beta"}})
		return result{groups, err}
	}
	for _, tt := range []struct {
		name   string
		call   func(*usergroupclient.Client) result
		status int
		answer string
		sent   string
		want   result
	}{
		{"groups", groupsOfUser, 200, `{"groups":["beta","testers"]}`,
			"GET /internal/users/a%2Fb%3Fc/groups Bearer secret-token ", result{groups: []string{"beta", "testers"}}},
		{"no groups", groupsOfUser, 200, `{"groups":[]}`,
			"GET /internal/users/a%2Fb%3Fc/groups Bearer secret-token ", result{groups: []string{}}},
		{"add", addUses, 204, "",
			`POST /internal/group-uses Bearer secret-token {"groups":["beta","testers"],"item":"badge"}`, result{}},
		{"add unknown", addUses, 422, `{"code":"unknown_groups","message":"No.","unknown_groups":["beta"]}`,
			`POST /internal/group-uses Bearer secret-token {"groups":["beta","testers"],"item":"badge"}`, result{err: toggle.UnknownGroupsError{"beta"}}},
		{"replace", replaceUses, 200, `{"unknown_groups":["beta"]}`,
			`PUT /internal/group-uses Bearer secret-token {"uses":{"badge":["beta"]}}`, result{groups: []string{"beta"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			address, sent := answering(t, tt.status, tt.answer)
			if got := tt.call(usergroupclient.New(address+"/", token)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
			if *sent != tt.sent {
				t.Errorf("sent %q, want %q", *sent, tt.sent)
			}
		})
	}
}

// Whatever goes wrong, the caller learns that the groups are unavailable, and
// the text for the log has the reason but not the user.
func TestFailures(t *testing.T) {
	stopped := httptest.NewServer(http.NotFoundHandler())
	stopped.Close()
	silent, err := net.Listen("tcp", "127.0.0.1:0") // accepts connections and says nothing
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	answer := func(status int, body string) string {
		address, _ := answering(t, status, body)
		return address
	}
	noToken := func() (string, error) { return "", errors.New("no valid token") }
	for _, tt := range []struct {
		name, address string
		token         func() (string, error)
		reason        string
	}{
		{"refused", answer(403, `{"code":"forbidden","message":"No."}`), token, "answered 403 forbidden"},
		{"broken", answer(502, `<html>`), token, "answered 502"},
		{"moved", answer(302, ``), token, "answered 302"},
		{"no JSON", answer(200, `<html>`), token, "read the answer"},
		{"empty", answer(200, ``), token, "read the answer"},
		{"stopped", stopped.URL, token, "connection refused"},
		{"silent", "http://" + silent.Addr().String(), token, "deadline exceeded"},
		{"wrong address", "http://groups:port", token, "invalid port"},
		{"no token", answer(200, `{"groups":["testers"]}`), noToken, "no valid token"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
			defer cancel()
			groups, err := usergroupclient.New(tt.address, tt.token).GroupsOfUser(ctx, "user-1")
			if !errors.Is(err, toggle.ErrGroupsUnavailable) || !strings.Contains(err.Error(), tt.reason) || groups != nil {
				t.Errorf("groups %v, error %v, want %q", groups, err, tt.reason)
			}
			if err != nil && (strings.Contains(err.Error(), "user-1") || strings.Contains(err.Error(), "secret-token")) {
				t.Errorf("the error names the user or the token: %v", err)
			}
		})
	}
}

func TestWithoutSignIn(t *testing.T) {
	address, sent := answering(t, 200, `{"groups":[]}`)
	if _, err := usergroupclient.New(address, nil).GroupsOfUser(t.Context(), "u"); err != nil || *sent != "GET /internal/users/u/groups  " {
		t.Errorf("sent %q, error %v", *sent, err)
	}
}

// A new connection takes a good part of the 50 milliseconds that a lookup has.
func TestConnectionsAreUsedAgain(t *testing.T) {
	const parallel, rounds = 60, 10
	var opened atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(5 * time.Millisecond) // so that all requests of a round overlap
		_, _ = io.WriteString(w, `{"groups":["testers"]}`+strings.Repeat(" ", 10_000))
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	server.Start()
	defer server.Close()
	client := usergroupclient.New(server.URL, token)
	for range rounds {
		var wait sync.WaitGroup
		for range parallel {
			wait.Go(func() {
				if groups, err := client.GroupsOfUser(t.Context(), "u"); err != nil || !slices.Equal(groups, []string{"testers"}) {
					t.Errorf("groups %v, error %v", groups, err)
				}
			})
		}
		wait.Wait()
	}
	if count := opened.Load(); count > 2*parallel {
		t.Errorf("%d requests opened %d connections, want about %d", parallel*rounds, count, parallel)
	}
}
