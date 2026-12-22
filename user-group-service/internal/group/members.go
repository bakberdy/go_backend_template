package group

import (
	"context"
	"errors"
	"io"
	"unicode"
	"unicode/utf8"
)

const (
	maxUserIDLength = 128

	defaultPageSize = 1000
	maxPageSize     = 10_000
)

// GroupsOf returns the keys of the active groups a user is in. An unknown user
// is in no group.
func (s *Service) GroupsOf(ctx context.Context, userID string) ([]string, error) {
	if userIDProblem(userID) != "" {
		return nil, ErrInvalidUserID
	}
	return s.store.GroupsOfUser(ctx, userID)
}

// Members returns one page of an active group and the cursor of the next page,
// which is empty on the last one. A limit of 0 means the default.
func (s *Service) Members(ctx context.Context, key, cursor string, limit int) (ids []string, next string, err error) {
	if cursor != "" && userIDProblem(cursor) != "" {
		return nil, "", ValidationError{"cursor": "Must be the next_cursor of the previous page."}
	}
	if limit == 0 {
		limit = defaultPageSize
	}
	if limit < 1 || limit > maxPageSize {
		return nil, "", ValidationError{"limit": "Must be from 1 to 10000."}
	}
	if _, err := s.GetActive(ctx, key); err != nil {
		return nil, "", err
	}
	ids, err = s.store.MembersAfter(ctx, key, cursor, limit+1)
	if err != nil {
		return nil, "", err
	}
	if len(ids) > limit {
		ids = ids[:limit]
		next = ids[limit-1]
	}
	return ids, next, nil
}

// Download returns the member list as a file and records who took it. The
// caller closes the file, which also deletes it.
func (s *Service) Download(ctx context.Context, key string, by Actor) (*TempFile, error) {
	if _, err := s.Get(ctx, key); err != nil {
		return nil, err
	}
	file, err := newTempFile()
	if err != nil {
		return nil, err
	}
	if err := s.store.WriteMembers(ctx, key, file, by); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

// userIDProblem returns what is wrong with id, or "" when it is valid. An ID
// is opaque: any printable text without spaces.
func userIDProblem(id string) string {
	switch {
	case id == "":
		return "empty"
	case !utf8.ValidString(id):
		return "not UTF-8 text"
	case utf8.RuneCountInString(id) > maxUserIDLength:
		return "longer than 128 characters"
	}
	for _, r := range id {
		if unicode.IsSpace(r) {
			return "contains a space"
		}
		if !unicode.IsPrint(r) {
			return "contains an invisible character"
		}
	}
	return ""
}
