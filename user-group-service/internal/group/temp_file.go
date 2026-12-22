package group

import (
	"errors"
	"fmt"
	"os"
)

// TempFile is a file on disk that disappears when it is closed.
type TempFile struct{ *os.File }

func newTempFile() (*TempFile, error) {
	f, err := os.CreateTemp("", "members-*.txt")
	if err != nil {
		return nil, fmt.Errorf("create temporary file: %w", err)
	}
	return &TempFile{f}, nil
}

func (f *TempFile) Close() error {
	return errors.Join(f.File.Close(), os.Remove(f.Name()))
}
