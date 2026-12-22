package httpapi

import "net/http"

// internalGroup gives other services only what they need. An archived group
// doesn't exist for them.
func (a *api) internalGroup(w http.ResponseWriter, r *http.Request) error {
	g, err := a.groups.GetActive(r.Context(), r.PathValue("key"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{
		"key": g.Key, "name": g.Name, "member_count": g.MemberCount, "revision": g.Revision,
	})
}
