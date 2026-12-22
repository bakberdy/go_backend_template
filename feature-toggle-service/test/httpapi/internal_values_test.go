package httpapi_test

import (
	"testing"

	"feature-toggle-service/test/support"
)

func TestInternalValue(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.CreateToggle("new_profile", `[{"when":{"groups":["testers"]},"value":true}]`)
	api.Want(201, "POST", "/admin/feature-toggles", `{"name":"limit","category":"seasonal","type":"int","default":5,"rules":[
		{"when":{"platforms":["ios"],"min_app_version":"2"},"value":7}],"owner":"mobile"}`)

	const path = "/internal/feature-toggles/"
	api.WantBody(path+"new_profile?user_id=anna&platform=ios&app_version=1.5.0", `{"name":"new_profile","type":"bool","value":true}`)
	api.WantBody(path+"new_profile?user_id=boris&platform=ios&app_version=1.5.0", `{"name":"new_profile","type":"bool","value":false}`)
	api.WantBody(path+"new_profile?platform=ios&app_version=1.5.0", `{"name":"new_profile","type":"bool","value":false}`)
	api.WantBody(path+"new_profile?user_id=&platform=ios&app_version=1.5.0", `{"name":"new_profile","type":"bool","value":false}`)
	api.WantBody(path+"limit?platform=ios&app_version=2.0", `{"name":"limit","type":"int","value":7}`)

	api.WantError(400, "invalid_platform", "GET", path+"limit?app_version=1", "")
	api.WantError(400, "invalid_app_version", "GET", path+"limit?platform=ios", "")
	api.WantError(400, "invalid_user_id", "GET", path+"limit?platform=ios&app_version=1&user_id=a%20b", "")
	api.WantError(404, "toggle_not_found", "GET", path+"unknown?platform=ios&app_version=1", "")
	api.Want(200, "POST", "/admin/feature-toggles/limit/archive", "")
	api.WantError(404, "toggle_not_found", "GET", path+"limit?platform=ios&app_version=1", "")
}
