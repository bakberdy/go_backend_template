package postgres_test

import (
	"testing"

	"account-service/internal/account"
	"account-service/internal/postgres"
	"account-service/test/support"
)

func TestProfile(t *testing.T) {
	t.Parallel()
	store := postgres.NewStore(support.Database(t))
	check := func(step, user, want string) {
		t.Helper()
		if p, err := store.Profile(t.Context(), user); err != nil || p.DisplayName != want {
			t.Errorf("%s: %s has the name %q, error %v, want %q", step, user, p.DisplayName, err, want)
		}
	}
	save := func(user, name string) {
		t.Helper()
		if err := store.SaveProfile(t.Context(), user, account.Profile{DisplayName: name}); err != nil {
			t.Fatal(err)
		}
	}

	check("empty database", "anna", "")
	save("anna", "Anna")
	save("boris", "Боря 👨‍🚀")
	check("saved", "anna", "Anna")
	check("saved", "boris", "Боря 👨‍🚀")
	save("anna", "Anya")
	check("saved again", "anna", "Anya")
	check("saved again", "boris", "Боря 👨‍🚀")
	check("saved again", "ANNA", "")
}
