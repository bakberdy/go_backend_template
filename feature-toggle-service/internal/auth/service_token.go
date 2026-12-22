package auth

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// ServiceToken is the sign-in of this service at other services. It is renewed
// ahead of time, so nobody who needs it waits for Keycloak.
type ServiceToken struct {
	credentials clientcredentials.Config
	current     atomic.Pointer[oauth2.Token]
}

// NewServiceToken gets tokens at tokenURL with the secret of this service. It
// makes no request, so the service can start before Keycloak.
func NewServiceToken(tokenURL, secret string) *ServiceToken {
	return &ServiceToken{credentials: clientcredentials.Config{
		ClientID: clientID, ClientSecret: secret, TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams,
	}}
}

// Renew gets a new token and returns when it expires.
func (s *ServiceToken) Renew(ctx context.Context) (expires time.Time, err error) {
	token, err := s.credentials.Token(ctx)
	if err != nil {
		return time.Time{}, err
	}
	s.current.Store(token)
	return token.Expiry, nil
}

// Get returns the last token, or an error if it has expired. It never waits.
func (s *ServiceToken) Get() (string, error) {
	token := s.current.Load()
	if token == nil || !time.Now().Before(token.Expiry) {
		return "", errors.New("this service has no valid token")
	}
	return token.AccessToken, nil
}
