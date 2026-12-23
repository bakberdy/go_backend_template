package account

import "errors"

var (
	ErrInvalidDisplayName    = errors.New("display name is too short or too long")
	ErrDisplayNameNotAllowed = errors.New("display name has hidden characters")
)
