package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const maxJSONBytes = 64 * 1024

// readJSON refuses unknown fields, so a misspelled one is never ignored.
func readJSON(w http.ResponseWriter, r *http.Request, into any) error {
	return readLargeJSON(w, r, into, maxJSONBytes)
}

// readLargeJSON is readJSON with another limit.
func readLargeJSON(w http.ResponseWriter, r *http.Request, into any, maxBytes int64) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(into)
	if err == nil {
		if _, extra := decoder.Token(); !errors.Is(extra, io.EOF) {
			return badRequest("The body must be one JSON object.")
		}
		return nil
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return err
	}
	return badRequest("The body can't be read: " + err.Error())
}

// writeJSON always returns nil: once the status is sent, a failed write only
// means that the client has gone.
func writeJSON(w http.ResponseWriter, status int, body any) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
	return nil
}

// convert never returns nil, so an empty list is [] in JSON.
func convert[From, To any](items []From, to func(From) To) []To {
	result := make([]To, 0, len(items))
	for _, item := range items {
		result = append(result, to(item))
	}
	return result
}

func orEmpty(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
