package httpapi_test

import (
	"strings"
	"testing"

	"feature-toggle-service/internal/httpapi"
	"feature-toggle-service/test/support"
)

func TestAppValues(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	if got := api.AppValues("", "ios", "1.5.0"); got.Status != 200 || got.Body != `{"revision":0,"toggles":{}}` {
		t.Errorf("without toggles = %d %s", got.Status, got.Body)
	}
	api.CreateToggle("for_testers", `[{"when":{"groups":["testers"]},"value":true}]`)
	api.CreateToggle("for_ios", `[{"when":{"platforms":["ios"]},"value":true}]`)
	api.Want(201, "POST", "/admin/feature-toggles", `{"name":"limit","category":"seasonal","type":"int","default":5,"rules":[],"owner":"mobile"}`)
	api.Want(201, "POST", "/admin/feature-toggles", `{"name":"text","category":"seasonal","type":"string","default":"a","rules":[
		{"when":{"min_app_version":"1.10.0"},"value":"b"}],"owner":"mobile"}`)

	for _, tt := range []struct{ user, platform, version, want string }{
		{"", "ios", "1.9.0", `{"for_ios":{"type":"bool","value":true},"for_testers":{"type":"bool","value":false},"limit":{"type":"int","value":5},"text":{"type":"string","value":"a"}}`},
		{"boris", "android_gms", "1.9.0", `{"for_ios":{"type":"bool","value":false},"for_testers":{"type":"bool","value":false},"limit":{"type":"int","value":5},"text":{"type":"string","value":"a"}}`},
		{"anna", "android_no_gms", "1.10.0", `{"for_ios":{"type":"bool","value":false},"for_testers":{"type":"bool","value":true},"limit":{"type":"int","value":5},"text":{"type":"string","value":"b"}}`},
	} {
		got := api.AppValues(tt.user, tt.platform, tt.version)
		if want := `{"revision":4,"toggles":` + tt.want + `}`; got.Status != 200 || got.Body != want {
			t.Errorf("%q %s %s = %d %s\nwant %s", tt.user, tt.platform, tt.version, got.Status, got.Body, want)
		}
		if cache, kind := got.Header.Get("Cache-Control"), got.Header.Get("Content-Type"); cache != "private, no-cache" || kind != "application/json" {
			t.Errorf("Cache-Control = %q, Content-Type = %q", cache, kind)
		}
	}
}

func TestAppValuesNeedPlatformAndVersion(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	for _, tt := range []struct{ platform, version, code string }{
		{"", "1.5.0", "invalid_platform"}, {"web", "1.5.0", "invalid_platform"},
		{"ios", "", "invalid_app_version"}, {"ios", "1.5.0-beta", "invalid_app_version"},
	} {
		if got := api.AppValues("", tt.platform, tt.version); got.Status != 400 || !strings.Contains(got.Body, `"code":"`+tt.code+`"`) {
			t.Errorf("%q %q = %d %s, want 400 %s", tt.platform, tt.version, got.Status, got.Body, tt.code)
		}
	}
}

// What the app says about its user or groups has no effect. The user comes only
// from the sign-in, which here takes the header X-Debug-User-Id.
func TestAppCantChooseItsUserOrGroups(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateToggle("for_testers", `[{"when":{"groups":["testers"]},"value":true}]`)
	got := api.Send("GET", "/feature-toggles?user_id=anna&groups=testers&group=testers", `{"user_id":"anna","groups":["testers"]}`,
		"X-Platform", "ios", "X-App-Version", "1", "X-User-Id", "anna", "X-Groups", "testers")
	if got.Status != 200 || !strings.Contains(got.Body, `"value":false`) {
		t.Errorf("answer = %d %s, want the default", got.Status, got.Body)
	}
}

func TestAppIsSignedInByItsOwnAuthenticator(t *testing.T) {
	t.Parallel()
	api := serveFake(t, func(o *httpapi.Options) { o.AppAuthenticator = failingAuth{errUnauthenticated} })
	api.WantError(401, "unauthenticated", "GET", "/feature-toggles", "")
	api.Want(200, "GET", "/admin/feature-toggles", "")
}
