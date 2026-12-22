package toggle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// protectGroups keeps groups from being archived before a toggle uses them. If
// some don't exist or are archived, it names the rules that have them.
func (s *Service) protectGroups(ctx context.Context, t Toggle, groups []string) error {
	if len(groups) == 0 {
		return nil
	}
	err := s.groups.AddUses(ctx, t.Name, groups)
	var unknown UnknownGroupsError
	if !errors.As(err, &unknown) {
		return err
	}
	problems := map[string]string{}
	for i, rule := range t.Rules {
		isUnknown := func(group string) bool { return slices.Contains(unknown, group) }
		if slices.ContainsFunc(rule.When.Groups, isUnknown) {
			problems[fmt.Sprintf("rules[%d].when.groups", i)] = "Don't exist or are archived: " + strings.Join(unknown, ", ") + "."
		}
	}
	if len(problems) == 0 {
		// The answer names no group of this toggle. It must not count as a yes.
		return fmt.Errorf("%w: %w", ErrGroupsUnavailable, err)
	}
	return invalidToggle(problems)
}

// SendGroupUses tells the user group service every group that a toggle uses. It
// releases the groups that no toggle uses any more and repairs what an earlier
// message has missed. No toggle changes meanwhile, so the list is never older
// than what a change has registered.
func (s *Service) SendGroupUses(ctx context.Context) error {
	return s.store.Exclusive(ctx, func(tx Transaction) error {
		toggles, err := tx.ActiveToggles(ctx)
		if err != nil {
			return err
		}
		uses := map[string][]string{}
		for _, t := range toggles {
			if groups := t.usedGroups(); len(groups) > 0 {
				uses[t.Name] = groups
			}
		}
		unknown, err := s.groups.ReplaceUses(ctx, uses)
		if len(unknown) > 0 {
			s.logger.ErrorContext(ctx, "toggles use groups that don't exist or are archived", "groups", unknown)
		}
		return err
	})
}
