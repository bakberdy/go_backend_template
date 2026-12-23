package httpapi

import (
	"cmp"
	"net/http"
	"time"

	"user-group-service/internal/auth"
	"user-group-service/internal/group"
)

type actorResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type eventResponse struct {
	Action    group.Action  `json:"action"`
	Actor     actorResponse `json:"actor"`
	CreatedAt time.Time     `json:"created_at"`
}

func (a *api) history(w http.ResponseWriter, r *http.Request) error {
	events, err := a.groups.History(r.Context(), r.PathValue("key"))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"events": convert(events, func(e group.Event) eventResponse {
		return eventResponse{Action: e.Action, Actor: actorResponse(e.Actor), CreatedAt: e.CreatedAt}
	})})
}

// actor is who the history names for a change.
func actor(r *http.Request) group.Actor {
	caller := auth.CallerFrom(r.Context())
	return group.Actor{ID: caller.ID, Name: cmp.Or(caller.Name, caller.Username)}
}
