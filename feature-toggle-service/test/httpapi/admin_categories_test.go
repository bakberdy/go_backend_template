package httpapi_test

import (
	"testing"

	"feature-toggle-service/test/support"
)

func TestCategories(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	created := api.Want(201, "POST", "/admin/categories", `{"key":"payments","name":"Payments","description":"Money","sort_order":2}`)
	if got := support.JSON(t, created); got != `{"archived_toggle_count":0,"description":"Money","key":"payments","name":"Payments","sort_order":2,"toggle_count":0}` {
		t.Errorf("created = %s", got)
	}
	api.WantError(409, "key_taken", "POST", "/admin/categories", `{"key":"payments","name":"Again"}`)
	api.WantError(422, "validation_failed", "POST", "/admin/categories", `{"key":"Bad Key","name":""}`)

	api.CreateToggle("badge", `[]`)
	api.CreateToggle("old", `[]`)
	api.Want(200, "POST", "/admin/feature-toggles/old/archive", "")
	updated := api.Want(200, "PUT", "/admin/categories/seasonal", `{"name":"Season","sort_order":3}`)
	if updated["name"] != "Season" || updated["toggle_count"] != 1.0 || updated["archived_toggle_count"] != 1.0 {
		t.Errorf("updated = %v", updated)
	}
	// The key never changes.
	api.WantError(400, "bad_request", "PUT", "/admin/categories/seasonal", `{"key":"new","name":"Season"}`)
	api.WantError(404, "category_not_found", "PUT", "/admin/categories/unknown", `{"name":"X"}`)

	if got := api.Send("DELETE", "/admin/categories/payments", ""); got.Status != 204 || got.Body != "" {
		t.Errorf("delete = %d %s, want 204", got.Status, got.Body)
	}
	api.WantError(409, "category_not_empty", "DELETE", "/admin/categories/seasonal", "")
	api.WantError(404, "category_not_found", "DELETE", "/admin/categories/payments", "")
	if all := api.Want(200, "GET", "/admin/categories", "")["categories"].([]any); len(all) != 1 {
		t.Errorf("categories = %v", all)
	}
}
