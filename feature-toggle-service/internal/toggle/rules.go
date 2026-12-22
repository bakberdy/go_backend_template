package toggle

import (
	"slices"
	"time"
)

// Platform is the kind of device that an app runs on.
type Platform string

const (
	IOS          Platform = "ios"
	AndroidGMS   Platform = "android_gms"    // with Google services
	AndroidNoGMS Platform = "android_no_gms" // without them
)

var allPlatforms = []Platform{IOS, AndroidGMS, AndroidNoGMS}

func ParsePlatform(text string) (Platform, error) {
	if !slices.Contains(allPlatforms, Platform(text)) {
		return "", ErrInvalidPlatform
	}
	return Platform(text), nil
}

// Rule gives its value to the requests that match all its conditions.
type Rule struct {
	When  When  `json:"when"`
	Value Value `json:"value"`
}

// When holds the conditions of a rule. A condition that isn't set isn't checked.
type When struct {
	Groups        []string   `json:"groups,omitempty"`
	Platforms     []Platform `json:"platforms,omitempty"`
	MinAppVersion *Version   `json:"min_app_version,omitempty"`
	StartsAt      *time.Time `json:"starts_at,omitempty"`
	EndsAt        *time.Time `json:"ends_at,omitempty"`
}

// Request is everything that a value depends on.
type Request struct {
	Platform Platform
	Version  Version
	Groups   []string // of the user; none when nobody is signed in
	Time     time.Time
}

// Evaluate returns the value for a request and the index of the rule that gives
// it, which is -1 for the default. The first rule that matches decides.
func (t Toggle) Evaluate(r Request) (value Value, rule int) {
	for i, rule := range t.Rules {
		if rule.When.matches(r) {
			return rule.Value, i
		}
	}
	return t.Default, -1
}

func (w When) matches(r Request) bool {
	isMember := func(group string) bool { return slices.Contains(r.Groups, group) }
	return (w.Groups == nil || slices.ContainsFunc(w.Groups, isMember)) &&
		(w.Platforms == nil || slices.Contains(w.Platforms, r.Platform)) &&
		(w.MinAppVersion == nil || r.Version.Compare(*w.MinAppVersion) >= 0) &&
		(w.StartsAt == nil || !r.Time.Before(*w.StartsAt)) &&
		(w.EndsAt == nil || r.Time.Before(*w.EndsAt))
}
