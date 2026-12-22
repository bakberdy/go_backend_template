// Package group holds the rules of user groups. It knows neither HTTP nor SQL:
// what it needs from a database is described in store.go.
package group

import "time"

// Service is everything the outside world can do with groups.
type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now}
}
