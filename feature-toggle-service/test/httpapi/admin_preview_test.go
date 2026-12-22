package httpapi_test

import (
	"context"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

func TestPreview(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.Want(201, "POST", "/admin/feature-toggles", support.SeasonalAnimation)
	const path = "/admin/feature-toggles/seasonal_animation/preview"
	for _, tt := range []struct{ body, want string }{
		{`{"user_id":"anna","platform":"android_gms","app_version":"1.4.0"}`, `"value":"fireworks","rule":0}`},
		{`{"user_id":"boris","platform":"ios","app_version":"1.5.0","at":"2026-12-25T00:00:00Z"}`, `"value":"fireworks","rule":1}`},
		{`{"platform":"android_no_gms","app_version":"1.10.0","at":"2026-12-20T03:00:00+03:00"}`, `"value":"happy_new_year","rule":2}`},
		{`{"platform":"ios","app_version":"1.5.0","at":"2027-01-10T00:00:00Z"}`, `"value":"none","rule":null}`},
	} {
		if got := api.Send("POST", path, tt.body); got.Status != 200 || got.Body != `{"name":"seasonal_animation","type":"string",`+tt.want {
			t.Errorf("%s = %d %s, want %s", tt.body, got.Status, got.Body, tt.want)
		}
	}
	api.WantError(400, "invalid_platform", "POST", path, `{"app_version":"1.5.0"}`)
	api.WantError(400, "invalid_app_version", "POST", path, `{"platform":"ios","app_version":"new"}`)
	api.WantError(400, "invalid_user_id", "POST", path, `{"user_id":"a b","platform":"ios","app_version":"1"}`)
	api.WantError(400, "bad_request", "POST", path, `{"platform":"ios","app_version":"1","at":"tomorrow"}`)
	api.WantError(404, "toggle_not_found", "POST", "/admin/feature-toggles/unknown/preview", `{"platform":"ios","app_version":"1"}`)

	api.Groups.Before = func(context.Context, string) error { return toggle.ErrGroupsUnavailable }
	api.WantError(503, "groups_unavailable", "POST", path, `{"user_id":"anna","platform":"ios","app_version":"1"}`)
}
