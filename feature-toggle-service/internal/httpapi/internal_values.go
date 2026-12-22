package httpapi

import (
	"net/http"

	"feature-toggle-service/internal/toggle"
)

type valueResponse struct {
	Name  string       `json:"name"`
	Type  toggle.Type  `json:"type"`
	Value toggle.Value `json:"value"`
}

func (a *api) internalValue(w http.ResponseWriter, r *http.Request) error {
	name, query := r.PathValue("name"), r.URL.Query()
	value, err := a.toggles.Value(r.Context(), name, toggle.Query{
		UserID: query.Get("user_id"), Platform: query.Get("platform"), AppVersion: query.Get("app_version"),
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, valueResponse{name, value.Type(), value})
}
