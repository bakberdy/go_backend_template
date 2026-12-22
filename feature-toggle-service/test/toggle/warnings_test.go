package toggle_test

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestWarnings(t *testing.T) {
	now := support.Time(t, "2026-12-22T00:00:00Z")
	for _, tt := range []struct {
		name  string
		rules []string // conditions
		never []int    // the rules with a warning
	}{
		{"no rules", nil, nil},
		{"one rule for everyone", []string{`{}`}, nil},
		{"below a rule for everyone", []string{`{}`, `{"groups":["a"]}`, `{}`}, []int{1, 2}},
		{"the narrow rule comes first", []string{`{"groups":["a"]}`, `{}`}, nil},
		{"same group", []string{`{"groups":["a","b"]}`, `{"groups":["b"],"platforms":["ios"]}`}, []int{1}},
		{"one more group", []string{`{"groups":["a"]}`, `{"groups":["a","b"]}`}, nil},
		{"every group has a rule above", []string{`{"groups":["a"]}`, `{"groups":["b"]}`, `{"groups":["a","b"]}`}, []int{2}},
		{"all platforms together", []string{`{"platforms":["ios"]}`, `{"platforms":["android_gms","android_no_gms"]}`, `{}`}, []int{2}},
		{"one platform is left", []string{`{"platforms":["ios"]}`, `{"platforms":["android_gms"]}`, `{}`}, nil},
		{"older version above", []string{`{"min_app_version":"1.5"}`, `{"min_app_version":"1.6"}`}, []int{1}},
		{"newer version above", []string{`{"min_app_version":"1.6"}`, `{"min_app_version":"1.5"}`}, nil},
		{"version 0 is every version", []string{`{"min_app_version":"0"}`, `{}`}, []int{1}},
		{"ended", []string{`{"ends_at":"2026-12-22T00:00:00Z"}`, `{}`}, []int{0}},
		{"starts later", []string{`{"starts_at":"2027-01-01T00:00:00Z"}`}, nil},
		{"the dates of a rule above cover it", []string{`{"starts_at":"2027-01-01T00:00:00Z","ends_at":"2027-02-01T00:00:00Z"}`,
			`{"starts_at":"2027-01-10T00:00:00Z","ends_at":"2027-01-20T00:00:00Z"}`}, []int{1}},
		{"it goes on after the rule above", []string{`{"ends_at":"2027-01-15T00:00:00Z"}`, `{"ends_at":"2027-01-20T00:00:00Z"}`}, nil},
		{"two rules above cover it one after the other", []string{`{"ends_at":"2027-01-15T00:00:00Z"}`,
			`{"starts_at":"2027-01-15T00:00:00Z","ends_at":"2027-01-20T00:00:00Z"}`, `{"ends_at":"2027-01-20T00:00:00Z"}`}, []int{2}},
		{"a moment between two rules above", []string{`{"ends_at":"2027-01-15T00:00:00Z"}`,
			`{"starts_at":"2027-01-15T00:00:01Z"}`, `{}`}, nil},
		{"it matched only in the past", []string{`{"starts_at":"2026-12-01T00:00:00Z"}`, `{"starts_at":"2026-11-01T00:00:00Z"}`}, []int{1}},
		{"different conditions leave a gap", []string{`{"platforms":["ios"],"min_app_version":"2"}`, `{"platforms":["ios"]}`}, nil},
	} {
		tested := toggle.Toggle{}
		for _, when := range tt.rules {
			tested.Rules = append(tested.Rules, toggle.Rule{When: support.ParseJSON[toggle.When](t, when)})
		}
		var want []string
		for _, rule := range tt.never {
			want = append(want, fmt.Sprintf("rules[%d]", rule))
		}
		if got := slices.Sorted(maps.Keys(tested.Warnings(now))); !slices.Equal(got, want) {
			t.Errorf("%s: warnings for %v, want %v", tt.name, got, want)
		}
	}
}

// Rules with random conditions are compared with a search that simply tries
// every request that could make a difference.
func TestWarningsAgreeWithEveryRequest(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	now := support.Time(t, "2026-12-22T00:00:00Z")
	day := func(n int) time.Time { return now.AddDate(0, 0, n) }
	versions := []toggle.Version{{}, support.Version(t, "1"), support.Version(t, "2")}
	platforms := []toggle.Platform{toggle.IOS, toggle.AndroidGMS, toggle.AndroidNoGMS}
	groups := []string{"a", "b", "c"}
	some := func(chance float64) bool { return random.Float64() < chance }

	warned := 0
	for range 3000 {
		tested := toggle.Toggle{}
		for range 1 + random.IntN(5) {
			var when toggle.When
			for _, group := range groups {
				if some(.25) {
					when.Groups = append(when.Groups, group)
				}
			}
			for _, platform := range platforms {
				if some(.3) {
					when.Platforms = append(when.Platforms, platform)
				}
			}
			if some(.4) {
				when.MinAppVersion = &versions[random.IntN(3)]
			}
			first := random.IntN(5) - 2 // two days ago to two days from now
			if some(.4) {
				start := day(first)
				when.StartsAt = &start
			}
			if some(.4) {
				end := day(first + 1 + random.IntN(3))
				when.EndsAt = &end
			}
			tested.Rules = append(tested.Rules, toggle.Rule{When: when})
		}

		reached := map[string]bool{}
		for _, platform := range platforms {
			for _, version := range versions {
				for set := range 8 {
					var member []string
					for i, group := range groups {
						if set&(1<<i) != 0 {
							member = append(member, group)
						}
					}
					for n := range 7 {
						_, rule := tested.Evaluate(toggle.Request{Platform: platform, Version: version, Groups: member, Time: day(n)})
						reached[fmt.Sprintf("rules[%d]", rule)] = true
					}
				}
			}
		}
		warnings := tested.Warnings(now)
		warned += len(warnings)
		for i := range tested.Rules {
			field := fmt.Sprintf("rules[%d]", i)
			if (warnings[field] == "") != reached[field] {
				t.Fatalf("%s of %s: warning %q, but it matches a request: %v", field, support.JSON(t, tested.Rules), warnings[field], reached[field])
			}
		}
	}
	if warned < 500 {
		t.Errorf("only %d warnings, so the test proves little", warned)
	}
}
