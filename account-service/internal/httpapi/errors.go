package httpapi

import (
	"errors"
	"net/http"

	"account-service/internal/account"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

var internalError = errorBody{Code: "internal", Message: "Something went wrong. Try again."}

// requestError is a request this package refuses by itself.
type requestError struct {
	status int
	body   errorBody
}

func (e *requestError) Error() string { return e.body.Message }

func badRequest(message string) error {
	return &requestError{http.StatusBadRequest, errorBody{Code: "bad_request", Message: message}}
}

var knownErrors = []struct {
	err     error
	status  int
	code    string
	message string
}{
	{account.ErrInvalidDisplayName, http.StatusUnprocessableEntity, "invalid_display_name", "The name must have 2 to 40 characters."},
	{account.ErrDisplayNameNotAllowed, http.StatusUnprocessableEntity, "display_name_not_allowed", "The name has hidden characters."},
}

func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		request  *requestError
		tooLarge *http.MaxBytesError
	)
	switch {
	case errors.As(err, &request):
		writeError(w, request.status, request.body)
		return
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, errorBody{Code: "too_large", Message: "The request is too large."})
		return
	}
	for _, known := range knownErrors {
		if errors.Is(err, known.err) {
			writeError(w, known.status, errorBody{Code: known.code, Message: known.message})
			return
		}
	}
	a.logger.ErrorContext(r.Context(), "request failed", "request_id", w.Header().Get("X-Request-ID"),
		"route", r.Pattern, "error", err)
	writeError(w, http.StatusInternalServerError, internalError)
}

func writeError(w http.ResponseWriter, status int, body errorBody) {
	_ = writeJSON(w, status, body)
}
