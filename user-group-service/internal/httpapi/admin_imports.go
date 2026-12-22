package httpapi

import (
	"mime"
	"net/http"
	"time"

	"user-group-service/internal/group"
)

const (
	maxUploadBytes = 50 << 20
	// fileTimeout replaces the short timeouts of the server for files.
	fileTimeout = 10 * time.Minute
)

type importResponse struct {
	ID          string        `json:"id"`
	GroupKey    string        `json:"group_key"`
	Mode        group.Mode    `json:"mode"`
	Status      group.Status  `json:"status"`
	FileIDs     int           `json:"file_ids"`
	Added       int           `json:"added"`
	Removed     int           `json:"removed"`
	Unchanged   int           `json:"unchanged"`
	CreatedBy   actorResponse `json:"created_by"`
	CreatedAt   time.Time     `json:"created_at"`
	ConfirmedAt *time.Time    `json:"confirmed_at"`
}

func toImportResponse(i group.Import) importResponse {
	return importResponse{
		ID: i.ID, GroupKey: i.GroupKey, Mode: i.Mode, Status: i.Status, FileIDs: i.FileIDs,
		Added: i.Added, Removed: i.Removed, Unchanged: i.Unchanged,
		CreatedBy: actorResponse(i.CreatedBy), CreatedAt: i.CreatedAt, ConfirmedAt: i.ConfirmedAt,
	}
}

func (a *api) listImports(w http.ResponseWriter, r *http.Request) error {
	imports, err := a.groups.Imports(r.Context(), r.PathValue("key"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"imports": convert(imports, toImportResponse)})
}

func (a *api) uploadMembers(w http.ResponseWriter, r *http.Request) error {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "text/plain" {
		return &requestError{http.StatusUnsupportedMediaType, errorBody{
			Code: "unsupported_type", Message: "Send the file as the body, with Content-Type text/plain.",
		}}
	}
	if err := allowLongTransfer(w); err != nil {
		return err
	}
	file := http.MaxBytesReader(w, r.Body, maxUploadBytes)
	preview, err := a.groups.Upload(r.Context(), r.PathValue("key"), group.Mode(r.URL.Query().Get("mode")), file, actor(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, toImportResponse(preview))
}

func (a *api) confirmImport(w http.ResponseWriter, r *http.Request) error {
	if err := allowLongTransfer(w); err != nil {
		return err
	}
	imp, err := a.groups.Confirm(r.Context(), r.PathValue("key"), r.PathValue("id"), actor(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, toImportResponse(imp))
}

func allowLongTransfer(w http.ResponseWriter) error {
	control, deadline := http.NewResponseController(w), time.Now().Add(fileTimeout)
	if err := control.SetReadDeadline(deadline); err != nil {
		return err
	}
	return control.SetWriteDeadline(deadline)
}
