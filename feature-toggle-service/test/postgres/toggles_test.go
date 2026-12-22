package postgres_test

import (
	"errors"
	"strings"
	"testing"

	"feature-toggle-service/internal/toggle"
	"feature-toggle-service/test/support"
)

// Everything that a toggle can have survives the database.
func TestSaveAndRead(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	for _, text := range []string{
		support.SeasonalAnimation,
		`{"name":"limit","category":"payments","description":"Ünïcode \"quoted\" <b>","type":"int","min":-9007199254740991,"max":9007199254740991,
			"default":-9007199254740991,"rules":[{"when":{"platforms":["ios","android_gms","android_no_gms"]},"value":9007199254740991}],"owner":"payments","archived":true}`,
		`{"name":"smallest","category":"seasonal","type":"bool","default":false,"rules":[{"when":{},"value":true}],"owner":"mobile"}`,
		`{"name":"text","category":"seasonal","type":"string","allowed_values":["","a,b","{c}","NULL"],"default":"","rules":[
			{"when":{"starts_at":"2026-12-20T00:00:00.123456789Z"},"value":"NULL"}],"owner":"mobile","remove_after":"0001-01-01"}`,
	} {
		sent := support.ParseJSON[toggle.Toggle](t, text)
		saved := save(t, store, sent)
		sent.Revision = saved.Revision
		read, err := store.Toggle(t.Context(), sent.Name)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := support.JSON(t, read), support.JSON(t, sent); got != want || support.JSON(t, saved) != want {
			t.Errorf("read %s\nwant %s", got, want)
		}
	}
	if _, err := store.Toggle(t.Context(), "unknown"); !errors.Is(err, toggle.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

// A second save replaces everything, also with nothing.
func TestSaveReplaces(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	save(t, store, support.ParseJSON[toggle.Toggle](t, support.SeasonalAnimation))
	want := boolToggle("seasonal_animation")
	want.Category, want.Owner, want.Description = "payments", "other", "New"
	want.Revision = save(t, store, want).Revision
	if got, err := store.Toggle(t.Context(), want.Name); err != nil || support.JSON(t, got) != support.JSON(t, want) || want.Revision != 2 {
		t.Errorf("toggle = %s, want %s, error %v", support.JSON(t, got), support.JSON(t, want), err)
	}
}

func TestListAndActiveToggles(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t)
	if revision, toggles, err := store.ActiveToggles(t.Context()); err != nil || revision != 0 || len(toggles) != 0 {
		t.Errorf("empty database: revision %d, toggles %v, error %v", revision, toggles, err)
	}
	for _, change := range []func(*toggle.Toggle){
		func(t *toggle.Toggle) { t.Name, t.Description = "seasonal_badge", "Red BADGE" },
		func(t *toggle.Toggle) { t.Name, t.Category = "new_payment", "payments" },
		func(t *toggle.Toggle) { t.Name, t.Archived = "old_badge", true },
		func(t *toggle.Toggle) { t.Name, t.Description = "a_percent", "100% of users" },
	} {
		next := boolToggle("")
		change(&next)
		save(t, store, next)
	}

	names := func(toggles []toggle.Toggle) string {
		var all []string
		for _, one := range toggles {
			all = append(all, one.Name)
		}
		return strings.Join(all, " ")
	}
	for _, tt := range []struct {
		filter toggle.Filter
		want   string
	}{
		{toggle.Filter{}, "a_percent new_payment seasonal_badge"},
		{toggle.Filter{Category: "payments"}, "new_payment"},
		{toggle.Filter{Category: "unknown"}, ""},
		{toggle.Filter{Search: "Badge"}, "seasonal_badge"},
		{toggle.Filter{Search: "red"}, "seasonal_badge"},
		{toggle.Filter{Search: "0%"}, "a_percent"},
		{toggle.Filter{Search: "%"}, "a_percent"},
		{toggle.Filter{Archived: true}, "old_badge"},
		{toggle.Filter{Archived: true, Category: "seasonal", Search: "old"}, "old_badge"},
		{toggle.Filter{Category: "payments", Search: "badge"}, ""},
	} {
		if toggles, err := store.ListToggles(t.Context(), tt.filter); err != nil || names(toggles) != tt.want {
			t.Errorf("%+v finds %q, want %q (error %v)", tt.filter, names(toggles), tt.want, err)
		}
	}

	revision, toggles, err := store.ActiveToggles(t.Context())
	if err != nil || revision != 4 || len(toggles) != 3 {
		t.Errorf("revision %d, %d active toggles, error %v, want 4 and 3", revision, len(toggles), err)
	}
	err = store.Exclusive(t.Context(), func(tx toggle.Transaction) error {
		if _, err := tx.Save(t.Context(), nil, boolToggle("brand_new"), by); err != nil {
			return err
		}
		toggles, err := tx.ActiveToggles(t.Context())
		if len(toggles) != 4 {
			t.Errorf("%d active toggles within the change, want 4", len(toggles))
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
