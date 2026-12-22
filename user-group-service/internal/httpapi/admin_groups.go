package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"user-group-service/internal/group"
)

type groupResponse struct {
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Archived    bool      `json:"archived"`
	MemberCount int       `json:"member_count"`
	Revision    int64     `json:"revision"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (a *api) listGroups(w http.ResponseWriter, r *http.Request) error {
	query := r.URL.Query()
	archived := false
	if value := query.Get("archived"); value != "" {
		var err error
		if archived, err = strconv.ParseBool(value); err != nil {
			return badRequest("archived must be true or false.")
		}
	}
	groups, err := a.groups.List(r.Context(), archived, query.Get("search"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"groups": convert(groups, func(g group.Group) groupResponse { return groupResponse(g) })})
}

func (a *api) createGroup(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Key         string `json:"key"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	g, err := a.groups.Create(r.Context(), body.Key, body.Name, body.Description, actor(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, groupResponse(g))
}

func (a *api) getGroup(w http.ResponseWriter, r *http.Request) error {
	g, err := a.groups.Get(r.Context(), r.PathValue("key"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, groupResponse(g))
}

func (a *api) updateGroup(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	g, err := a.groups.Update(r.Context(), r.PathValue("key"), body.Name, body.Description, actor(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, groupResponse(g))
}

func (a *api) archiveGroup(w http.ResponseWriter, r *http.Request) error {
	g, err := a.groups.Archive(r.Context(), r.PathValue("key"), actor(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, groupResponse(g))
}
