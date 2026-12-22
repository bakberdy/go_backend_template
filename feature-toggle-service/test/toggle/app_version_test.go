package toggle_test

import (
	"errors"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestCompareVersions(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want int
	}{
		{"1.10.0", "1.9.0", 1},
		{"1.9.0", "1.10.0", -1},
		{"1.5", "1.5.0", 0},
		{"1.5.0.1", "1.5", 1},
		{"2", "1.99.99", 1},
		{"01.5", "1.5", 0},
		{"0.0.0.999999999", "0.0.1", -1},
	} {
		if got := support.Version(t, tt.a).Compare(support.Version(t, tt.b)); got != tt.want {
			t.Errorf("%s compared with %s = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestWrongVersions(t *testing.T) {
	for _, text := range []string{"", "1.", ".1", "1..2", "v1.5.0", "1.5.0+3", "1.5.0-beta", "1.2.3.4.5", "-1", " 1.5", "1.5\n", "1234567890", "१.५"} {
		if _, err := toggle.ParseVersion(text); !errors.Is(err, toggle.ErrInvalidVersion) {
			t.Errorf("%q: error = %v", text, err)
		}
	}
}

func TestVersionKeepsItsText(t *testing.T) {
	if got := support.JSON(t, support.ParseJSON[toggle.Version](t, `"1.05"`)); got != `"1.05"` {
		t.Errorf("version = %s", got)
	}
}
