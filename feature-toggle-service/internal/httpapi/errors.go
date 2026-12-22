package httpapi

import (
	"errors"
	"net/http"

	"feature-toggle-service/internal/toggle"
)

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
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
	{toggle.ErrInvalidPlatform, http.StatusBadRequest, "invalid_platform", "The platform must be ios, android_gms or android_no_gms."},
	{toggle.ErrInvalidVersion, http.StatusBadRequest, "invalid_app_version", "The app version must be one to four numbers, such as 1.5.0."},
	{toggle.ErrInvalidUserID, http.StatusBadRequest, "invalid_user_id", "This is not a valid user ID."},
	{toggle.ErrNotFound, http.StatusNotFound, "toggle_not_found", "This toggle doesn't exist."},
	{toggle.ErrCategoryNotFound, http.StatusNotFound, "category_not_found", "This category doesn't exist."},
	{toggle.ErrNameTaken, http.StatusConflict, "name_taken", "A toggle with this name exists. Archived toggles keep their name."},
	{toggle.ErrArchived, http.StatusConflict, "toggle_archived", "This toggle is archived. Restore an earlier state first."},
	{toggle.ErrChanged, http.StatusConflict, "toggle_changed", "Someone changed this toggle after you loaded it. Load it again."},
	{toggle.ErrKeyTaken, http.StatusConflict, "key_taken", "A category with this key exists."},
	{toggle.ErrCategoryNotEmpty, http.StatusConflict, "category_not_empty", "This category still has toggles. Archived ones count too."},
	{toggle.ErrGroupsUnavailable, http.StatusServiceUnavailable, "groups_unavailable", "The user groups can't be checked now. Try again."},
	{toggle.ErrNotLoaded, http.StatusServiceUnavailable, "not_ready", "The service can't answer yet."},
}

func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		request    *requestError
		validation *toggle.ValidationError
		tooLarge   *http.MaxBytesError
	)
	switch {
	case errors.As(err, &request):
		writeError(w, request.status, request.body)
		return
	case errors.As(err, &validation):
		writeError(w, http.StatusUnprocessableEntity, errorBody{
			Code: "validation_failed", Message: validation.Message, Fields: validation.Fields,
		})
		return
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, errorBody{Code: "too_large", Message: "The request is too large."})
		return
	}
	status, body := http.StatusInternalServerError, internalError
	for _, known := range knownErrors {
		if errors.Is(err, known.err) {
			status, body = known.status, errorBody{Code: known.code, Message: known.message}
			break
		}
	}
	if status >= http.StatusInternalServerError {
		a.logger.ErrorContext(r.Context(), "request failed", "request_id", w.Header().Get("X-Request-ID"),
			"route", r.Pattern, "error", err)
	}
	writeError(w, status, body)
}

func writeError(w http.ResponseWriter, status int, body errorBody) {
	_ = writeJSON(w, status, body)
}
