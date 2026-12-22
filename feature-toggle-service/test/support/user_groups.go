package support

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"feature-toggle-service/internal/toggle"
)

// UserGroupService answers over HTTP like user-group-service. Its groups and
// members are those of FakeGroups.
type UserGroupService struct {
	FakeGroups
	URL string

	mu     sync.Mutex
	tokens []string
}

// StartUserGroupService starts it with the group testers, whose only member is
// this user.
func StartUserGroupService(t *testing.T, tester string) *UserGroupService {
	t.Helper()
	s := &UserGroupService{FakeGroups: FakeGroups{Groups: []string{"testers"}, Members: map[string][]string{tester: {"testers"}}}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /internal/users/{userID}/groups", func(w http.ResponseWriter, r *http.Request) {
		groups, err := s.GroupsOfUser(r.Context(), r.PathValue("userID"))
		s.answer(w, map[string]any{"groups": groups}, err)
	})
	mux.HandleFunc("POST /internal/group-uses", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Item   string   `json:"item"`
			Groups []string `json:"groups"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err == nil {
			err = s.AddUses(r.Context(), body.Item, body.Groups)
		}
		s.answer(w, nil, err)
	})
	mux.HandleFunc("PUT /internal/group-uses", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Uses map[string][]string `json:"uses"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		var unknown []string
		if err == nil {
			unknown, err = s.ReplaceUses(r.Context(), body.Uses)
		}
		s.answer(w, map[string]any{"unknown_groups": append([]string{}, unknown...)}, err)
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.tokens = append(s.tokens, r.Header.Get("Authorization"))
		s.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

// Tokens returns the Authorization header of every request so far.
func (s *UserGroupService) Tokens() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tokens)
}

func (s *UserGroupService) answer(w http.ResponseWriter, body any, err error) {
	var unknown toggle.UnknownGroupsError
	switch {
	case errors.As(err, &unknown):
		w.WriteHeader(http.StatusUnprocessableEntity)
		body = map[string]any{"code": "unknown_groups", "message": "No.", "unknown_groups": unknown}
	case err != nil:
		w.WriteHeader(http.StatusInternalServerError)
		body = map[string]any{"code": "internal", "message": err.Error()}
	case body == nil:
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_ = json.NewEncoder(w).Encode(body)
}
