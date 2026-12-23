package account_test

import (
	"errors"
	"strings"
	"testing"

	"account-service/internal/account"
	"account-service/test/support"
)

func TestDisplayName(t *testing.T) {
	long := strings.Repeat("ә", 40)
	for _, tt := range []struct {
		name, input, saved string // saved is empty if the name is refused
		err                error
	}{
		{"usual", "Clara Test", "Clara Test", nil},
		{"spaces around it", " \t Clara \n", "Clara", nil},
		{"shortest", "Ян", "Ян", nil},
		{"longest", " " + long + " ", long, nil},
		{"emojis", "Clara 👩‍💻❤️🇰🇿", "Clara 👩‍💻❤️🇰🇿", nil},
		{"Persian", "علی‌رضا", "علی‌رضا", nil},

		{"nothing", "", "", account.ErrInvalidDisplayName},
		{"spaces", "     ", "", account.ErrInvalidDisplayName},
		{"too short", " Я ", "", account.ErrInvalidDisplayName},
		{"too long", long + "ә", "", account.ErrInvalidDisplayName},

		{"line break", "Clara\nTest", "", account.ErrDisplayNameNotAllowed},
		{"line separator", "Clara\u2028Test", "", account.ErrDisplayNameNotAllowed},
		{"paragraph separator", "Clara\u2029Test", "", account.ErrDisplayNameNotAllowed},
		{"zero byte", "Clara\x00Test", "", account.ErrDisplayNameNotAllowed},
		{"other direction", "Clara\u202eTest", "", account.ErrDisplayNameNotAllowed},
		{"space without a width", "Clara\u200bTest", "", account.ErrDisplayNameNotAllowed},
		{"no UTF-8", "Clara\xffTest", "", account.ErrDisplayNameNotAllowed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &support.FakeStore{}
			p, err := account.NewService(store).UpdateProfile(t.Context(), "anna", account.Profile{DisplayName: tt.input})
			if !errors.Is(err, tt.err) || p.DisplayName != tt.saved || store.Profiles["anna"] != p {
				t.Errorf("answer %+q, saved %+q, error %v, want %+q, error %v", p, store.Profiles["anna"], err, tt.saved, tt.err)
			}
		})
	}
}

// Until a user saves a name, the one from the sign-in counts.
func TestNameFromTheSignIn(t *testing.T) {
	store := &support.FakeStore{Profiles: map[string]account.Profile{"boris": {DisplayName: "Боря"}}}
	service := account.NewService(store)
	for _, tt := range []struct{ user, signInName, want string }{
		{"anna", "Anna Test", "Anna Test"},
		{"anna", " Anna ", "Anna"},
		{"anna", "", ""},
		{"anna", strings.Repeat("Anna", 11), ""},
		{"anna", "An\nna", ""},
		{"boris", "Boris Test", "Боря"},
		{"boris", "", "Боря"},
	} {
		if p, err := service.Profile(t.Context(), tt.user, tt.signInName); err != nil || p.DisplayName != tt.want {
			t.Errorf("%s, signed in as %q: name %q, error %v, want %q", tt.user, tt.signInName, p.DisplayName, err, tt.want)
		}
	}
	if len(store.Profiles) != 1 {
		t.Errorf("reading a profile saved something: %v", store.Profiles)
	}
}

func TestProfileWithoutADatabase(t *testing.T) {
	broken := errors.New("no database")
	service := account.NewService(&support.FakeStore{Err: broken})
	if p, err := service.Profile(t.Context(), "anna", "Anna Test"); !errors.Is(err, broken) || p.DisplayName != "" {
		t.Errorf("read: name %q, error %v, want %v", p.DisplayName, err, broken)
	}
	if _, err := service.UpdateProfile(t.Context(), "anna", account.Profile{DisplayName: "Anna"}); !errors.Is(err, broken) {
		t.Errorf("update: error %v, want %v", err, broken)
	}
}
