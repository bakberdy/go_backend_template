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
		"key=x",
		`{"key":"x"`,
		`{"key":1,"name":"X"}`,
		`{"key":"x","name":"X","nmae":"typo"}`,
		`{"key":"x","name":"X"}{"key":"y","name":"Y"}`,
	} {
		api.WantError(400, "bad_request", "POST", "/admin/categories", body)
	}
	api.WantError(413, "too_large", "POST", "/admin/categories", `{"key":"`+strings.Repeat("x", 64*1024)+`"}`)
	api.Want(201, "POST", "/admin/categories", ` {"key":"x","name":"X"} `)
}
