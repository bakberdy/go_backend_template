package toggle

import (
	"context"
	"errors"
	"math"
	"time"
)

// Actor is the person who makes a change.
type Actor struct {
	ID   string
	Name string
}

// Change is one entry of a toggle's history.
type Change struct {
	Revision int64
	Before   *Toggle // nil when the toggle was created
	After    Toggle
	By       Actor
	At       time.Time
}

// History returns the last 100 changes of a toggle before a revision, newest
// first. A revision of 0 means the end of the history.
func (s *Service) History(ctx context.Context, name string, before int64) ([]Change, error) {
	if _, err := s.Get(ctx, name); err != nil {
		return nil, err
	}
	if before == 0 {
		before = math.MaxInt64
	}
	return s.store.History(ctx, name, before)
}

// Restore makes a new change that brings back the state at an earlier revision,
// even whether the toggle was archived. basedOn is the revision that the person
// has seen.
func (s *Service) Restore(ctx context.Context, name string, revision, basedOn int64, by Actor) (Toggle, error) {
	return s.change(ctx, name, by, func(tx Transaction, current *Toggle) (Toggle, error) {
		if err := checkBase(current, basedOn, tx.Revision()); err != nil {
			return Toggle{}, err
		}
		if revision < current.Revision {
			if earlier, err := tx.ToggleAt(ctx, name, revision); !errors.Is(err, ErrNotFound) {
				return earlier, err
			}
		}
		return Toggle{}, invalidToggle(map[string]string{"revision": "This toggle has no earlier state at this revision."})
	})
}
