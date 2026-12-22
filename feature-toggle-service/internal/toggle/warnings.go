package toggle

import (
	"fmt"
	"time"
)

// Warnings names the rules that can't match any request from now on, such as
// rules[2], and says why.
func (t Toggle) Warnings(now time.Time) map[string]string {
	warnings := map[string]string{}
	for i, rule := range t.Rules {
		field := fmt.Sprintf("rules[%d]", i)
		switch end := rule.When.EndsAt; {
		case end != nil && !now.Before(*end):
			warnings[field] = "This rule has ended, so it never matches."
		case !t.reachable(i, now):
			warnings[field] = "This rule never matches: every request that it fits gets its value from a rule above."
		}
	}
	return warnings
}

// reachable reports whether any request from now on gets its value from a rule.
// It tries only the requests that give the rules above the least chance: a user
// with a single group or none, and the oldest version that the rule accepts. As
// to the time, a rule above can only stop matching at its end, so it is enough
// to try these moments and the first one possible.
func (t Toggle) reachable(rule int, now time.Time) bool {
	when := t.Rules[rule].When

	platforms := when.Platforms
	if platforms == nil {
		platforms = allPlatforms
	}
	groups := [][]string{nil}
	if when.Groups != nil {
		groups = nil
		for _, group := range when.Groups {
			groups = append(groups, []string{group})
		}
	}
	var version Version
	if when.MinAppVersion != nil {
		version = *when.MinAppVersion
	}
	moments := []time.Time{now}
	if when.StartsAt != nil && when.StartsAt.After(now) {
		moments[0] = *when.StartsAt
	}
	for _, above := range t.Rules[:rule] {
		if end := above.When.EndsAt; end != nil && end.After(now) {
			moments = append(moments, *end)
		}
	}

	for _, platform := range platforms {
		for _, group := range groups {
			for _, moment := range moments {
				if _, got := t.Evaluate(Request{platform, version, group, moment}); got == rule {
					return true
				}
			}
		}
	}
	return false
}
