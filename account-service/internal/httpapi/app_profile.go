package httpapi

import (
	"net/http"

	"account-service/internal/account"
	"account-service/internal/auth"
)

type profileBody struct {
	DisplayName string `json:"display_name"`
}

func (a *api) getProfile(w http.ResponseWriter, r *http.Request) error {
	caller := auth.CallerFrom(r.Context())
	p, err := a.accounts.Profile(r.Context(), caller.ID, caller.Name)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, profileBody(p))
}

func (a *api) updateProfile(w http.ResponseWriter, r *http.Request) error {
	var body profileBody
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	p, err := a.accounts.UpdateProfile(r.Context(), auth.CallerFrom(r.Context()).ID, account.Profile(body))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, profileBody(p))
}
