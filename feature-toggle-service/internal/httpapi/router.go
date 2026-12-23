// Package httpapi offers the service over HTTP. Files named admin_* answer people
// under /admin, files named internal_* answer other services under /internal, and
// files named app_* answer the apps. This file lists every address and the roles
// that may use it.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/toggle"
)

// requestTimeout ends the database and network calls of a request.
const requestTimeout = 10 * time.Second

// Options are what the handler needs from the outside.
type Options struct {
	Toggles *toggle.Service
	// Authenticator signs people and services in.
	Authenticator auth.Authenticator
	// AppAuthenticator signs the users of the apps in. It lets in who isn't signed
	// in, as a caller without an ID.
	AppAuthenticator auth.Authenticator
	// Production allows only publishers to make changes.
	Production bool
	// Ready reports whether the service can answer requests.
	Ready  func(context.Context) error
	Logger *slog.Logger
}

type api struct {
	toggles *toggle.Service
	auth    auth.Authenticator
	ready   func(context.Context) error
	logger  *slog.Logger
}

// New returns the handler of the whole service.
func New(o Options) http.Handler {
	a := &api{toggles: o.Toggles, auth: o.Authenticator, ready: o.Ready, logger: o.Logger}

	readers := []string{auth.RoleViewer, auth.RoleEditor, auth.RolePublisher}
	writers := []string{auth.RoleEditor, auth.RolePublisher}
	if o.Production {
		writers = []string{auth.RolePublisher}
	}
	services := []string{auth.RoleToggleReader}

	mux := http.NewServeMux()
	handle := func(pattern string, roles []string, h handler) {
		next := withTimeout(a.handle(h))
		// Only services come without a second factor.
		if _, path, _ := strings.Cut(pattern, " "); !strings.HasPrefix(path, "/internal/") {
			next = requireSecondFactor(next)
		}
		mux.Handle(pattern, a.requireRole(roles, next))
	}

	handle("GET /admin/feature-toggles", readers, a.listToggles)
	handle("POST /admin/feature-toggles", writers, a.createToggle)
	handle("GET /admin/feature-toggles/{name}", readers, a.getToggle)
	handle("PUT /admin/feature-toggles/{name}", writers, a.updateToggle)
	handle("POST /admin/feature-toggles/{name}/archive", writers, a.archiveToggle)
	handle("POST /admin/feature-toggles/{name}/preview", readers, a.previewToggle)
	handle("GET /admin/feature-toggles/{name}/history", readers, a.history)
	handle("POST /admin/feature-toggles/{name}/restore", writers, a.restoreToggle)
	handle("GET /admin/categories", readers, a.listCategories)
	handle("POST /admin/categories", writers, a.createCategory)
	handle("PUT /admin/categories/{key}", writers, a.updateCategory)
	handle("DELETE /admin/categories/{key}", writers, a.deleteCategory)

	handle("GET /internal/feature-toggles/{name}", services, a.internalValue)

	// The apps need no role.
	mux.Handle("GET /feature-toggles", a.signIn(o.AppAuthenticator, withTimeout(a.handle(a.appValues))))

	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("GET /readyz", a.readyz)

	// Without sign-in a browser page of any site could call a local service, so
	// requests that a browser sends from another site are refused.
	return a.logRequests(http.NewCrossOriginProtection().Handler(mux))
}

func withTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
