package toggle

import (
	"context"
	"time"
)

// Preview returns the value that a query would get at a certain time and the
// index of the rule that gives it, which is -1 for the default. It uses the saved
// toggle and the current groups of the user. If the groups can't be read, it
// returns ErrGroupsUnavailable instead of a value that may be wrong.
func (s *Service) Preview(ctx context.Context, name string, q Query, at time.Time) (value Value, rule int, err error) {
	t, err := s.Get(ctx, name)
	if err != nil {
		return Value{}, 0, err
	}
	if t.Archived {
		return Value{}, 0, ErrArchived
	}
	request, err := q.request(at)
	if err != nil {
		return Value{}, 0, err
	}
	if q.UserID != "" && len(t.usedGroups()) > 0 {
		if request.Groups, err = s.groups.GroupsOfUser(ctx, q.UserID); err != nil {
			return Value{}, 0, err
		}
	}
	value, rule = t.Evaluate(request)
	return value, rule, nil
}
