package toggle_test

import (
	"testing"
	"time"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

// The table of the requirements.
func TestSeasonalAnimation(t *testing.T) {
	animation := support.ParseJSON[toggle.Toggle](t, support.SeasonalAnimation)
	for _, tt := range []struct {
		name     string
		groups   []string
		platform toggle.Platform
		version  string
		at       string
		value    string
		rule     int
	}{
		{"tester with an old version", []string{"testers"}, toggle.AndroidGMS, "1.4.0", "2026-12-01T12:00:00Z", "fireworks", 0},
		{"iOS in the season", nil, toggle.IOS, "1.5.0", "2026-12-25T12:00:00Z", "fireworks", 1},
		{"Android in the season", nil, toggle.AndroidGMS, "1.10.0", "2026-12-25T12:00:00Z", "happy_new_year", 2},
		{"too old version", nil, toggle.IOS, "1.4.0", "2026-12-25T12:00:00Z", "none", -1},
		{"after the season", nil, toggle.IOS, "1.5.0", "2027-01-15T12:00:00Z", "none", -1},
	} {
		value, rule := animation.Evaluate(toggle.Request{
			Platform: tt.platform, Version: support.Version(t, tt.version), Groups: tt.groups, Time: support.Time(t, tt.at),
		})
		if value != toggle.ValueOf(tt.value) || rule != tt.rule {
			t.Errorf("%s: value %v of rule %d, want %s of rule %d", tt.name, value, rule, tt.value, tt.rule)
		}
	}
}

func TestConditions(t *testing.T) {
	start := support.Time(t, "2026-12-20T00:00:00Z")
	request := toggle.Request{
		Platform: toggle.IOS, Version: support.Version(t, "1.10.0"), Groups: []string{"testers", "premium"}, Time: start,
	}
	for _, tt := range []struct {
		name, when string
		matches    bool
	}{
		{"no condition", `{}`, true},
		{"one of the groups", `{"groups":["beta","premium"]}`, true},
		{"none of the groups", `{"groups":["beta"]}`, false},
		{"an empty list, which can't be saved, matches nobody", `{"groups":[]}`, false},
		{"the platform", `{"platforms":["android_gms","ios"]}`, true},
		{"another platform", `{"platforms":["android_gms","android_no_gms"]}`, false},
		{"same version", `{"min_app_version":"1.10.0"}`, true},
		{"older version, number by number", `{"min_app_version":"1.9.0"}`, true},
		{"newer version", `{"min_app_version":"1.10.1"}`, false},
		{"exactly at the start", `{"starts_at":"2026-12-20T00:00:00Z"}`, true},
		{"just before the start", `{"starts_at":"2026-12-20T00:00:00.000001Z"}`, false},
		{"exactly at the end", `{"ends_at":"2026-12-20T00:00:00Z"}`, false},
		{"just before the end", `{"ends_at":"2026-12-20T00:00:00.000001Z"}`, true},
		{"another time zone", `{"starts_at":"2026-12-20T05:00:00+05:00"}`, true},
		{"all match", `{"groups":["testers"],"platforms":["ios"],"min_app_version":"1","starts_at":"2026-01-01T00:00:00Z","ends_at":"2027-01-01T00:00:00Z"}`, true},
		{"all but the group", `{"groups":["beta"],"platforms":["ios"],"min_app_version":"1"}`, false},
		{"all but the version", `{"groups":["testers"],"platforms":["ios"],"min_app_version":"2"}`, false},
	} {
		tested := toggle.Toggle{Default: toggle.ValueOf(false), Rules: []toggle.Rule{
			{When: support.ParseJSON[toggle.When](t, tt.when), Value: toggle.ValueOf(true)},
		}}
		if value, _ := tested.Evaluate(request); value != toggle.ValueOf(tt.matches) {
			t.Errorf("%s: %s matches = %v, want %v", tt.name, tt.when, value, tt.matches)
		}
	}
}

func TestGroupsNeedASignedInUser(t *testing.T) {
	tested := support.ParseJSON[toggle.Toggle](t, `{"default":1,"rules":[{"when":{"groups":["testers"]},"value":2}]}`)
	if value, rule := tested.Evaluate(toggle.Request{Platform: toggle.IOS, Time: time.Now()}); value != toggle.ValueOf(int64(1)) || rule != -1 {
		t.Errorf("value %v of rule %d without a user", value, rule)
	}
}

func TestParsePlatform(t *testing.T) {
	for text, ok := range map[string]bool{"ios": true, "android_gms": true, "android_no_gms": true, "": false, "iOS": false, "web": false} {
		if platform, err := toggle.ParsePlatform(text); (err == nil) != ok || ok && string(platform) != text {
			t.Errorf("%q = %q, error %v", text, platform, err)
		}
	}
}
