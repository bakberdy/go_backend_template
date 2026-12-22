package toggle

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Version is the version of an app: one to four numbers, such as 1.10.0.
type Version struct {
	text    string
	numbers [4]int
}

var versionPattern = regexp.MustCompile(`^\d{1,9}(\.\d{1,9}){0,3}$`)

func ParseVersion(text string) (Version, error) {
	if !versionPattern.MatchString(text) {
		return Version{}, ErrInvalidVersion
	}
	v := Version{text: text}
	for i, number := range strings.Split(text, ".") {
		v.numbers[i], _ = strconv.Atoi(number) // the pattern lets only numbers in
	}
	return v, nil
}

// Compare returns a negative number when v is older than other, 0 when they are
// the same and a positive one when v is newer. It compares number by number, so
// 1.10 is newer than 1.9. A missing number is 0, so 1.5 is the same as 1.5.0.
func (v Version) Compare(other Version) int {
	return slices.Compare(v.numbers[:], other.numbers[:])
}

func (v Version) MarshalText() ([]byte, error) { return []byte(v.text), nil }

func (v *Version) UnmarshalText(text []byte) (err error) {
	*v, err = ParseVersion(string(text))
	return err
}
