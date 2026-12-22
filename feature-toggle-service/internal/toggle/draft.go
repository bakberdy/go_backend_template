package toggle

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxKeyLength         = 64
	maxNameLength        = 100
	maxDescriptionLength = 1000
	maxTextLength        = 1000
	maxAllowedValues     = 100
	maxRules             = 50
	maxGroupsPerRule     = 20
	// maxInt is the largest whole number that JavaScript holds exactly.
	maxInt = 1<<53 - 1
)

// Draft is a toggle as a person sends it. Nothing in it is checked yet.
type Draft struct {
	Name          string      `json:"name"`
	Category      string      `json:"category"`
	Description   string      `json:"description"`
	Type          Type        `json:"type"`
	AllowedValues []string    `json:"allowed_values"`
	Min           *Value      `json:"min"`
	Max           *Value      `json:"max"`
	Default       Value       `json:"default"`
	Rules         []DraftRule `json:"rules"`
	Owner         string      `json:"owner"`
	RemoveAfter   string      `json:"remove_after"`
}

type DraftRule struct {
	When  *DraftWhen `json:"when"`
	Value Value      `json:"value"`
}

// DraftWhen keeps apart a condition that isn't set, which is nil, and an empty
// one. An empty one is refused: it could make a rule fit everyone by mistake.
type DraftWhen struct {
	Groups        []string `json:"groups"`
	Platforms     []string `json:"platforms"`
	MinAppVersion *string  `json:"min_app_version"`
	StartsAt      *string  `json:"starts_at"`
	EndsAt        *string  `json:"ends_at"`
}

// invalidToggle returns nil when no field is wrong.
func invalidToggle(fields map[string]string) error {
	if len(fields) == 0 {
		return nil
	}
	return &ValidationError{"The toggle can't be saved.", fields}
}

// check returns the toggle that the draft describes and what is wrong with it,
// by field.
func (d Draft) check() (Toggle, map[string]string) {
	problems := map[string]string{}
	t := Toggle{
		Name: d.Name, Category: d.Category, Description: d.Description, Type: d.Type, Default: d.Default,
		Rules: make([]Rule, len(d.Rules)), Owner: d.Owner, RemoveAfter: d.RemoveAfter,
	}
	if !validKey(d.Name) {
		problems["name"] = keyProblem
	}
	if !validKey(d.Category) {
		problems["category"] = "Must be the key of a category."
	}
	if !validText(d.Description, maxDescriptionLength) {
		problems["description"] = "Must have at most 1000 characters."
	}
	if !validName(d.Owner) {
		problems["owner"] = nameProblem
	}
	if date, err := time.Parse(time.DateOnly, d.RemoveAfter); d.RemoveAfter != "" && (err != nil || date.Year() < 1) {
		problems["remove_after"] = "Must be a date such as 2027-02-01."
	}
	d.checkLimits(&t, problems)
	if problem := t.valueProblem(d.Default); problem != "" {
		problems["default"] = problem
	}

	if d.Rules == nil {
		problems["rules"] = "Is required. An empty list gives everyone the default."
	} else if len(d.Rules) > maxRules {
		problems["rules"] = "Must have at most 50 rules."
	}
	for i, rule := range d.Rules {
		field := fmt.Sprintf("rules[%d].", i)
		if problem := t.valueProblem(rule.Value); problem != "" {
			problems[field+"value"] = problem
		}
		t.Rules[i].Value = rule.Value
		if rule.When == nil {
			problems[field+"when"] = "Is required. An empty object fits every request."
		} else {
			t.Rules[i].When = rule.When.check(field+"when.", problems)
		}
	}
	return t, problems
}

// checkLimits checks the type and the limits that this type can have.
func (d Draft) checkLimits(t *Toggle, problems map[string]string) {
	if !slices.Contains([]Type{TypeBool, TypeInt, TypeString}, d.Type) {
		problems["type"] = "Must be bool, int or string."
		return
	}
	if d.AllowedValues != nil {
		isText := func(text string) bool { return validText(text, maxTextLength) }
		if d.Type != TypeString {
			problems["allowed_values"] = "Only a string toggle can have allowed values."
		} else if !validList(d.AllowedValues, maxAllowedValues, isText) {
			problems["allowed_values"] = "Must have 1 to 100 different texts of at most 1000 characters."
		}
		t.AllowedValues = d.AllowedValues
	}
	limit := func(field string, value *Value) *int64 {
		if value == nil {
			return nil
		}
		number, ok := value.whole()
		switch {
		case d.Type != TypeInt:
			problems[field] = "Only an int toggle can have this limit."
		case !ok:
			problems[field] = wholeProblem
		default:
			return &number
		}
		return nil
	}
	t.Min, t.Max = limit("min", d.Min), limit("max", d.Max)
	if t.Min != nil && t.Max != nil && *t.Min > *t.Max {
		problems["max"] = "Must not be less than min."
	}
}

