package auth

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// clientID is this service in Keycloak: the audience of its tokens and the
// owner of its roles.
const clientID = "feature-toggle-service"

// Keycloak signs callers in with the access tokens of one Keycloak realm. It
// checks tokens by itself and asks Keycloak only for its public keys.
type Keycloak struct {
	verifier  *oidc.IDTokenVerifier
	publicURL string
}

// NewKeycloak trusts the tokens of issuer that are signed with the keys at
// keysURL. publicURL is the address of this service for the apps, which their
// devices sign. NewKeycloak makes no request, so the service can start before
// Keycloak.
func NewKeycloak(issuer, keysURL, publicURL string) *Keycloak {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &keysTransport{}}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), client), keysURL)
	return &Keycloak{publicURL: publicURL, verifier: oidc.NewVerifier(issuer, keySet{keys}, &oidc.Config{
		ClientID:             clientID,
		SupportedSigningAlgs: []string{oidc.RS256},
	})}
}

// The realm staff writes into a token how the person signed in. These are its
// names for a passkey and for a code from an authenticator app.
var secondFactors = []string{"pop", "otp"}

type claims struct {
	Type              string `json:"typ"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	AuthorizedParty   string `json:"azp"`
	// Methods are the ways in which the person signed in, the password included.
	Methods []string `json:"amr"`
	// Confirmation holds the thumbprint of the key that the token is tied to.
	Confirmation struct {
		Key string `json:"jkt"`
	} `json:"cnf"`
	ResourceAccess map[string]struct {
		Roles []string `json:"roles"`
	} `json:"resource_access"`
}

// Authenticate accepts plain tokens as Bearer and tokens tied to the key of a
// device as DPoP. A tied token counts only with the signature of its key for this
// request, so a copy of the token alone opens nothing. That is why neither kind
// may pass for the other.
func (k *Keycloak) Authenticate(r *http.Request) (Caller, error) {
	scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	tied := strings.EqualFold(scheme, "DPoP")
	if raw == "" || !tied && !strings.EqualFold(scheme, "Bearer") {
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
	kind, key := "Bearer", ""
	if tied {
		kind = "DPoP"
		if key, err = provenKey(r, k.publicURL+r.URL.EscapedPath(), raw); err != nil {
			return Caller{}, fmt.Errorf("%w: %w", ErrUnauthenticated, err)
		}
	}
	// Keycloak signs ID tokens with the same keys; only access tokens count.
	if c.Type != kind || token.Subject == "" || c.AuthorizedParty == "" {
		return Caller{}, fmt.Errorf("%w: not an access token for %s", ErrUnauthenticated, kind)
	}
	if c.Confirmation.Key != key {
		return Caller{}, fmt.Errorf("%w: the token is tied to another key", ErrUnauthenticated)
	}
	name := c.Name
	if name == "" {
		name = c.PreferredUsername
	}
	return Caller{
		ID:     token.Subject,
		Name:   name,
		Client: c.AuthorizedParty,
		Roles:  c.ResourceAccess[clientID].Roles,
		SecondFactor: slices.ContainsFunc(c.Methods, func(method string) bool {
			return slices.Contains(secondFactors, method)
		}),
	}, nil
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

// keysPause is the shortest time between two downloads of the keys. Every token
// with an unknown key asks for one, and anybody can send such tokens.
const keysPause = time.Second

// keysTransport downloads the keys. During the pause it repeats the last answer.
type keysTransport struct {
	mu     sync.Mutex
	next   time.Time // the end of the pause
	answer []byte
	err    error
}

func (t *keysTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !time.Now().Before(t.next) {
		t.answer, t.err = download(r)
		t.next = time.Now().Add(keysPause)
	}
	if t.err != nil {
		return nil, t.err
	}
	return http.ReadResponse(bufio.NewReader(bytes.NewReader(t.answer)), r)
}

func download(r *http.Request) ([]byte, error) {
	response, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return httputil.DumpResponse(response, true)
}
