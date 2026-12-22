// Package toggle holds the rules of feature toggles. It knows neither HTTP nor
// SQL: what it needs from a database is described in store.go, and what it needs
// from the user group service in groups.go.
package toggle

import (
	"log/slog"
	"sync"
	"sync/atomic"
)

// Service is everything the outside world can do with toggles.
type Service struct {
	store  Store
	groups GroupService
	logger *slog.Logger

	// active answers the apps and other services; see values.go.
	active     atomic.Pointer[activeToggles]
	refreshing sync.Mutex
	known      *knownGroups
}

func NewService(store Store, groups GroupService, logger *slog.Logger) *Service {
	return &Service{store: store, groups: groups, logger: logger, known: newKnownGroups(groups, logger)}
}
