package toggle

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// groupsFreshFor is how long the groups of a user are used without asking
	// again.
	groupsFreshFor = 10 * time.Second
	// groupsWait is how long an app request waits for the groups.
	groupsWait = 50 * time.Millisecond
	// groupsTimeout is how long a lookup may go on for the next request.
	groupsTimeout = time.Second
	// maxKnownUsers limits the memory. This many users with a few groups each need
	// about 25 MB.
	maxKnownUsers = 100_000

	maxUserIDLength = 128
)

// GroupService is what the rules need from the service that owns the groups;
// package usergroupclient provides it. If the service doesn't answer as it
// should, its methods return ErrGroupsUnavailable.
type GroupService interface {
	GroupsOfUser(ctx context.Context, userID string) ([]string, error)
	// AddUses protects groups that a toggle is about to use, all of them or, with
	// an UnknownGroupsError, none.
	AddUses(ctx context.Context, toggle string, groups []string) error
	// ReplaceUses protects exactly the groups in uses, which are listed by toggle.
	// It skips and returns those that don't exist or are archived.
	ReplaceUses(ctx context.Context, uses map[string][]string) (unknown []string, err error)
}

// knownGroups remembers the groups of the users who asked last.
type knownGroups struct {
	service GroupService
	logger  *slog.Logger

	mu sync.Mutex
	// A user is in one of these. When recent is full, it takes the place of
	// older, and those who haven't asked since the last time are forgotten.
	recent, older map[string]*knownUser
}

type knownUser struct {
	groups []string
	since  time.Time
	lookup chan struct{} // closed at the end of the running lookup; nil without one
}

func newKnownGroups(service GroupService, logger *slog.Logger) *knownGroups {
	return &knownGroups{service: service, logger: logger, recent: map[string]*knownUser{}}
}

// of returns the groups of a user. It asks for them if the last answer is too
// old, but waits only a moment. After that, the last known groups must do.
func (k *knownGroups) of(ctx context.Context, userID string) []string {
	user, lookup := k.start(userID)
	if lookup != nil {
		select {
		case <-lookup:
		case <-time.After(groupsWait):
			k.logger.WarnContext(ctx, "the groups of a user didn't come in time")
		case <-ctx.Done():
		}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return user.groups
}

// start returns a user and, if a new answer is on its way, what to wait for. All
// requests of a user share one lookup.
func (k *knownGroups) start(userID string) (*knownUser, <-chan struct{}) {
	k.mu.Lock()
	defer k.mu.Unlock()
	user := k.user(userID)
	if user.lookup == nil && time.Since(user.since) >= groupsFreshFor {
		user.lookup = make(chan struct{})
		go k.look(userID, user)
	}
	return user, user.lookup
}

func (k *knownGroups) user(userID string) *knownUser {
	if user := k.recent[userID]; user != nil {
		return user
	}
	user := k.older[userID]
	if user == nil {
		user = &knownUser{}
	}
	delete(k.older, userID)
	if len(k.recent) == maxKnownUsers/2 {
		k.recent, k.older = map[string]*knownUser{}, k.recent
	}
	k.recent[userID] = user
	return user
}

// look doesn't depend on the request that started it, because others may wait
// for it too.
func (k *knownGroups) look(userID string, user *knownUser) {
	ctx, cancel := context.WithTimeout(context.Background(), groupsTimeout)
	defer cancel()
	groups, err := k.service.GroupsOfUser(ctx, userID)
	if err != nil {
		k.logger.Warn("the groups of a user can't be read", "error", err)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err == nil {
		user.groups, user.since = groups, time.Now()
	}
	close(user.lookup)
	user.lookup = nil
}

// validUserID is the rule of the user group service.
func validUserID(id string) bool {
	isWrong := func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }
	return id != "" && utf8.ValidString(id) && utf8.RuneCountInString(id) <= maxUserIDLength && !strings.ContainsFunc(id, isWrong)
}
