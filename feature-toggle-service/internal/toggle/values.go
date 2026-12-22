package toggle

import (
	"context"
	"time"
)

// Query says who asks for a value.
type Query struct {
	UserID     string // empty when nobody is signed in
	Platform   string
	AppVersion string
}

// request checks a query. The groups of the user are still missing.
func (q Query) request(at time.Time) (Request, error) {
	platform, err := ParsePlatform(q.Platform)
	if err != nil {
		return Request{}, err
	}
	version, err := ParseVersion(q.AppVersion)
	if err != nil {
		return Request{}, err
	}
	if q.UserID != "" && !validUserID(q.UserID) {
		return Request{}, ErrInvalidUserID
	}
	return Request{Platform: platform, Version: version, Time: at}, nil
}

// activeToggles is what this instance knows about the toggles. It never changes:
// Refresh puts a new one in its place.
type activeToggles struct {
	revision   int64
	byName     map[string]Toggle
	needGroups bool // whether a rule has groups
}

// Refresh loads the active toggles if one has changed since the last time.
func (s *Service) Refresh(ctx context.Context) error {
	// One at a time, or a slow one could bring an older state back.
	s.refreshing.Lock()
	defer s.refreshing.Unlock()
	if known := s.active.Load(); known != nil {
		if revision, err := s.store.Revision(ctx); err != nil || revision == known.revision {
			return err
		}
	}
	revision, toggles, err := s.store.ActiveToggles(ctx)
	if err != nil {
		return err
	}
	active := &activeToggles{revision: revision, byName: make(map[string]Toggle, len(toggles))}
	for _, t := range toggles {
		active.byName[t.Name] = t
		active.needGroups = active.needGroups || len(t.usedGroups()) > 0
	}
	s.active.Store(active)
	return nil
}

// Ready returns ErrNotLoaded until the toggles were loaded for the first time.
// From then on the service answers the apps even without its database.
func (s *Service) Ready() error {
	if s.active.Load() == nil {
		return ErrNotLoaded
	}
	return nil
}

// Values returns the value of every active toggle by name, and the revision of
// the toggles. It makes no database query.
func (s *Service) Values(ctx context.Context, q Query) (revision int64, values map[string]Value, err error) {
	active := s.active.Load()
	if active == nil {
		return 0, nil, ErrNotLoaded
	}
	request, err := q.request(time.Now())
	if err != nil {
		return 0, nil, err
	}
	if q.UserID != "" && active.needGroups {
		request.Groups = s.known.of(ctx, q.UserID)
	}
	values = make(map[string]Value, len(active.byName))
	for name, t := range active.byName {
		values[name], _ = t.Evaluate(request)
	}
	return active.revision, values, nil
}

// Value is Values for one toggle.
func (s *Service) Value(ctx context.Context, name string, q Query) (Value, error) {
	active := s.active.Load()
	if active == nil {
		return Value{}, ErrNotLoaded
	}
	request, err := q.request(time.Now())
	if err != nil {
		return Value{}, err
	}
	t, found := active.byName[name]
	if !found {
		return Value{}, ErrNotFound
	}
	if q.UserID != "" && len(t.usedGroups()) > 0 {
		request.Groups = s.known.of(ctx, q.UserID)
	}
	value, _ := t.Evaluate(request)
	return value, nil
}
