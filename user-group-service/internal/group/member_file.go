package group

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	maxFileIDs       = 1_000_000
	maxReportedLines = 100
	maxLineBytes     = 64 * 1024
)

// LineError is one line of a member file that is not a user ID.
type LineError struct {
	Line   int
	Reason string
}

// InvalidFileError lists the wrong lines of a file, up to the first 100.
type InvalidFileError struct {
	Lines []LineError
	// Total counts every wrong line that was found.
	Total int
}

func (e *InvalidFileError) Error() string {
	return fmt.Sprintf("file has %d invalid lines", e.Total)
}

// cleanMemberFile copies the user IDs of src to dst, one per line. It trims
// spaces and skips empty lines; repeated IDs stay. It reads line by line, so
// the size of the file does not matter for memory.
func cleanMemberFile(dst io.Writer, src io.Reader, maxIDs int) error {
	scanner := bufio.NewScanner(src)
	scanner.Buffer(make([]byte, 0, 4096), maxLineBytes)
	out := bufio.NewWriter(dst)

	invalid := &InvalidFileError{}
	report := func(line int, reason string) {
		invalid.Total++
		if len(invalid.Lines) < maxReportedLines {
			invalid.Lines = append(invalid.Lines, LineError{Line: line, Reason: reason})
		}
	}

	line, count := 0, 0
	for scanner.Scan() {
		line++
		text := scanner.Text()
		if line == 1 {
			// Windows editors may start a UTF-8 file with a byte order mark.
			text = strings.TrimPrefix(text, "\ufeff")
		}
		id := strings.TrimSpace(text)
		if id == "" {
			continue
		}
		if count++; count > maxIDs {
			return ErrTooManyIDs
		}
		if problem := userIDProblem(id); problem != "" {
			report(line, problem)
			continue
		}
		if _, err := out.WriteString(id + "\n"); err != nil {
			return fmt.Errorf("write cleaned file: %w", err)
		}
	}
	if err := scanner.Err(); errors.Is(err, bufio.ErrTooLong) {
		// Reading cannot go on after such a line.
		report(line+1, "longer than 128 characters")
	} else if err != nil {
		return fmt.Errorf("read member file: %w", err)
	}

	if invalid.Total > 0 {
		return invalid
	}
	if count == 0 {
		return ErrEmptyFile
	}
	return out.Flush()
}
