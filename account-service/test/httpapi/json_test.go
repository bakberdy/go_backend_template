package httpapi_test

import (
	"strings"
	"testing"
)

func TestWrongJSONIsRefused(t *testing.T) {
	t.Parallel()
	api := serveFake(t)
	for _, body := range []string{
		"",
		"display_name=Anya",
		`{"display_name":"Anya"`,
		`{"display_name":1}`,
		`["Anya"]`,
		`{"display_name":"Anya","dispaly_name":"typo"}`,
		`{"display_name":"Anya"}{"display_name":"Anna"}`,
	} {
		api.WantError(400, "bad_request", "PUT", "/profile", body)
	}
	api.WantError(413, "too_large", "PUT", "/profile", `{"display_name":"`+strings.Repeat("a", 64*1024)+`"}`)
	api.WantBody("PUT", "/profile", ` {"display_name":"Anya"} `, `{"display_name":"Anya"}`)
}
