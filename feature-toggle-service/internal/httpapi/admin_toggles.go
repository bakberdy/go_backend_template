package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"feature-toggle-service/internal/toggle"
)

// maxToggleBytes has room for a toggle with many rules, groups and long texts.
const maxToggleBytes = 1 << 20

// toggleRequest is a toggle that a person saves.
type toggleRequest struct {
	toggle.Draft
	// BasedOnRevision is what the person has seen. A new toggle doesn't need it.
	BasedOnRevision int64 `json:"based_on_revision"`
}

type toggleResponse struct {
	toggle.Toggle
	Warnings map[string]string `json:"warnings"`
}

func writeToggle(w http.ResponseWriter, status int, t toggle.Toggle) error {
	return writeJSON(w, status, toggleResponse{t, t.Warnings(time.Now())})
}

func (a *api) listToggles(w http.ResponseWriter, r *http.Request) error {
	query := r.URL.Query()
	filter := toggle.Filter{Category: query.Get("category"), Search: query.Get("search")}
	if value := query.Get("archived"); value != "" {
		var err error
		if filter.Archived, err = strconv.ParseBool(value); err != nil {
			return badRequest("archived must be true or false.")
		}
	}
	toggles, err := a.toggles.List(r.Context(), filter)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"toggles": toggles})
}

func (a *api) createToggle(w http.ResponseWriter, r *http.Request) error {
	var body toggleRequest
	if err := readLargeJSON(w, r, &body, maxToggleBytes); err != nil {
		return err
	}
	created, err := a.toggles.Create(r.Context(), body.Draft, actor(r))
	if err != nil {
		return err
	}
	return writeToggle(w, http.StatusCreated, created)
}

func (a *api) getToggle(w http.ResponseWriter, r *http.Request) error {
	t, err := a.toggles.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	return writeToggle(w, http.StatusOK, t)
}

func (a *api) updateToggle(w http.ResponseWriter, r *http.Request) error {
	var body toggleRequest
	if err := readLargeJSON(w, r, &body, maxToggleBytes); err != nil {
		return err
	}
	updated, err := a.toggles.Update(r.Context(), r.PathValue("name"), body.Draft, body.BasedOnRevision, actor(r))
	if err != nil {
		return err
	}
	return writeToggle(w, http.StatusOK, updated)
}

func (a *api) archiveToggle(w http.ResponseWriter, r *http.Request) error {
	archived, err := a.toggles.Archive(r.Context(), r.PathValue("name"), actor(r))
	if err != nil {
		return err
	}
	return writeToggle(w, http.StatusOK, archived)
}
