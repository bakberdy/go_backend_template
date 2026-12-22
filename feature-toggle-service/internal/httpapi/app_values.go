package httpapi

import (
	"encoding/json"
	"net/http"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/toggle"
)

type appValue struct {
	Type  toggle.Type  `json:"type"`
	Value toggle.Value `json:"value"`
}

// appValues answers with every value and nothing else: no rules, groups or
// categories. The user comes only from the sign-in.
func (a *api) appValues(w http.ResponseWriter, r *http.Request) error {
	revision, values, err := a.toggles.Values(r.Context(), toggle.Query{
		UserID: auth.CallerFrom(r.Context()).ID, Platform: r.Header.Get("X-Platform"), AppVersion: r.Header.Get("X-App-Version"),
	})
	if err != nil {
		return err
	}
	toggles := make(map[string]appValue, len(values))
	for name, value := range values {
		toggles[name] = appValue{value.Type(), value}
	}
	// A proxy must not give the values of one user to another.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Revision int64               `json:"revision"`
		Toggles  map[string]appValue `json:"toggles"`
	}{revision, toggles})
	return nil
}
