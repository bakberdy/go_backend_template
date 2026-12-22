package postgres_test

import (
	"io"
	"slices"
	"testing"

	"user-group-service/internal/group"
)

func TestHistory(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers", "others")
	load(t, store, "testers", group.ModeAdd, "a")
	upload(t, store, "testers", group.ModeAdd, "b") // changes nothing yet
	editor := group.Actor{ID: "u-2", Name: "Editor"}
	if _, err := store.UpdateGroup(t.Context(), group.Group{Key: "testers", Name: "QA"}, editor); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteMembers(t.Context(), "testers", io.Discard, editor); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ArchiveGroup(t.Context(), "testers", by); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateGroup(t.Context(), group.Group{Key: "testers", Name: "Again"}, by); err == nil {
		t.Fatal("the key is taken, but a second group was created")
	}

	events, err := store.History(t.Context(), "testers")
	if err != nil {
		t.Fatal(err)
	}
	type entry struct {
		action group.Action
		actor  group.Actor
	}
	var got []entry
	for _, event := range events {
		got = append(got, entry{event.Action, event.Actor})
		if event.CreatedAt.IsZero() {
			t.Errorf("%s has no time", event.Action)
		}
	}
	want := []entry{
		{group.ActionArchived, by},
		{group.ActionMembersDownloaded, editor},
		{group.ActionUpdated, editor},
		{group.ActionMembersChanged, by},
		{group.ActionCreated, by},
	}
	if !slices.Equal(got, want) {
		t.Errorf("history = %v, want %v", got, want)
	}
}

func TestHistoryHasLast100Events(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers")
	for range 100 {
		if err := store.WriteMembers(t.Context(), "testers", io.Discard, by); err != nil {
			t.Fatal(err)
		}
	}
	events, err := store.History(t.Context(), "testers")
	if err != nil || len(events) != 100 || events[99].Action != group.ActionMembersDownloaded {
		t.Errorf("%d events, error %v", len(events), err)
	}
}
