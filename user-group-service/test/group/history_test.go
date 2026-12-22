package group_test

import (
	"testing"

	"user-group-service/internal/group"
)

func TestHistoryStates(t *testing.T) {
	checkStates(t, "history", nil, func(s *group.Service, key string) error {
		events, err := s.History(t.Context(), key)
		if err == nil && len(events) != 1 {
			t.Errorf("history has %d events, want 1", len(events))
		}
		return err
	})
}
