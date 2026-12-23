package httpapi

import (
	"cmp"
	"net/http"
	"strconv"
	"time"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/internal/toggle"
)

type actorResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type changeResponse struct {
	Revision  int64          `json:"revision"`
	Before    *toggle.Toggle `json:"before"`
	After     toggle.Toggle  `json:"after"`
	ChangedBy actorResponse  `json:"changed_by"`
	ChangedAt time.Time      `json:"changed_at"`
}

func (a *api) history(w http.ResponseWriter, r *http.Request) error {
	var before int64
	if value := r.URL.Query().Get("before"); value != "" {
		var err error
		if before, err = strconv.ParseInt(value, 10, 64); err != nil || before < 1 {
			return badRequest("before must be a revision.")
		}
	}
	changes, err := a.toggles.History(r.Context(), r.PathValue("name"), before)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"changes": convert(changes, func(c toggle.Change) changeResponse {
		return changeResponse{c.Revision, c.Before, c.After, actorResponse(c.By), c.At}
	})})
}

func (a *api) restoreToggle(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Revision        int64 `json:"revision"`
		BasedOnRevision int64 `json:"based_on_revision"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	restored, err := a.toggles.Restore(r.Context(), r.PathValue("name"), body.Revision, body.BasedOnRevision, actor(r))
	if err != nil {
		return err
	}
	return writeToggle(w, http.StatusOK, restored)
}

// actor is who the history names for a change.
func actor(r *http.Request) toggle.Actor {
	caller := auth.CallerFrom(r.Context())
	return toggle.Actor{ID: caller.ID, Name: cmp.Or(caller.Name, caller.Username)}
}