// check returns the conditions and adds what is wrong with them to problems.
func (d DraftWhen) check(field string, problems map[string]string) When {
	when := When{Groups: d.Groups}
	if d.Groups != nil && !validList(d.Groups, maxGroupsPerRule, validKey) {
		problems[field+"groups"] = "Must have 1 to 20 different keys of groups."
	}
	if d.Platforms != nil {
		isPlatform := func(text string) bool { _, err := ParsePlatform(text); return err == nil }
		if !validList(d.Platforms, len(allPlatforms), isPlatform) {
			problems[field+"platforms"] = "Must have at least one of ios, android_gms and android_no_gms, each only once."
		}
		for _, platform := range d.Platforms {
			when.Platforms = append(when.Platforms, Platform(platform))
		}
	}
	if d.MinAppVersion != nil {
		version, err := ParseVersion(*d.MinAppVersion)
		if err != nil {
			problems[field+"min_app_version"] = "Must be one to four numbers, such as 1.10.0."
		}
		when.MinAppVersion = &version
	}
	moment := func(name string, text *string) *time.Time {
		if text == nil {
			return nil
		}
		at, err := time.Parse(time.RFC3339, *text)
		at = at.UTC()
		if err != nil || at.Year() < 1 || at.Year() > 9999 {
			problems[field+name] = "Must be a time such as 2026-12-20T00:00:00Z."
			return nil
		}
		return &at
	}
	when.StartsAt, when.EndsAt = moment("starts_at", d.StartsAt), moment("ends_at", d.EndsAt)
	if when.StartsAt != nil && when.EndsAt != nil && !when.EndsAt.After(*when.StartsAt) {
		problems[field+"ends_at"] = "Must be later than starts_at."
	}
	return when
}

// valueProblem returns what is wrong with a value of the toggle, or "" when it
// has the right type and is within the limits.
func (t Toggle) valueProblem(v Value) string {
	switch t.Type {
	case TypeBool:
		if v.Type() != TypeBool {
			return "Must be true or false."
		}
	case TypeInt:
		number, ok := v.whole()
		switch {
		case !ok:
			return wholeProblem
		case t.Min != nil && number < *t.Min:
			return fmt.Sprintf("Must be at least %d.", *t.Min)
		case t.Max != nil && number > *t.Max:
			return fmt.Sprintf("Must be at most %d.", *t.Max)
		}
	case TypeString:
		text, ok := v.content.(string)
		switch {
		case !ok || !validText(text, maxTextLength):
			return "Must be a text of at most 1000 characters."
		case t.AllowedValues != nil && !slices.Contains(t.AllowedValues, text):
			return "Must be one of the allowed values."
		}
	}
	return ""
}

// whole returns the whole number that v is, if it is one that every client can
// hold.
func (v Value) whole() (number int64, ok bool) {
	number, ok = v.content.(int64)
	return number, ok && number >= -maxInt && number <= maxInt
}

const (
	keyProblem   = "Must be snake_case, start with a letter and have at most 64 characters."
	nameProblem  = "Must have 1 to 100 characters."
	wholeProblem = "Must be a whole number from -9007199254740991 to 9007199254740991."
)

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

// validKey is the rule for the names of toggles and for the keys of categories
// and groups.
func validKey(key string) bool {
	return len(key) <= maxKeyLength && keyPattern.MatchString(key)
}

func validName(name string) bool {
	return strings.TrimSpace(name) != "" && validText(name, maxNameLength)
}

// validText also refuses what PostgreSQL can't hold as text.
func validText(text string, maxLength int) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0) && utf8.RuneCountInString(text) <= maxLength
}

// validList reports whether a list has at least one item and at most maxLength,
// all different and valid.
func validList(items []string, maxLength int, valid func(string) bool) bool {
	different := slices.Compact(slices.Sorted(slices.Values(items)))
	return len(items) > 0 && len(items) <= maxLength && len(different) == len(items) &&
		!slices.ContainsFunc(items, func(item string) bool { return !valid(item) })
}
