package postgres_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"user-group-service/internal/group"
	"user-group-service/internal/postgres"
)

var longAgo = time.Time{}

// upload saves the preview of an import. ids are separated by spaces.
func upload(t *testing.T, store *postgres.Store, key string, mode group.Mode, ids string) group.Import {
	t.Helper()
	imp, err := store.CreateImport(t.Context(), key, mode, strings.NewReader(strings.ReplaceAll(ids, " ", "\n")+"\n"), by)
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// load uploads and confirms an import.
func load(t *testing.T, store *postgres.Store, key string, mode group.Mode, ids string) group.Import {
	t.Helper()
	imp, err := store.ConfirmImport(t.Context(), key, upload(t, store, key, mode, ids).ID, longAgo, by)
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// members returns the IDs of a group, separated by spaces.
func members(t *testing.T, store *postgres.Store, key string) string {
	t.Helper()
	ids, err := store.MembersAfter(t.Context(), key, "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(ids, " ")
}

func TestImportModes(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers", "others")
	load(t, store, "others", group.ModeAdd, "a b c")

	for i, step := range []struct {
		mode                              group.Mode
		ids                               string
		inFile, added, removed, unchanged int
		want                              string
	}{
		{group.ModeAdd, "b a b", 2, 2, 0, 0, "a b"},
		{group.ModeAdd, "b c", 2, 1, 0, 2, "a b c"},
		{group.ModeRemove, "a unknown", 2, 0, 1, 2, "b c"},
		{group.ModeReplace, "c d e", 3, 2, 1, 1, "c d e"},
		{group.ModeReplace, "e d c", 3, 0, 0, 3, "c d e"},
	} {
		preview := upload(t, store, "testers", step.mode, step.ids)
		if preview.Status != group.StatusPending || preview.FileIDs != step.inFile || preview.Added != step.added ||
			preview.Removed != step.removed || preview.Unchanged != step.unchanged {
			t.Fatalf("step %d: preview = %+v", i, preview)
		}
		imp, err := store.ConfirmImport(t.Context(), "testers", preview.ID, longAgo, by)
		if err != nil || imp.Status != group.StatusConfirmed || imp.ConfirmedAt == nil {
			t.Fatalf("step %d: confirmed = %+v, error %v", i, imp, err)
		}
		if got := members(t, store, "testers"); got != step.want {
			t.Fatalf("step %d: members = %q, want %q", i, got, step.want)
		}
		g, err := store.Group(t.Context(), "testers")
		if err != nil || g.MemberCount != len(strings.Fields(step.want)) || g.Revision != int64(i+1) {
			t.Fatalf("step %d: group = %+v, error %v", i, g, err)
		}
	}
	if got := members(t, store, "others"); got != "a b c" {
		t.Errorf("members of another group = %q", got)
	}
}

func TestImportWaitsForConfirmation(t *testing.T) {
	t.Parallel()
	store, pool := newStore(t, "testers", "others")
	imp := upload(t, store, "testers", group.ModeAdd, "a b")
	if got := members(t, store, "testers"); got != "" {
		t.Errorf("members before the confirmation = %q", got)
	}

	confirm := func(key, id string, notBefore time.Time) error {
		_, err := store.ConfirmImport(t.Context(), key, id, notBefore, by)
		return err
	}
	for _, tt := range []struct {
		name string
		err  error
		want error
	}{
		{"an expired import", confirm("testers", imp.ID, imp.CreatedAt.Add(time.Second)), group.ErrImportNotFound},
		{"an import of another group", confirm("others", imp.ID, longAgo), group.ErrImportNotFound},
		{"a wrong ID", confirm("testers", "not-an-id", longAgo), group.ErrImportNotFound},
		{"an import", confirm("testers", imp.ID, longAgo), nil},
		{"an import twice", confirm("testers", imp.ID, longAgo), group.ErrImportConfirmed},
	} {
		if !errors.Is(tt.err, tt.want) {
			t.Errorf("confirm %s: error %v, want %v", tt.name, tt.err, tt.want)
		}
	}

	var rows int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM import_rows`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d uploaded IDs stay after the confirmation, error %v", rows, err)
	}
}

func TestImportIsStaleAfterAnotherChange(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers")
	stale := upload(t, store, "testers", group.ModeReplace, "a")
	load(t, store, "testers", group.ModeAdd, "b")
	if _, err := store.ConfirmImport(t.Context(), "testers", stale.ID, longAgo, by); !errors.Is(err, group.ErrImportStale) {
		t.Errorf("error = %v, want ErrImportStale", err)
	}
	if got := members(t, store, "testers"); got != "b" {
		t.Errorf("members = %q", got)
	}
}

func TestTwoConfirmationsAtOnce(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers")
	imports := []group.Import{
		upload(t, store, "testers", group.ModeReplace, "a"),
		upload(t, store, "testers", group.ModeReplace, "b"),
	}
	errs := make([]error, len(imports))
	var wait sync.WaitGroup
	for i, imp := range imports {
		wait.Go(func() { _, errs[i] = store.ConfirmImport(t.Context(), "testers", imp.ID, longAgo, by) })
	}
	wait.Wait()
	if errs[0] != nil {
		errs[0], errs[1] = errs[1], errs[0]
	}
	if errs[0] != nil || !errors.Is(errs[1], group.ErrImportStale) {
		t.Errorf("errors = %v, want one success and one ErrImportStale", errs)
	}
}

func TestArchivedGroupTakesNoImports(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers")
	pending := upload(t, store, "testers", group.ModeAdd, "a")
	if _, err := store.ArchiveGroup(t.Context(), "testers", by); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ConfirmImport(t.Context(), "testers", pending.ID, longAgo, by); !errors.Is(err, group.ErrArchived) {
		t.Errorf("confirm: %v, want ErrArchived", err)
	}
	if _, err := store.CreateImport(t.Context(), "testers", group.ModeAdd, strings.NewReader("b\n"), by); !errors.Is(err, group.ErrArchived) {
		t.Errorf("upload: %v, want ErrArchived", err)
	}
}

func TestDeletePendingImports(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, "testers")
	confirmed := load(t, store, "testers", group.ModeAdd, "a")
	pending := upload(t, store, "testers", group.ModeAdd, "b")

	if count, err := store.DeletePendingImports(t.Context(), pending.CreatedAt); err != nil || count != 0 {
		t.Errorf("deleted %d imports that are not older, error %v", count, err)
	}
	if imports, err := store.Imports(t.Context(), "testers"); err != nil || len(imports) != 2 || imports[0].ID != pending.ID {
		t.Errorf("imports, newest first = %+v, error %v", imports, err)
	}
	if count, err := store.DeletePendingImports(t.Context(), pending.CreatedAt.Add(time.Second)); err != nil || count != 1 {
		t.Errorf("deleted %d imports, want 1, error %v", count, err)
	}
	if imports, err := store.Imports(t.Context(), "testers"); err != nil || len(imports) != 1 || imports[0].ID != confirmed.ID {
		t.Errorf("imports left = %+v, error %v", imports, err)
	}
}
