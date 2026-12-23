// Package httpapi offers the service over HTTP. Files named admin_* answer people
// under /admin, files named internal_* answer other services under /internal.
// This file lists every address and the roles that may use it.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"user-group-service/internal/auth"
	"user-group-service/internal/group"
)

// Options are what the handler needs from the outside.
type Options struct {
	Groups        *group.Service
	Authenticator auth.Authenticator
	// Production allows only publishers to make changes.
	Production bool
	// Ready reports whether the service can answer requests.
	Ready  func(context.Context) error
	Logger *slog.Logger
}

type api struct {
	groups *group.Service
	auth   auth.Authenticator
	ready  func(context.Context) error
	logger *slog.Logger
}

// New returns the handler of the whole service.
func New(o Options) http.Handler {
	a := &api{groups: o.Groups, auth: o.Authenticator, ready: o.Ready, logger: o.Logger}

	readers := []string{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher}
	downloaders := []string{auth.RoleEditor, auth.RolePublisher}
	writers := downloaders
	if o.Production {
		writers = []string{auth.RolePublisher}
	}
	services := []string{auth.RoleGroupReader}

	mux := http.NewServeMux()
	handle := func(pattern string, roles []string, h handler) {
		next := a.handle(h)
		// Only services come without a second factor.
		if _, path, _ := strings.Cut(pattern, " "); !strings.HasPrefix(path, "/internal/") {
			next = requireSecondFactor(next)
		}
		mux.Handle(pattern, a.requireRole(roles, next))
	}

	handle("GET /admin/groups", readers, a.listGroups)
	handle("POST /admin/groups", writers, a.createGroup)
	handle("GET /admin/groups/{key}", readers, a.getGroup)
	handle("PUT /admin/groups/{key}", writers, a.updateGroup)
	handle("POST /admin/groups/{key}/archive", writers, a.archiveGroup)
	handle("GET /admin/groups/{key}/history", readers, a.history)
	handle("GET /admin/groups/{key}/imports", readers, a.listImports)
	handle("POST /admin/groups/{key}/imports", writers, a.uploadMembers)
	handle("POST /admin/groups/{key}/imports/{id}/confirm", writers, a.confirmImport)
	handle("GET /admin/groups/{key}/members.txt", downloaders, a.downloadMembers)

	handle("GET /internal/groups/{key}", services, a.internalGroup)
	handle("GET /internal/groups/{key}/members", services, a.internalMembers)
	handle("GET /internal/users/{userID}/groups", services, a.internalUserGroups)
	handle("POST /internal/group-uses", services, a.addGroupUses)
	handle("PUT /internal/group-uses", services, a.replaceGroupUses)

	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("GET /readyz", a.readyz)

	// Without sign-in a browser page of any site could call a local service, so
	// requests that a browser sends from another site are refused.
	return a.logRequests(http.NewCrossOriginProtection().Handler(mux))
}
