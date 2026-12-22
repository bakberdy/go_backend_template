package group

import (
	"context"
	"time"
)

// Actor is the person or service that makes a change.
type Actor struct {
	ID   string
	Name string
}

// Action names an entry of a group's history.
type Action string

const (
	ActionCreated           Action = "created"
	ActionUpdated           Action = "updated"
	ActionArchived          Action = "archived"
	ActionMembersChanged    Action = "members_changed"
	ActionMembersDownloaded Action = "members_downloaded"
)

// Event is one entry of a group's history.
type Event struct {
	Action    Action
	Actor     Actor
	CreatedAt time.Time
}

func (s *Service) History(ctx context.Context, key string) ([]Event, error) {
	if _, err := s.Get(ctx, key); err != nil {
		return nil, err
	}
	return s.store.History(ctx, key)
}
