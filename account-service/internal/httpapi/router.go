// Package httpapi offers the service over HTTP. Files named app_* answer the
// apps. This file lists every address and who may use it.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"account-service/internal/account"
	"account-service/internal/auth"
)

// requestTimeout ends the database calls of a request.
const requestTimeout = 10 * time.Second

// Options are what the handler needs from the outside.
type Options struct {
	Accounts *account.Service
	// Authenticator signs the users of the apps in.
	Authenticator auth.Authenticator
	// Ready reports whether the service can answer requests.
	Ready  func(context.Context) error
	Logger *slog.Logger
}

type api struct {
	accounts *account.Service
	auth     auth.Authenticator
	ready    func(context.Context) error
	logger   *slog.Logger
}

// New returns the handler of the whole service.
func New(o Options) http.Handler {
	a := &api{accounts: o.Accounts, auth: o.Authenticator, ready: o.Ready, logger: o.Logger}

	mux := http.NewServeMux()
	// Users of the apps have no roles. Each of them reaches only their own data,
	// so no address or body names a user: a handler takes the ID of the caller.
	handle := func(pattern string, h handler) {
		mux.Handle(pattern, a.signIn(a.auth, withTimeout(a.handle(h))))
	}

	handle("GET /profile", a.getProfile)
	handle("PUT /profile", a.updateProfile)

	mux.HandleFunc("GET /healthz", a.healthz) //за эту хуйню вообще респект у нас на работе все еще не могут так сделать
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
