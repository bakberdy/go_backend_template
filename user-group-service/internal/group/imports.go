package group

import (
	"context"
	"fmt"
	"io"
	"time"
)

// ImportLifetime is how long an import waits for its confirmation.
const ImportLifetime = 24 * time.Hour

// Mode says what an import does with the IDs of its file.
type Mode string

const (
	ModeAdd     Mode = "add"
	ModeRemove  Mode = "remove"
	ModeReplace Mode = "replace"
)

func (m Mode) valid() bool {
	return m == ModeAdd || m == ModeRemove || m == ModeReplace
}

// Status is the state of an import.
type Status string

const (
	StatusPending   Status = "pending"
	StatusConfirmed Status = "confirmed"
)

// Import is an uploaded member file. Nothing changes until it is confirmed.
type Import struct {
	ID              string
	GroupKey        string
	Mode            Mode
	Status          Status
	BasedOnRevision int64
	// FileIDs counts the different user IDs in the file.
	FileIDs int
	Added   int
	Removed int
	// Unchanged counts the current members that stay.
	Unchanged   int
	CreatedBy   Actor
	CreatedAt   time.Time
	ConfirmedAt *time.Time
}

// Upload checks a member file and returns a preview of what it would change.
func (s *Service) Upload(ctx context.Context, key string, mode Mode, file io.Reader, by Actor) (Import, error) {
	if !mode.valid() {
		return Import{}, ErrInvalidMode
	}
	if _, err := s.editable(ctx, key); err != nil {
		return Import{}, err
	}

	// The file goes to disk first, so a slow upload holds no database
	// connection and a wrong file never reaches the database.
	clean, err := newTempFile()
	if err != nil {
		return Import{}, err
	}
	defer clean.Close()
	if err := cleanMemberFile(clean, file, maxFileIDs); err != nil {
		return Import{}, err
	}
	if _, err := clean.Seek(0, io.SeekStart); err != nil {
		return Import{}, fmt.Errorf("rewind cleaned file: %w", err)
	}
	return s.store.CreateImport(ctx, key, mode, clean, by)
}

// Confirm applies an uploaded file, completely or not at all.
func (s *Service) Confirm(ctx context.Context, key, importID string, by Actor) (Import, error) {
	if _, err := s.editable(ctx, key); err != nil {
		return Import{}, err
	}
	return s.store.ConfirmImport(ctx, key, importID, s.now().Add(-ImportLifetime), by)
}

func (s *Service) Imports(ctx context.Context, key string) ([]Import, error) {
	if _, err := s.Get(ctx, key); err != nil {
		return nil, err
	}
	return s.store.Imports(ctx, key)
}

// DeleteExpiredImports removes the imports nobody confirmed in time.
func (s *Service) DeleteExpiredImports(ctx context.Context) (int64, error) {
	return s.store.DeletePendingImports(ctx, s.now().Add(-ImportLifetime))
}
