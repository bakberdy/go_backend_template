package httpapi

import (
	"errors"
	"net/http"

	"user-group-service/internal/group"
)

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	Lines   []lineError       `json:"lines,omitempty"`
	// InvalidLines counts every wrong line; Lines holds only the first 100.
	InvalidLines int `json:"invalid_lines,omitempty"`
	// UsedBy lists what keeps a group from being archived.
	UsedBy        []groupUse `json:"used_by,omitempty"`
	UnknownGroups []string   `json:"unknown_groups,omitempty"`
}

type groupUse struct {
	Service string `json:"service"`
	Item    string `json:"item"`
}

type lineError struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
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
	{group.ErrNotFound, http.StatusNotFound, "group_not_found", "This group doesn't exist."},
	{group.ErrImportNotFound, http.StatusNotFound, "import_not_found", "This import doesn't exist or has expired. Upload the file again."},
	{group.ErrKeyTaken, http.StatusConflict, "key_taken", "A group with this key exists. Archived groups keep their key."},
	{group.ErrArchived, http.StatusConflict, "group_archived", "This group is archived and can't be changed."},
	{group.ErrImportConfirmed, http.StatusConflict, "import_confirmed", "This import is already confirmed."},
	{group.ErrImportStale, http.StatusConflict, "import_stale", "The members changed after the preview. Upload the file again."},
	{group.ErrInvalidMode, http.StatusBadRequest, "invalid_mode", "The mode must be add, remove or replace."},
	{group.ErrInvalidUserID, http.StatusBadRequest, "invalid_user_id", "This is not a valid user ID."},
	{group.ErrEmptyFile, http.StatusUnprocessableEntity, "empty_file", "The file has no user IDs."},
	{group.ErrTooManyIDs, http.StatusRequestEntityTooLarge, "too_many_ids", "The file has more than 1,000,000 user IDs."},
}

func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		request    *requestError
		validation group.ValidationError
		file       *group.InvalidFileError
		inUse      group.InUseError
		unknown    group.UnknownGroupsError
		tooLarge   *http.MaxBytesError
	)
	switch {
	case errors.As(err, &request):
		writeError(w, request.status, request.body)
		return
	case errors.As(err, &validation):
		writeError(w, http.StatusUnprocessableEntity, errorBody{
			Code: "validation_failed", Message: "Some fields are wrong.", Fields: validation,
		})
		return
	case errors.As(err, &file):
		body := errorBody{Code: "invalid_file", Message: "Some lines are not user IDs. Nothing was imported.", InvalidLines: file.Total}
		for _, l := range file.Lines {
			body.Lines = append(body.Lines, lineError(l))
		}
		writeError(w, http.StatusUnprocessableEntity, body)
		return
	case errors.As(err, &inUse):
		writeError(w, http.StatusConflict, errorBody{
			Code: "group_in_use", Message: "This group is still in use, so it can't be archived.",
			UsedBy: convert(inUse, func(u group.Use) groupUse { return groupUse(u) }),
		})
		return
	case errors.As(err, &unknown):
		writeError(w, http.StatusUnprocessableEntity, errorBody{
			Code: "unknown_groups", Message: "Some groups don't exist or are archived.", UnknownGroups: unknown,
		})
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
