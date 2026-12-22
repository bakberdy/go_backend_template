package toggle

import (
	"errors"
	"strings"
)

var (
	ErrNotFound          = errors.New("toggle not found")
	ErrNameTaken         = errors.New("toggle name is taken")
	ErrArchived          = errors.New("toggle is archived")
	ErrChanged           = errors.New("toggle changed since it was loaded")
	ErrCategoryNotFound  = errors.New("category not found")
	ErrKeyTaken          = errors.New("category key is taken")
	ErrCategoryNotEmpty  = errors.New("category has toggles")
	ErrInvalidPlatform   = errors.New("unknown platform")
	ErrInvalidVersion    = errors.New("invalid app version")
	ErrInvalidUserID     = errors.New("invalid user ID")
	ErrGroupsUnavailable = errors.New("the groups can't be reached")
	ErrNotLoaded         = errors.New("the toggles aren't loaded yet")
)

// ValidationError says why something can't be saved.
type ValidationError struct {
	Message string
	// Fields maps a field, such as rules[1].value, to what is wrong with it.
	Fields map[string]string
}

func (e *ValidationError) Error() string { return e.Message }

// UnknownGroupsError lists the keys of groups that don't exist or are archived.
type UnknownGroupsError []string

func (e UnknownGroupsError) Error() string { return "unknown groups: " + strings.Join(e, ", ") }
