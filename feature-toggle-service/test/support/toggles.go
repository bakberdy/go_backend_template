package support

import (
	"encoding/json"
	"testing"
	"time"

	"feature-toggle-service/internal/toggle"
)

// SeasonalAnimation is the example of the requirements as a request. It needs
// the category seasonal and the group testers.
const SeasonalAnimation = `{
	"name": "seasonal_animation",
	"category": "seasonal",
	"type": "string",
	"allowed_values": ["none", "happy_new_year", "fireworks"],
	"default": "none",
	"rules": [
		{ "when": { "groups": ["testers"] }, "value": "fireworks" },
		{
			"when": {
				"platforms": ["ios"],
				"min_app_version": "1.5.0",
				"starts_at": "2026-12-20T00:00:00Z",
				"ends_at": "2027-01-10T00:00:00Z"
			},
			"value": "fireworks"
		},
		{
			"when": {
				"min_app_version": "1.5.0",
				"starts_at": "2026-12-20T00:00:00Z",
				"ends_at": "2027-01-10T00:00:00Z"
			},
			"value": "happy_new_year"
		}
	],
	"owner": "mobile",
	"remove_after": "2027-02-01"
}`

// ParseJSON reads a value from JSON.
func ParseJSON[T any](t *testing.T, text string) (value T) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return value
}

// JSON writes a value as JSON.
func JSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Version returns an app version.
func Version(t *testing.T, text string) toggle.Version {
	t.Helper()
	version, err := toggle.ParseVersion(text)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return version
}

// Time returns a time such as 2026-12-20T00:00:00Z.
func Time(t *testing.T, text string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}
	return at
}
