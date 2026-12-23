package account
// че за тавталогия у тебя сервис и так называется account, а тут ты просунул бизнес логику назови managaer а то глазам бобо
import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The length of a display name in Unicode code points. The app has the same
// limits.
const (
	minDisplayName = 2
	maxDisplayName = 40
)

// Profile is what a user says about themselves.
type Profile struct {
	// DisplayName is empty as long as there is none.
	DisplayName string
}

// Profile returns the profile of a user. Until the user saves a name, it has the
// one from the sign-in, unless that can't be a display name.
func (s *Service) Profile(ctx context.Context, userID, signInName string) (Profile, error) {
	p, err := s.store.Profile(ctx, userID)
	if err != nil {
		return Profile{}, err
	}
	if p.DisplayName == "" {
		p.DisplayName, _ = validDisplayName(signInName)
	}
	return p, nil
}

// UpdateProfile returns the profile as it was saved.
func (s *Service) UpdateProfile(ctx context.Context, userID string, p Profile) (Profile, error) {
	name, err := validDisplayName(p.DisplayName)
	if err != nil {
		return Profile{}, err
	}
	p.DisplayName = name
	return p, s.store.SaveProfile(ctx, userID, p)
}

// validDisplayName returns the name without the spaces around it, or says why it
// can't be a display name.
func validDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if length := utf8.RuneCountInString(name); length < minDisplayName || length > maxDisplayName {
		return "", ErrInvalidDisplayName
	}
	if strings.ContainsFunc(name, hidden) {
		return "", ErrDisplayNameNotAllowed
	}
	return name, nil
}

// hidden reports whether nobody can see r, such as a line break or a character
// that turns the direction of the text around.
func hidden(r rune) bool {
	switch {
	case r == unicode.ReplacementChar: // stands for text that is no UTF-8
		return true
	case unicode.Is(unicode.Join_Control, r): // some emojis and Persian names need them
		return false
	}
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}
