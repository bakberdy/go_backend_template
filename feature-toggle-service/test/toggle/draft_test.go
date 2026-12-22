package toggle_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

// create saves a toggle from JSON in an empty store.
func create(t *testing.T, draft string) (toggle.Toggle, error) {
	t.Helper()
	groups := &support.FakeGroups{Groups: []string{"testers", "beta"}}
	return newService(support.NewFakeStore(), groups).Create(t.Context(), support.ParseJSON[toggle.Draft](t, draft), by)
}

// wrongFields returns the names of the fields that a ValidationError lists.
func wrongFields(err error) []string {
	var validation *toggle.ValidationError
	if !errors.As(err, &validation) {
		return nil
	}
	return slices.Sorted(maps.Keys(validation.Fields))
}

// draft returns a right draft of a type with some fields changed. A change to
// nothing removes the field.
func draft(t *testing.T, kind string, changes map[string]string) string {
	t.Helper()
	fields := map[string]json.RawMessage{
		"name": json.RawMessage(`"badge"`), "category": json.RawMessage(`"seasonal"`), "type": json.RawMessage(`"` + kind + `"`),
		"default": json.RawMessage(map[string]string{"bool": `false`, "int": `0`, "string": `""`}[kind]),
		"rules":   json.RawMessage(`[]`), "owner": json.RawMessage(`"mobile"`),
	}
	for field, value := range changes {
		if value == "" {
			delete(fields, field)
		} else {
			fields[field] = json.RawMessage(value)
		}
	}
	return support.JSON(t, fields)
}

func text(length int) string { return `"` + strings.Repeat("é", length) + `"` }

