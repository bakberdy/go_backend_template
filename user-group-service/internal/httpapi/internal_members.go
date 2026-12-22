package httpapi

import (
	"net/http"
	"strconv"
)

func (a *api) internalMembers(w http.ResponseWriter, r *http.Request) error {
	query := r.URL.Query()
	limit := 0
	if value := query.Get("limit"); value != "" {
		var err error
		if limit, err = strconv.Atoi(value); err != nil || limit < 1 {
			return badRequest("limit must be a whole number from 1 to 10000.")
		}
	}
	ids, next, err := a.groups.Members(r.Context(), r.PathValue("key"), query.Get("cursor"), limit)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"user_ids": orEmpty(ids), "next_cursor": next})
}

func (a *api) internalUserGroups(w http.ResponseWriter, r *http.Request) error {
	keys, err := a.groups.GroupsOf(r.Context(), r.PathValue("userID"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"groups": orEmpty(keys)})
}
