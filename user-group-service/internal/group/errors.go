package group

import (
	"errors"
	"strings"
)

var (
	ErrNotFound        = errors.New("group not found")
	ErrKeyTaken        = errors.New("group key is taken")
	ErrArchived        = errors.New("group is archived")
	ErrImportNotFound  = errors.New("import not found")
	ErrImportConfirmed = errors.New("import is already confirmed")
	ErrImportStale     = errors.New("members changed after the preview")
	ErrInvalidMode     = errors.New("unknown import mode")
	ErrInvalidUserID   = errors.New("invalid user ID")
	ErrEmptyFile       = errors.New("file has no user IDs")
	ErrTooManyIDs      = errors.New("file has too many user IDs")
)

// ValidationError maps a field to what is wrong with it.
type ValidationError map[string]string

func (ValidationError) Error() string { return "validation failed" }

// InUseError lists what still uses a group, up to the first 100.
type InUseError []Use

func (InUseError) Error() string { return "group is in use" }

// UnknownGroupsError lists the keys of groups that don't exist or are archived.
type UnknownGroupsError []string

func (e UnknownGroupsError) Error() string { return "unknown groups: " + strings.Join(e, ", ") }
