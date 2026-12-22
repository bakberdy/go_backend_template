package httpapi

import (
	"net/http"

	"user-group-service/internal/auth"
)

// maxUsesBytes has room for tens of thousands of uses.
const maxUsesBytes = 5 << 20

// The service that uses a group is the one that the token names. A request can't
// speak for another service.

func (a *api) addGroupUses(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Item   string   `json:"item"`
		Groups []string `json:"groups"`
	}
	if err := readLargeJSON(w, r, &body, maxUsesBytes); err != nil {
		return err
	}
	if err := a.groups.AddUses(r.Context(), auth.CallerFrom(r.Context()).Client, body.Item, body.Groups); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) replaceGroupUses(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Uses map[string][]string `json:"uses"`
	}
	if err := readLargeJSON(w, r, &body, maxUsesBytes); err != nil {
		return err
	}
	unknown, err := a.groups.ReplaceUses(r.Context(), auth.CallerFrom(r.Context()).Client, body.Uses)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"unknown_groups": orEmpty(unknown)})
}
