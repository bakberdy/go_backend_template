// Package account holds the rules of the accounts of app users. It knows neither
// HTTP nor SQL: what it needs from a database is described in store.go.
package account

// Service is everything the outside world can do with accounts.
type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }
