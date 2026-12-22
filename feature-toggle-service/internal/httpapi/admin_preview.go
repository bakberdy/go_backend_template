package httpapi

import (
	"net/http"
	"time"

	"feature-toggle-service/internal/toggle"
)

type previewResponse struct {
	valueResponse
	// Rule is the index of the rule that gives the value, as in rules[1]. It is
	// null for the default.
	Rule *int `json:"rule"`
}

func (a *api) previewToggle(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		UserID     string     `json:"user_id"`
		Platform   string     `json:"platform"`
		AppVersion string     `json:"app_version"`
		At         *time.Time `json:"at"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	at := time.Now()
	if body.At != nil {
		at = *body.At
	}
	name := r.PathValue("name")
	query := toggle.Query{UserID: body.UserID, Platform: body.Platform, AppVersion: body.AppVersion}
	value, rule, err := a.toggles.Preview(r.Context(), name, query, at)
	if err != nil {
		return err
	}
	response := previewResponse{valueResponse: valueResponse{name, value.Type(), value}}
	if rule >= 0 {
		response.Rule = &rule
	}
	return writeJSON(w, http.StatusOK, response)
}
