package httpapi

import (
	"net/http"

	"feature-toggle-service/internal/toggle"
)

type categoryResponse struct {
	Key             string `json:"key"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	SortOrder       int    `json:"sort_order"`
	Toggles         int    `json:"toggle_count"`
	ArchivedToggles int    `json:"archived_toggle_count"`
}

func (a *api) listCategories(w http.ResponseWriter, r *http.Request) error {
	categories, err := a.toggles.Categories(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"categories": convert(categories, func(c toggle.Category) categoryResponse { return categoryResponse(c) })})
}

func (a *api) createCategory(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Key         string `json:"key"`
		Name        string `json:"name"`
		Description string `json:"description"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	created, err := a.toggles.CreateCategory(r.Context(), toggle.Category{
		Key: body.Key, Name: body.Name, Description: body.Description, SortOrder: body.SortOrder,
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, categoryResponse(created))
}

func (a *api) updateCategory(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	updated, err := a.toggles.UpdateCategory(r.Context(), toggle.Category{
		Key: r.PathValue("key"), Name: body.Name, Description: body.Description, SortOrder: body.SortOrder,
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, categoryResponse(updated))
}

func (a *api) deleteCategory(w http.ResponseWriter, r *http.Request) error {
	if err := a.toggles.DeleteCategory(r.Context(), r.PathValue("key")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
