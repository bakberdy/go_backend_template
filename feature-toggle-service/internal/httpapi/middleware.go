package httpapi

import (
	"crypto/rand"
	"errors"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"feature-toggle-service/internal/auth"
)

// handler is an HTTP handler that may fail; handle turns the error into the
// response.
type handler func(w http.ResponseWriter, r *http.Request) error

func (a *api) handle(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			a.fail(w, r, err)
		}
	})
}

// requireRole lets a caller in who has at least one of roles.
func (a *api) requireRole(roles []string, next http.Handler) http.Handler {
	return a.signIn(a.auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.CallerFrom(r.Context()).HasAny(roles...) {
			writeError(w, http.StatusForbidden, errorBody{Code: "forbidden", Message: "Your role doesn't allow this."})
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// requireSecondFactor refuses a person who signed in with a password alone.
func requireSecondFactor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.CallerFrom(r.Context()).SecondFactor {
			writeError(w, http.StatusForbidden, errorBody{Code: "second_factor_required", Message: "Sign in again with your passkey or authenticator app."})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// signIn puts the caller into the context of the request, or refuses the
// request when authenticator doesn't accept it.
func (a *api) signIn(authenticator auth.Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, err := authenticator.Authenticate(r)
		if err != nil {
			id := w.Header().Get("X-Request-ID")
			if !errors.Is(err, auth.ErrUnauthenticated) {
				a.logger.ErrorContext(r.Context(), "sign-in can't be checked", "request_id", id, "error", err)
				writeError(w, http.StatusServiceUnavailable, errorBody{Code: "sign_in_unavailable", Message: "Sign-in can't be checked now. Try again."})
				return
			}
			a.logger.InfoContext(r.Context(), "not signed in", "request_id", id, "reason", err)
			w.Header().Set("WWW-Authenticate", `Bearer, DPoP algs="ES256"`)
			writeError(w, http.StatusUnauthorized, errorBody{Code: "unauthenticated", Message: "Sign in first."})
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithCaller(r.Context(), caller)))
	})
}

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// logRequests logs one line per request. It logs the route, not the address,
// because addresses contain user IDs.
func (a *api) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-ID")
		if !requestIDPattern.MatchString(id) {
			id = rand.Text()
		}
		w.Header().Set("X-Request-ID", id)
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				a.logger.Error("panic", "request_id", id, "panic", p, "stack", string(debug.Stack()))
				if !rec.started {
					writeError(rec, http.StatusInternalServerError, internalError)
				}
			}
			a.logger.Info("request", "request_id", id, "method", r.Method, "route", r.Pattern,
				"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

type recorder struct {
	http.ResponseWriter
	status  int
	started bool
}

func (r *recorder) WriteHeader(status int) {
	if !r.started {
		r.status, r.started = status, true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.started = true
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the real writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
