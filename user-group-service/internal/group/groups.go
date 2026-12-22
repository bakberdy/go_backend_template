package group

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxKeyLength         = 64
	maxNameLength        = 100
	maxDescriptionLength = 1000
)

// Group is a named set of user IDs.
type Group struct {
	Key         string
	Name        string
	Description string
	Archived    bool
	MemberCount int
	// Revision grows by one every time the members change.
	Revision  int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (s *Service) List(ctx context.Context, archived bool, search string) ([]Group, error) {
	if !storable(search) {
		return nil, ValidationError{"search": "Must be UTF-8 text."}
	}
	return s.store.ListGroups(ctx, archived, search)
}

func (s *Service) Get(ctx context.Context, key string) (Group, error) {
	if !keyPattern.MatchString(key) {
		return Group{}, ErrNotFound
	}
	return s.store.Group(ctx, key)
}

// GetActive is Get for other services: an archived group does not exist.
func (s *Service) GetActive(ctx context.Context, key string) (Group, error) {
	g, err := s.Get(ctx, key)
	if err == nil && g.Archived {
		return Group{}, ErrNotFound
	}
	return g, err
}

func (s *Service) Create(ctx context.Context, key, name, description string, by Actor) (Group, error) {
	problems := ValidationError{}
	validateKey(key, problems)
	validateDetails(name, description, problems)
	if len(problems) > 0 {
		return Group{}, problems
	}
	return s.store.CreateGroup(ctx, Group{Key: key, Name: name, Description: description}, by)
}

// Update changes the name and the description. The key never changes, because
// other services store it.
func (s *Service) Update(ctx context.Context, key, name, description string, by Actor) (Group, error) {
	if _, err := s.editable(ctx, key); err != nil {
		return Group{}, err
	}
	problems := ValidationError{}
	validateDetails(name, description, problems)
	if len(problems) > 0 {
		return Group{}, problems
	}
	return s.store.UpdateGroup(ctx, Group{Key: key, Name: name, Description: description}, by)
}

// Archive returns an InUseError while another service uses the group.
func (s *Service) Archive(ctx context.Context, key string, by Actor) (Group, error) {
	if _, err := s.editable(ctx, key); err != nil {
		return Group{}, err
	}
	return s.store.ArchiveGroup(ctx, key, by)
}

func (s *Service) editable(ctx context.Context, key string) (Group, error) {
	g, err := s.Get(ctx, key)
	if err == nil && g.Archived {
		return Group{}, ErrArchived
	}
	return g, err
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

func validKey(key string) bool {
	return len(key) <= maxKeyLength && keyPattern.MatchString(key)
}

func validateKey(key string, problems ValidationError) {
	if !validKey(key) {
		problems["key"] = "Must be snake_case, start with a letter and have at most 64 characters."
	}
}

func validateDetails(name, description string, problems ValidationError) {
	if !storable(name) || strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > maxNameLength {
		problems["name"] = "Must have 1 to 100 characters."
	}
	if !storable(description) || utf8.RuneCountInString(description) > maxDescriptionLength {
		problems["description"] = "Must have at most 1000 characters."
	}
}

// storable reports whether PostgreSQL can hold s as text.
func storable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
