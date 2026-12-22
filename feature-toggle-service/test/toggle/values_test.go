package toggle_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestValues(t *testing.T) {
	service := newService(support.NewFakeStore(), &support.FakeGroups{Groups: []string{"testers"}})
	for _, changes := range []map[string]string{
		{"name": `"a_bool"`, "type": `"bool"`, "default": `true`},
		{"name": `"an_int"`, "type": `"int"`, "default": `5`, "rules": `[{"when":{"platforms":["ios"]},"value":7}]`},
		{"name": `"a_string"`, "type": `"string"`, "default": `"none"`, "rules": `[{"when":{"min_app_version":"2"},"value":"new"}]`},
		{"name": `"archived"`, "type": `"bool"`, "default": `true`},
	} {
		must(t)(service.Create(t.Context(), support.ParseJSON[toggle.Draft](t, draft(t, "bool", changes)), by))
	}
	must(t)(service.Archive(t.Context(), "archived", by))

	for _, tt := range []struct{ platform, version, want string }{
		{"ios", "1.5.0", `{"a_bool":true,"a_string":"none","an_int":7}`},
		{"android_gms", "2.0.0", `{"a_bool":true,"a_string":"new","an_int":5}`},
	} {
		revision, values, err := service.Values(t.Context(), toggle.Query{Platform: tt.platform, AppVersion: tt.version})
		if got := support.JSON(t, values); err != nil || revision != 5 || got != tt.want {
			t.Errorf("%s %s: revision %d, values %s, error %v, want %s", tt.platform, tt.version, revision, got, err, tt.want)
		}
	}
	value, err := service.Value(t.Context(), "an_int", toggle.Query{Platform: "ios", AppVersion: "1"})
	if err != nil || value != toggle.ValueOf(int64(7)) {
		t.Errorf("value = %v, error %v", value, err)
	}
	for _, name := range []string{"archived", "unknown", ""} {
		if _, err := service.Value(t.Context(), name, toggle.Query{Platform: "ios", AppVersion: "1"}); !errors.Is(err, toggle.ErrNotFound) {
			t.Errorf("%q: error = %v, want ErrNotFound", name, err)
		}
	}
}

func TestWrongQueries(t *testing.T) {
	service := newService(support.NewFakeStore(), &support.FakeGroups{})
	must(t)(service.Create(t.Context(), withGroups(t, "badge"), by))
	for _, tt := range []struct {
		query toggle.Query
		want  error
	}{
		{toggle.Query{Platform: "", AppVersion: "1"}, toggle.ErrInvalidPlatform},
		{toggle.Query{Platform: "web", AppVersion: "1"}, toggle.ErrInvalidPlatform},
		{toggle.Query{Platform: "ios", AppVersion: ""}, toggle.ErrInvalidVersion},
		{toggle.Query{Platform: "ios", AppVersion: "one"}, toggle.ErrInvalidVersion},
		{toggle.Query{Platform: "ios", AppVersion: "1", UserID: "a b"}, toggle.ErrInvalidUserID},
		{toggle.Query{Platform: "ios", AppVersion: "1", UserID: strings.Repeat("a", 129)}, toggle.ErrInvalidUserID},
		{toggle.Query{Platform: "ios", AppVersion: "1", UserID: strings.Repeat("é", 128)}, nil},
	} {
		_, _, err := service.Values(t.Context(), tt.query)
		_, oneErr := service.Value(t.Context(), "badge", tt.query)
		if !errors.Is(err, tt.want) || !errors.Is(oneErr, tt.want) {
			t.Errorf("%+v: errors %v and %v, want %v", tt.query, err, oneErr, tt.want)
		}
	}
}

// Only the toggle that is asked for decides whether the groups are needed.
func TestValueAsksForGroupsOnlyIfItsToggleNeedsThem(t *testing.T) {
	groups := &support.FakeGroups{Members: map[string][]string{"anna": {"testers"}}}
	service, _ := startGroups(t, groups)
	must(t)(service.Create(t.Context(), withGroups(t, "simple"), by))
	for _, tt := range []struct {
		name, userID string
		value        bool
		lookups      int
	}{
		{"simple", "anna", false, 0}, {"badge", "", false, 0}, {"badge", "anna", true, 1}, {"profile", "anna", true, 1},
	} {
		value, err := service.Value(t.Context(), tt.name, toggle.Query{UserID: tt.userID, Platform: "ios", AppVersion: "1"})
		if err != nil || value != toggle.ValueOf(tt.value) || lookups(groups) != tt.lookups {
			t.Errorf("%s for %q = %v with %d lookups, want %v with %d (error %v)", tt.name, tt.userID, value, lookups(groups), tt.value, tt.lookups, err)
		}
	}
}

func TestRefresh(t *testing.T) {
	store := support.NewFakeStore()
	query := toggle.Query{Platform: "ios", AppVersion: "1"}
	other := newService(store, &support.FakeGroups{}) // another instance
	must(t)(other.Create(t.Context(), withGroups(t, "badge"), by))

	service := newService(store, &support.FakeGroups{})
	_, _, valuesErr := service.Values(t.Context(), query)
	_, valueErr := service.Value(t.Context(), "badge", query)
	for _, err := range []error{service.Ready(), valuesErr, valueErr} {
		if !errors.Is(err, toggle.ErrNotLoaded) {
			t.Errorf("error before the first load = %v, want ErrNotLoaded", err)
		}
	}
	refresh := func(wantLoads int, wantToggles int) {
		t.Helper()
		before := store.Loads()
		if err := service.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
		_, values, err := service.Values(t.Context(), query)
		if loads := store.Loads() - before; loads != wantLoads || len(values) != wantToggles || err != nil || service.Ready() != nil {
			t.Errorf("%d loads and %d toggles, want %d and %d (error %v)", loads, len(values), wantLoads, wantToggles, err)
		}
	}
	refresh(1, 1)
	refresh(0, 1) // nothing has changed
	must(t)(other.Create(t.Context(), withGroups(t, "profile"), by))
	refresh(1, 2)

	// Without the database the toggles in memory go on answering.
	broken := errors.New("database is down")
	store.Fail(broken)
	if err := service.Refresh(t.Context()); !errors.Is(err, broken) {
		t.Errorf("error = %v, want %v", err, broken)
	}
	if _, values, err := service.Values(t.Context(), query); err != nil || len(values) != 2 || service.Ready() != nil {
		t.Errorf("values without a database = %v, error %v", values, err)
	}
	if err := newService(store, &support.FakeGroups{}).Refresh(t.Context()); !errors.Is(err, broken) {
		t.Errorf("error of the first load = %v, want %v", err, broken)
	}
}

// The race detector watches this test.
func TestReadWhileTogglesChange(t *testing.T) {
	groups := &support.FakeGroups{Members: map[string][]string{"anna": {"testers"}}}
	service, _ := startGroups(t, groups)
	var changes, reads sync.WaitGroup
	done := make(chan struct{})
	for range 4 {
		reads.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				if on, _ := badge(t, service, "anna"); !on {
					t.Error("anna lost her group")
					return
				}
			}
		})
	}
	for _, name := range []string{"x", "y", "z"} {
		changes.Go(func() {
			created, err := service.Create(t.Context(), withGroups(t, name, "testers"), by)
			for i := 0; i < 50 && err == nil; i++ {
				created, err = service.Update(t.Context(), name, withGroups(t, name), created.Revision, by)
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
	changes.Wait()
	close(done)
	reads.Wait()
}
