package toggle_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

// startGroups returns a service with the toggle badge, which is on for testers,
// and the log. Inside synctest the clock jumps ahead while everybody waits.
func startGroups(t *testing.T, groups *support.FakeGroups) (*toggle.Service, *support.Log) {
	t.Helper()
	groups.Groups = []string{"testers"}
	log := &support.Log{}
	service := toggle.NewService(support.NewFakeStore(), groups, log.Logger())
	must(t)(service.Create(t.Context(), withGroups(t, "badge", "testers"), by))
	must(t)(service.Create(t.Context(), withGroups(t, "profile", "testers"), by))
	return service, log
}

// badge returns what a user gets and how long it took.
func badge(t *testing.T, service *toggle.Service, userID string) (on bool, took time.Duration) {
	t.Helper()
	start := time.Now()
	_, values, err := service.Values(t.Context(), toggle.Query{UserID: userID, Platform: "ios", AppVersion: "1.5.0"})
	if err != nil {
		t.Fatal(err)
	}
	return values["badge"] == toggle.ValueOf(true), time.Since(start)
}

func lookups(groups *support.FakeGroups) (count int) {
	for _, call := range groups.Calls() {
		if strings.HasPrefix(call, "groups of ") {
			count++
		}
	}
	return count
}

func TestGroupsStayFreshFor10Seconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		groups := &support.FakeGroups{Members: map[string][]string{"anna": {"testers"}}}
		service, _ := startGroups(t, groups)
		check := func(step string, wantOn bool, wantLookups int) {
			t.Helper()
			if on, took := badge(t, service, "anna"); on != wantOn || took != 0 || lookups(groups) != wantLookups {
				t.Errorf("%s: on %v after %v with %d lookups, want %v with %d", step, on, took, lookups(groups), wantOn, wantLookups)
			}
		}
		check("first request", true, 1) // one lookup for both toggles
		groups.Members = nil            // Anna leaves the group
		time.Sleep(9999 * time.Millisecond)
		check("almost 10 seconds later", true, 1)
		time.Sleep(time.Millisecond)
		check("10 seconds later", false, 2)
		check("at once again", false, 2)
	})
}

func TestGroupsAreAskedOnlyWhenNeeded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		groups := &support.FakeGroups{}
		service, _ := startGroups(t, groups)
		badge(t, service, "")
		if count := lookups(groups); count != 0 {
			t.Errorf("%d lookups for a request without a user", count)
		}
		for _, name := range []string{"badge", "profile"} {
			must(t)(service.Archive(t.Context(), name, by))
		}
		must(t)(service.Create(t.Context(), withGroups(t, "simple"), by))
		badge(t, service, "anna")
		if count := lookups(groups); count != 0 {
			t.Errorf("%d lookups although no active toggle has a group", count)
		}
	})
}

func TestSlowGroupsDelayARequestBy50Milliseconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		groups := &support.FakeGroups{Members: map[string][]string{"anna": {"testers"}}}
		service, log := startGroups(t, groups)
		var delay time.Duration
		groups.Before = func(ctx context.Context, _ string) error {
			select {
			case <-time.After(delay):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		check := func(step string, wantOn bool, wantTook time.Duration) {
			t.Helper()
			if on, took := badge(t, service, "anna"); on != wantOn || took != wantTook {
				t.Errorf("%s: on %v after %v, want %v after %v", step, on, took, wantOn, wantTook)
			}
		}
		delay = 40 * time.Millisecond
		check("quick enough", true, 40*time.Millisecond)

		time.Sleep(10 * time.Second)
		groups.Members = nil
		delay = 200 * time.Millisecond
		check("too slow: the last known groups count", true, 50*time.Millisecond)
		if !strings.Contains(log.String(), "didn't come in time") {
			t.Errorf("log = %s", log)
		}
		time.Sleep(150 * time.Millisecond)
		check("the late answer counts for the next request", false, 0)

		time.Sleep(10 * time.Second)
		delay = time.Hour
		check("no answer at all", false, 50*time.Millisecond)
		time.Sleep(time.Second)
		if !strings.Contains(log.String(), "can't be read") || strings.Contains(log.String(), "anna") {
			t.Errorf("the log has no failed lookup or names the user: %s", log)
		}
	})
}

func TestUserWithoutKnownGroupsGetsNone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		groups := &support.FakeGroups{Members: map[string][]string{"anna": {"testers"}}}
		service, log := startGroups(t, groups)
		groups.Before = func(context.Context, string) error { return errors.New("connection refused") }
		if on, took := badge(t, service, "anna"); on || took != 0 {
			t.Errorf("on %v after %v, want the default at once", on, took)
		}
		synctest.Wait()
		if !strings.Contains(log.String(), "connection refused") || strings.Contains(log.String(), "anna") {
			t.Errorf("the log has no reason or names the user: %s", log)
		}
		groups.Before = nil
		if on, _ := badge(t, service, "anna"); !on {
			t.Error("a failed lookup is not repeated by the next request")
		}
		groups.Before = func(context.Context, string) error { return errors.New("connection refused") }
		time.Sleep(time.Hour)
		if on, _ := badge(t, service, "anna"); !on {
			t.Error("the last known groups are not used")
		}
	})
}

func TestRequestsOfAUserShareALookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		groups := &support.FakeGroups{Members: map[string][]string{"anna": {"testers"}, "boris": {"testers"}}}
		service, _ := startGroups(t, groups)
		groups.Before = func(context.Context, string) error { time.Sleep(20 * time.Millisecond); return nil }
		var wait sync.WaitGroup
		for _, userID := range slices.Repeat([]string{"anna", "boris"}, 10) {
			wait.Go(func() {
				if on, _ := badge(t, service, userID); !on {
					t.Errorf("%s isn't a tester", userID)
				}
			})
		}
		wait.Wait()
		if count := lookups(groups); count != 2 {
			t.Errorf("%d lookups for 2 users", count)
		}
	})
}

// A request that ends early must not end the lookup that others wait for.
func TestLookupOutlivesItsRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		groups := &support.FakeGroups{Members: map[string][]string{"anna": {"testers"}}}
		service, _ := startGroups(t, groups)
		groups.Before = func(ctx context.Context, _ string) error { time.Sleep(30 * time.Millisecond); return ctx.Err() }
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()
		if _, _, err := service.Values(ctx, toggle.Query{UserID: "anna", Platform: "ios", AppVersion: "1"}); err != nil {
			t.Error(err)
		}
		if on, took := badge(t, service, "anna"); !on || took != 20*time.Millisecond || lookups(groups) != 1 {
			t.Errorf("on %v after %v with %d lookups, want the answer of the first one", on, took, lookups(groups))
		}
	})
}

// The memory for groups has a limit: the users who haven't asked for longest
// are forgotten first.
func TestKnownGroupsHaveALimit(t *testing.T) {
	members := map[string][]string{"early": {"testers"}, "regular": {"testers"}}
	groups := &support.FakeGroups{Members: members}
	service, _ := startGroups(t, groups)
	badge(t, service, "early")
	badge(t, service, "regular")
	for i := range 100_000 {
		badge(t, service, fmt.Sprint("user-", i))
		if i%10_000 == 0 {
			badge(t, service, "regular")
		}
	}
	groups.Before = func(context.Context, string) error { return errors.New("no answer") }
	if on, _ := badge(t, service, "early"); on {
		t.Error("a user who asked before 100,000 others is still known")
	}
	if on, _ := badge(t, service, "regular"); !on {
		t.Error("a user who asks again and again is forgotten")
	}
}
