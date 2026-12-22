package toggle_test

import (
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestValueJSON(t *testing.T) {
	for text, want := range map[string]toggle.Value{
		`true`:             toggle.ValueOf(true),
		`false`:            toggle.ValueOf(false),
		`0`:                toggle.ValueOf(int64(0)),
		`-15`:              toggle.ValueOf(int64(-15)),
		`9007199254740993`: toggle.ValueOf(int64(9007199254740993)), // a float would lose the last digit
		`""`:               toggle.ValueOf(""),
		`"<b> & \"é\""`:    toggle.ValueOf(`<b> & "é"`),
		// None of these is a value.
		`null`: {}, `10.5`: {}, `10.0`: {}, `1e3`: {}, `99999999999999999999`: {}, `[1]`: {}, `{"a":1}`: {},
	} {
		value := support.ParseJSON[toggle.Value](t, text)
		if value != want {
			t.Errorf("%s = %v, want %v", text, value, want)
		}
		if again := support.ParseJSON[toggle.Value](t, support.JSON(t, value)); again != value {
			t.Errorf("%s became %v after writing it", text, again)
		}
	}
}

func TestTypeOfValue(t *testing.T) {
	for want, value := range map[toggle.Type]toggle.Value{
		toggle.TypeBool: toggle.ValueOf(false), toggle.TypeInt: toggle.ValueOf(int64(0)), toggle.TypeString: toggle.ValueOf(""), "": {},
	} {
		if got := value.Type(); got != want {
			t.Errorf("type of %v = %q, want %q", value, got, want)
		}
	}
}
