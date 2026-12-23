package httpapi_test

import (
	"testing"

	"account-service/test/support"
)

func TestProfile(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.WantBody("GET", "/profile", "", `{"display_name":"Anna Test"}`, "X-Test-Name", "Anna Test")
	api.WantBody("PUT", "/profile", `{"display_name":"  Әнна  "}`, `{"display_name":"Әнна"}`)
	api.WantBody("GET", "/profile", "", `{"display_name":"Әнна"}`, "X-Test-Name", "Anna Test")
}

// The user name of an app user is their e-mail address.
func TestEMailAddressIsNoName(t *testing.T) {
	t.Parallel()
	support.StartAPI(t).WantBody("GET", "/profile", "", `{"display_name":""}`)
}

// Whose profile it is comes only from the sign-in. Naming somebody else in the
// request has no effect or is refused.
func TestUsersReachOnlyTheirOwnProfile(t *testing.T) {
	t.Parallel()
	api := support.StartAPI(t)
	api.WantBody("PUT", "/profile", `{"display_name":"Anna"}`, `{"display_name":"Anna"}`)

	api.User = "boris"
	const forged = "/profile?user_id=anna&id=anna&sub=anna"
	headers := []string{"X-User-Id", "anna", "X-Debug-User-Id", "anna"}
	api.WantBody("GET", forged, "", `{"display_name":""}`, headers...)
	api.WantBody("PUT", forged, `{"display_name":"Boris"}`, `{"display_name":"Boris"}`, headers...)
	for _, field := range []string{"user_id", "id", "sub"} {
		api.WantError(400, "bad_request", "PUT", "/profile", `{"display_name":"Eve","`+field+`":"anna"}`)
	}
	api.WantBody("GET", "/profile", "", `{"display_name":"Boris"}`)

	api.User = "anna"
	api.WantBody("GET", "/profile", "", `{"display_name":"Anna"}`)
}
