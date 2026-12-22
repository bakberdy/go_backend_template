package group

import (
	"context"
	"strings"
	"unicode/utf8"
)

const maxItemLength = 128

// Use says that something in another service needs a group, such as a feature
// toggle. A group in use can't be archived.
type Use struct {
	Service string
	Item    string
}

// AddUses protects groups that an item of a service is about to use. It only
// adds. If one of the groups doesn't exist or is archived, it adds none and
// returns an UnknownGroupsError.
func (s *Service) AddUses(ctx context.Context, service, item string, keys []string) error {
	problems := ValidationError{}
	validateItem("item", item, problems)
	if len(keys) == 0 {
		problems["groups"] = "Must have at least one group."
	}
	validateUsedKeys("groups", keys, problems)
	if len(problems) > 0 {
		return problems
	}
	return s.store.AddUses(ctx, service, item, keys)
}

// ReplaceUses takes everything that a service uses, as groups by item, and
// releases the rest. A group that doesn't exist or is archived doesn't stop it:
// such groups are skipped and returned.
func (s *Service) ReplaceUses(ctx context.Context, service string, uses map[string][]string) (unknown []string, err error) {
	problems := ValidationError{}
	if uses == nil {
		// A forgotten list must not release everything.
		problems["uses"] = "Is required. An empty object releases every group."
	}
	for item, keys := range uses {
		validateItem("uses", item, problems)
		validateUsedKeys("uses", keys, problems)
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return s.store.ReplaceUses(ctx, service, uses)
}

func validateItem(field, item string, problems ValidationError) {
	if !storable(item) || strings.TrimSpace(item) == "" || utf8.RuneCountInString(item) > maxItemLength {
		problems[field] = "An item must have 1 to 128 characters."
	}
}

func validateUsedKeys(field string, keys []string, problems ValidationError) {
	for _, key := range keys {
		if !validKey(key) {
			problems[field] = "Groups must be given by their keys."
		}
	}
}
