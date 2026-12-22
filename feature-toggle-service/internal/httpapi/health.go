package httpapi

import (
	"context"
	"net/http"
	"time"
)

// healthz says that the process runs.
func (a *api) healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// readyz says whether the service can answer requests.
func (a *api) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.ready(ctx); err != nil {
		a.logger.WarnContext(ctx, "not ready", "error", err)
		writeError(w, http.StatusServiceUnavailable, errorBody{Code: "not_ready", Message: "The service can't answer yet."})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
