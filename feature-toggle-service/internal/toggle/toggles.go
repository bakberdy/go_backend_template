package toggle

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"
)

// afterChangeTimeout limits the work that follows a saved change.
const afterChangeTimeout = 8 * time.Second

// Toggle is a feature toggle. The admin API returns it in this JSON form and the
// history stores it, so the JSON name of a field never changes.
type Toggle struct {
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	Description   string   `json:"description"`
	Type          Type     `json:"type"`
	AllowedValues []string `json:"allowed_values,omitempty"` // only for a string
	Min           *int64   `json:"min,omitempty"`            // only for an int
	Max           *int64   `json:"max,omitempty"`            // only for an int
	Default       Value    `json:"default"`
	Rules         []Rule   `json:"rules"`
	Owner         string   `json:"owner"`
	RemoveAfter   string   `json:"remove_after,omitempty"` // a date such as 2027-02-01
	Archived      bool     `json:"archived"`
	// Revision is the global revision of the last change of this toggle.
	Revision int64 `json:"revision"`
}

// usedGroups returns the groups that the toggle needs, sorted. An archived
// toggle needs none.
func (t Toggle) usedGroups() []string {
	if t.Archived {
		return nil
	}
	var groups []string
	for _, rule := range t.Rules {
		groups = append(groups, rule.When.Groups...)
	}
	slices.Sort(groups)
	return slices.Compact(groups)
}

// Filter chooses toggles. An empty Category or Search leaves none out.
type Filter struct {
	Category string
	Search   string // a part of the name or the description
	Archived bool   // the archived toggles instead of the active ones
}

func (s *Service) List(ctx context.Context, filter Filter) ([]Toggle, error) {
	if !validText(filter.Category, maxTextLength) || !validText(filter.Search, maxTextLength) {
		return []Toggle{}, nil // nothing can have such a text
	}
	return s.store.ListToggles(ctx, filter)
}

func (s *Service) Get(ctx context.Context, name string) (Toggle, error) {
	if !validKey(name) {
		return Toggle{}, ErrNotFound
	}
	return s.store.Toggle(ctx, name)
}

func (s *Service) Create(ctx context.Context, draft Draft, by Actor) (Toggle, error) {
	created, problems := draft.check()
	if err := invalidToggle(problems); err != nil {
		return Toggle{}, err
	}
	return s.change(ctx, draft.Name, by, func(_ Transaction, current *Toggle) (Toggle, error) {
		if current != nil {
			return Toggle{}, ErrNameTaken
		}
		return created, nil
	})
}

// Update replaces a toggle. The draft was made from the state at the revision
// basedOn. Its name and type may be left out, because they never change.
func (s *Service) Update(ctx context.Context, name string, draft Draft, basedOn int64, by Actor) (Toggle, error) {
	return s.change(ctx, name, by, func(tx Transaction, current *Toggle) (Toggle, error) {
		if err := checkBase(current, basedOn, tx.Revision()); err != nil {
			return Toggle{}, err
		}
		if current.Archived {
			return Toggle{}, ErrArchived
		}
		draft.Name, draft.Type = cmp.Or(draft.Name, current.Name), cmp.Or(draft.Type, current.Type)
		updated, problems := draft.check()
		if draft.Name != current.Name {
			problems["name"] = "Can't change."
		}
		if draft.Type != current.Type {
			problems["type"] = "Can't change."
		}
		return updated, invalidToggle(problems)
	})
}

func (s *Service) Archive(ctx context.Context, name string, by Actor) (Toggle, error) {
	return s.change(ctx, name, by, func(_ Transaction, current *Toggle) (Toggle, error) {
		switch {
		case current == nil:
			return Toggle{}, ErrNotFound
		case current.Archived:
			return Toggle{}, ErrArchived
		}
		archived := *current
		archived.Archived = true
		return archived, nil
	})
}

// checkBase refuses a change that was made from an older state than the current
// one. latest is the global revision.
func checkBase(current *Toggle, basedOn, latest int64) error {
	switch {
	case current == nil:
		return ErrNotFound
	case basedOn < 1 || basedOn > latest:
		return invalidToggle(map[string]string{"based_on_revision": "Must be the revision that the change is based on."})
	case basedOn < current.Revision:
		return ErrChanged
	}
	return nil
}

// change saves what edit makes of a toggle. edit gets the current state, or nil
// if there is no such toggle, and no other change happens meanwhile.
//
// The user group service must never miss a group that a toggle uses. So it
// learns about new groups before the toggle is saved, and about released ones
// after that.
func (s *Service) change(ctx context.Context, name string, by Actor, edit func(Transaction, *Toggle) (Toggle, error)) (Toggle, error) {
	if !validKey(name) {
		return Toggle{}, ErrNotFound
	}
	var saved Toggle
	var added, released []string // groups
	err := s.store.Exclusive(ctx, func(tx Transaction) error {
		var current *Toggle
		var usedBefore []string
		if found, err := tx.Toggle(ctx, name); err == nil {
			current, usedBefore = &found, found.usedGroups()
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		next, err := edit(tx, current)
		if err != nil {
			return err
		}
		if found, err := tx.HasCategory(ctx, next.Category); err != nil {
			return err
		} else if !found {
			return invalidToggle(map[string]string{"category": "This category doesn't exist."})
		}
		if err := s.protectGroups(ctx, next, without(next.usedGroups(), usedBefore)); err != nil {
			return err
		}
		added, released = without(next.usedGroups(), usedBefore), without(usedBefore, next.usedGroups())
		saved, err = tx.Save(ctx, current, next, by)
		return err
	})

	// The rest must also happen when the caller has gone. If it fails, the
	// background jobs repeat it.
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), afterChangeTimeout)
	defer cancel()
	if err == nil {
		if err := s.Refresh(after); err != nil {
			s.logger.WarnContext(ctx, "a saved toggle isn't used here yet", "toggle", name, "error", err)
		}
	}
	needless := released // groups that are protected but not used
	if err != nil {
		needless = added
	}
	if len(needless) > 0 {
		if err := s.SendGroupUses(after); err != nil {
			s.logger.WarnContext(ctx, "groups stay protected without need for now", "groups", needless, "error", err)
		}
	}
	return saved, err
}

// without returns the items of list that are not in other.
func without(list, other []string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(item string) bool { return slices.Contains(other, item) })
}
