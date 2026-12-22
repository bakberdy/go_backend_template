package toggle_test

import (
	"context"
	"errors"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestPreview(t *testing.T) {
	groups := &support.FakeGroups{Groups: []string{"testers"}, Members: map[string][]string{"anna": {"testers"}}}
	service := newService(support.NewFakeStore(), groups)
	must(t)(service.Create(t.Context(), support.ParseJSON[toggle.Draft](t, support.SeasonalAnimation), by))
	must(t)(service.Create(t.Context(), withGroups(t, "simple"), by))

	for _, tt := range []struct {
		name, userID, platform, version, at string
		value                               string
		rule                                int
	}{
		{"tester", "anna", "android_gms", "1.4.0", "2026-12-01T00:00:00Z", "fireworks", 0},
		{"other user", "boris", "android_gms", "1.10.0", "2026-12-25T00:00:00Z", "happy_new_year", 2},
		{"nobody signed in", "", "ios", "1.5.0", "2026-12-25T00:00:00Z", "fireworks", 1},
		{"default", "boris", "ios", "1.5.0", "2027-01-15T00:00:00Z", "none", -1},
	} {
		query := toggle.Query{UserID: tt.userID, Platform: tt.platform, AppVersion: tt.version}
		value, rule, err := service.Preview(t.Context(), "seasonal_animation", query, support.Time(t, tt.at))
		if err != nil || value != toggle.ValueOf(tt.value) || rule != tt.rule {
			t.Errorf("%s: %v of rule %d, want %s of rule %d (error %v)", tt.name, value, rule, tt.value, tt.rule, err)
		}
	}

	// A preview never shows a value that may be wrong.
	at := support.Time(t, "2026-12-25T00:00:00Z")
	query := toggle.Query{UserID: "anna", Platform: "ios", AppVersion: "1"}
	groups.Before = func(context.Context, string) error { return toggle.ErrGroupsUnavailable }
	if _, _, err := service.Preview(t.Context(), "seasonal_animation", query, at); !errors.Is(err, toggle.ErrGroupsUnavailable) {
		t.Errorf("error = %v, want ErrGroupsUnavailable", err)
	}
	if _, rule, err := service.Preview(t.Context(), "simple", query, at); err != nil || rule != -1 {
		t.Errorf("a toggle without groups: rule %d, error %v", rule, err)
	}

	if _, _, err := service.Preview(t.Context(), "simple", toggle.Query{Platform: "web", AppVersion: "1"}, at); !errors.Is(err, toggle.ErrInvalidPlatform) {
		t.Errorf("error = %v, want ErrInvalidPlatform", err)
	}
	if _, _, err := service.Preview(t.Context(), "unknown", query, at); !errors.Is(err, toggle.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
	must(t)(service.Archive(t.Context(), "simple", by))
	if _, _, err := service.Preview(t.Context(), "simple", query, at); !errors.Is(err, toggle.ErrArchived) {
		t.Errorf("error = %v, want ErrArchived", err)
	}
}
