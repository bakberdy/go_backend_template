package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// clientID is this service in Keycloak: the audience of its tokens and the
// owner of its roles.
const clientID = "user-group-service"

// Keycloak signs callers in with the access tokens of one Keycloak realm. It
// checks tokens by itself and asks Keycloak only for its public keys.
type Keycloak struct {
	verifier *oidc.IDTokenVerifier
}

// NewKeycloak trusts the tokens of issuer that are signed with the keys at
// keysURL. It makes no request, so the service can start before Keycloak.
func NewKeycloak(issuer, keysURL string) *Keycloak {
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: 5 * time.Second})
	return &Keycloak{verifier: oidc.NewVerifier(issuer, keySet{oidc.NewRemoteKeySet(ctx, keysURL)}, &oidc.Config{
		ClientID:             clientID,
		SupportedSigningAlgs: []string{oidc.RS256},
	})}
}

type claims struct {
	Type              string `json:"typ"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	ResourceAccess    map[string]struct {
		Roles []string `json:"roles"`
	} `json:"resource_access"`
}

func (k *Keycloak) Authenticate(r *http.Request) (Caller, error) {
	scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || raw == "" {
		return Caller{}, ErrUnauthenticated
	}

	var keysError error
	token, err := k.verifier.Verify(context.WithValue(r.Context(), keysErrorKey{}, &keysError), raw)
	if keysError != nil {
		return Caller{}, fmt.Errorf("%w: %w", ErrUnavailable, keysError)
	}
	if err != nil {
		return Caller{}, fmt.Errorf("%w: %w", ErrUnauthenticated, err)
	}

	var c claims
	if err := token.Claims(&c); err != nil {
		return Caller{}, fmt.Errorf("%w: %w", ErrUnauthenticated, err)
	}
	// Keycloak signs ID tokens with the same keys; only access tokens count.
	if c.Type != "Bearer" || token.Subject == "" {
		return Caller{}, fmt.Errorf("%w: not an access token", ErrUnauthenticated)
	}
	name := c.Name
	if name == "" {
		name = c.PreferredUsername
	}
	return Caller{ID: token.Subject, Name: name, Roles: c.ResourceAccess[clientID].Roles}, nil
}

type keysErrorKey struct{}

// keySet reports through the context that the keys could not be loaded. The
// verifier turns every error into text, which would make a Keycloak that is
// down look like a wrong token.
type keySet struct{ remote *oidc.RemoteKeySet }

func (s keySet) VerifySignature(ctx context.Context, jwt string) ([]byte, error) {
	payload, err := s.remote.VerifySignature(ctx, jwt)
	// Only a failed download has a cause; a wrong signature has none.
	if cause := errors.Unwrap(err); cause != nil {
		if target, ok := ctx.Value(keysErrorKey{}).(*error); ok {
			*target = cause
		}
	}
	return payload, err
}