func TestDraftFields(t *testing.T) {
	list := func(n int, item string) string {
		return "[" + strings.TrimSuffix(strings.Repeat(item+",", n), ",") + "]"
	}
	numbered := func(n int) string {
		var items []string
		for i := range n {
			items = append(items, fmt.Sprintf(`"group_%d"`, i))
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	when := func(conditions string) map[string]string {
		return map[string]string{"rules": `[{"when":{},"value":true},{"when":` + conditions + `,"value":true}]`}
	}
	for _, tt := range []struct {
		name, kind string
		changes    map[string]string
		wrong      []string
	}{
		{"smallest bool", "bool", nil, nil},
		{"smallest int", "int", nil, nil},
		{"smallest string", "string", nil, nil},
		{"empty", "bool", map[string]string{"name": "", "category": "", "type": "", "default": "", "rules": "", "owner": ""},
			[]string{"category", "name", "owner", "rules", "type"}},

		{"name with capitals", "bool", map[string]string{"name": `"newBadge"`}, []string{"name"}},
		{"longest name", "bool", map[string]string{"name": `"` + strings.Repeat("a", 64) + `"`}, nil},
		{"too long name", "bool", map[string]string{"name": `"` + strings.Repeat("a", 65) + `"`}, []string{"name"}},
		{"wrong category", "bool", map[string]string{"category": `"Seasonal"`}, []string{"category"}},
		{"unknown category", "bool", map[string]string{"category": `"unknown"`}, []string{"category"}},
		{"longest texts", "bool", map[string]string{"description": text(1000), "owner": text(100)}, nil},
		{"too long texts", "bool", map[string]string{"description": text(1001), "owner": text(101)}, []string{"description", "owner"}},
		{"owner of spaces", "bool", map[string]string{"owner": `"  "`}, []string{"owner"}},
		{"text the database can't hold", "bool", map[string]string{"description": `"a\u0000b"`}, []string{"description"}},
		{"unknown type", "bool", map[string]string{"type": `"float"`, "min": `1`, "default": `1.5`}, []string{"type"}},
		{"removal date", "bool", map[string]string{"remove_after": `"2028-02-29"`}, nil},
		{"no such day", "bool", map[string]string{"remove_after": `"2027-02-29"`}, []string{"remove_after"}},
		{"year 0", "bool", map[string]string{"remove_after": `"0000-01-01"`}, []string{"remove_after"}},
		{"removal date with a time", "bool", map[string]string{"remove_after": `"2027-02-01T00:00:00Z"`}, []string{"remove_after"}},

		{"text for a bool", "bool", map[string]string{"default": `"yes"`, "rules": `[{"when":{},"value":"yes"}]`}, []string{"default", "rules[0].value"}},
		{"number for a bool", "bool", map[string]string{"default": `0`}, []string{"default"}},
		{"nothing for a bool", "bool", map[string]string{"default": `null`}, []string{"default"}},
		{"fraction", "int", map[string]string{"default": `10.5`}, []string{"default"}},
		{"text for an int", "int", map[string]string{"default": `"10"`}, []string{"default"}},
		{"largest and smallest int", "int", map[string]string{"default": `9007199254740991`, "rules": `[{"when":{},"value":-9007199254740991}]`}, nil},
		{"too large and too small int", "int", map[string]string{"default": `9007199254740992`, "rules": `[{"when":{},"value":-9007199254740992}]`},
			[]string{"default", "rules[0].value"}},
		{"longest value", "string", map[string]string{"default": text(1000)}, nil},
		{"too long value", "string", map[string]string{"default": text(1001)}, []string{"default"}},
		{"bool for a string", "string", map[string]string{"default": `true`}, []string{"default"}},

		{"within limits", "int", map[string]string{"min": `-1`, "max": `1`, "default": `-1`, "rules": `[{"when":{},"value":1}]`}, nil},
		{"outside limits", "int", map[string]string{"min": `-1`, "max": `1`, "default": `-2`, "rules": `[{"when":{},"value":2}]`}, []string{"default", "rules[0].value"}},
		{"only a minimum", "int", map[string]string{"min": `1`, "default": `1000`}, nil},
		{"only one value", "int", map[string]string{"min": `5`, "max": `5`, "default": `5`}, nil},
		{"max less than min", "int", map[string]string{"min": `5`, "max": `4`, "default": `5`}, []string{"default", "max"}},
		{"limits that are no whole numbers", "int", map[string]string{"min": `0.5`, "max": `"9"`}, []string{"max", "min"}},
		{"limits for a bool", "bool", map[string]string{"min": `0`, "max": `1`, "allowed_values": `["a"]`}, []string{"allowed_values", "max", "min"}},
		{"unset limits", "bool", map[string]string{"min": `null`, "max": `null`, "allowed_values": `null`, "description": `null`, "remove_after": `null`}, nil},
		{"allowed values", "string", map[string]string{"allowed_values": `["a","b"]`, "default": `"a"`, "rules": `[{"when":{},"value":"c"}]`}, []string{"rules[0].value"}},
		{"no allowed value", "string", map[string]string{"allowed_values": `[]`}, []string{"allowed_values", "default"}},
		{"repeated allowed value", "string", map[string]string{"allowed_values": `["","a","a"]`}, []string{"allowed_values"}},
		{"too many allowed values", "string", map[string]string{"allowed_values": strings.Replace(numbered(101), "group_0", "", 1)}, []string{"allowed_values"}},
		{"allowed values for an int", "int", map[string]string{"allowed_values": `["1"]`}, []string{"allowed_values"}},

		{"most rules", "bool", map[string]string{"rules": list(50, `{"when":{},"value":true}`)}, nil},
		{"too many rules", "bool", map[string]string{"rules": list(51, `{"when":{},"value":true}`)}, []string{"rules"}},
		{"rule without conditions or value", "bool", map[string]string{"rules": `[{}]`}, []string{"rules[0].value", "rules[0].when"}},
		{"all conditions", "bool", when(`{"groups":["testers","beta"],"platforms":["ios","android_gms","android_no_gms"],"min_app_version":"1.10","starts_at":"2026-12-20T00:00:00Z","ends_at":"2026-12-20T00:00:01Z"}`), nil},
		{"unset conditions", "bool", when(`{"groups":null,"platforms":null,"min_app_version":null,"starts_at":null,"ends_at":null}`), nil},
		{"empty conditions", "bool", when(`{"groups":[],"platforms":[],"min_app_version":"","starts_at":"","ends_at":""}`),
			[]string{"rules[1].when.ends_at", "rules[1].when.groups", "rules[1].when.min_app_version", "rules[1].when.platforms", "rules[1].when.starts_at"}},
		{"repeated conditions", "bool", when(`{"groups":["beta","testers","beta"],"platforms":["ios","ios"]}`), []string{"rules[1].when.groups", "rules[1].when.platforms"}},
		{"wrong conditions", "bool", when(`{"groups":["Beta"],"platforms":["android"],"min_app_version":"1.5.0-beta"}`),
			[]string{"rules[1].when.groups", "rules[1].when.min_app_version", "rules[1].when.platforms"}},
		{"too many groups", "bool", when(`{"groups":` + numbered(21) + `}`), []string{"rules[1].when.groups"}},
		{"unknown groups", "bool", when(`{"groups":["testers","unknown"]}`), []string{"rules[1].when.groups"}},
		{"date instead of a time", "bool", when(`{"starts_at":"2026-12-20"}`), []string{"rules[1].when.starts_at"}},
		{"a time after the year 9999 in UTC", "bool", when(`{"ends_at":"9999-12-31T23:59:59-01:00"}`), []string{"rules[1].when.ends_at"}},
		{"ends when it starts", "bool", when(`{"starts_at":"2026-12-20T00:00:00Z","ends_at":"2026-12-20T05:00:00+05:00"}`), []string{"rules[1].when.ends_at"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := create(t, draft(t, tt.kind, tt.changes))
			if wrong := wrongFields(err); !slices.Equal(wrong, tt.wrong) || (err == nil) != (tt.wrong == nil) {
				t.Errorf("wrong fields = %v, want %v (error %v)", wrong, tt.wrong, err)
			}
		})
	}
}

// What was sent comes back, with the times in UTC.
func TestDraftBecomesAToggle(t *testing.T) {
	created, err := create(t, strings.Replace(support.SeasonalAnimation, "2026-12-20T00:00:00Z", "2026-12-20T05:00:00+05:00", 1))
	if err != nil {
		t.Fatal(err)
	}
	sent := support.ParseJSON[map[string]any](t, support.SeasonalAnimation)
	sent["description"], sent["archived"], sent["revision"] = "", false, 1
	if got, want := support.JSON(t, support.ParseJSON[map[string]any](t, support.JSON(t, created))), support.JSON(t, sent); got != want {
		t.Errorf("toggle = %s\nwant %s", got, want)
	}
}
