package group_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"user-group-service/internal/group"
	"user-group-service/test/support"
)

// upload returns what reaches the store, or nil when nothing does.
func upload(t *testing.T, file string) (*string, error) {
	t.Helper()
	store := &support.FakeStore{Current: group.Group{Key: "testers"}}
	_, err := group.NewService(store).Upload(t.Context(), "testers", group.ModeAdd, strings.NewReader(file), by)
	return store.Uploaded, err
}

func TestMemberFile(t *testing.T) {
	longest := strings.Repeat("я", 128)
	for _, tt := range []struct{ name, file, want string }{
		{"one ID per line", "a\nb\n", "a\nb\n"},
		{"no final line break", "a\nb", "a\nb\n"},
		{"Windows file", "\ufeffa\r\nb\r\n", "a\nb\n"},
		{"empty lines and spaces", "\n  a \n\t\n b\n\n", "a\nb\n"},
		{"any characters", "user@example.com\n№-7/ы\n", "user@example.com\n№-7/ы\n"},
		{"longest ID", longest, longest + "\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := upload(t, tt.file)
			if err != nil || got == nil || *got != tt.want {
				t.Errorf("the store got %v, error %v", got, err)
			}
		})
	}
}

func TestMemberFileWithWrongLines(t *testing.T) {
	for _, tt := range []struct {
		name, file string
		lines      []int
	}{
		{"too long ID", "a\n" + strings.Repeat("я", 129), []int{2}},
		{"space, zero byte and wrong text", "a b\nok\nc\x00\n\xff\n", []int{1, 3, 4}},
		{"invisible character", "a\u200bb\n", []int{1}},
		{"mark of a Windows file in the middle", "a\n\ufeffb\n", []int{2}},
		{"very long line", "a\n" + strings.Repeat("x", 100_000), []int{2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := upload(t, tt.file)
			var invalid *group.InvalidFileError
			if !errors.As(err, &invalid) || got != nil {
				t.Fatalf("error = %v, the store got %v", err, got)
			}
			var lines []int
			for _, line := range invalid.Lines {
				lines = append(lines, line.Line)
			}
			if !slices.Equal(lines, tt.lines) || invalid.Total != len(tt.lines) {
				t.Errorf("wrong lines = %v of %d, want %v", lines, invalid.Total, tt.lines)
			}
		})
	}
}

func TestMemberFileReportsFirst100Lines(t *testing.T) {
	_, err := upload(t, strings.Repeat("a b\n", 250))
	var invalid *group.InvalidFileError
	if !errors.As(err, &invalid) || len(invalid.Lines) != 100 || invalid.Total != 250 {
		t.Errorf("error = %+v", invalid)
	}
}

func TestMemberFileSize(t *testing.T) {
	for _, tt := range []struct {
		name string
		file string
		want error
	}{
		{"empty", "", group.ErrEmptyFile},
		{"only empty lines", "\n \n", group.ErrEmptyFile},
		{"a million IDs", strings.Repeat("a\n", 1_000_000), nil},
		{"one more than a million", strings.Repeat("a\n", 1_000_001), group.ErrTooManyIDs},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := upload(t, tt.file)
			if !errors.Is(err, tt.want) || (got != nil) != (tt.want == nil) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}
