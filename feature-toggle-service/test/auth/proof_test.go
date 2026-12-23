package auth_test

import (
	"crypto"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"feature-toggle-service/internal/auth"
	"feature-toggle-service/test/support"
)

// The requests in these tests go to another address: the service must trust its
// setting, not the request.
const (
	publicURL = "https://api.example.com/service"
	things    = publicURL + "/things"
)

// deviceRealm signs tokens like Keycloak and checks them like a service.
type deviceRealm struct {
	t       *testing.T
	sign    func(claims map[string]any) string
	service *auth.Keycloak
}

func newDeviceRealm(t *testing.T) deviceRealm {
	t.Helper()
	key := newKey(t)
	return deviceRealm{
		t:       t,
		sign:    func(claims map[string]any) string { return sign(t, jose.RS256, key, claims) },
		service: auth.NewKeycloak(testIssuer, newKeyServer(t, "key-1", key).URL, publicURL),
	}
}

// token returns a token that is tied to the key with this thumbprint.
func (r deviceRealm) token(thumbprint string, changes map[string]any) string {
	claims := claimsWith(map[string]any{"typ": "DPoP", "cnf": map[string]any{"jkt": thumbprint}})
	maps.Copy(claims, changes)
	return r.sign(claims)
}

func (r deviceRealm) ask(target, authorization string, proofs ...string) (auth.Caller, error) {
	request := httptest.NewRequest("GET", target, nil)
	request.Header.Set("Authorization", authorization)
	for _, proof := range proofs {
		request.Header.Add("DPoP", proof)
	}
	return r.service.Authenticate(request)
}

func (r deviceRealm) wantRefused(name, authorization string, proofs ...string) {
	r.t.Run(name, func(t *testing.T) {
		if caller, err := r.ask("/things", authorization, proofs...); caller.ID != "" || !errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, auth.ErrUnavailable) {
			t.Errorf("caller %q, error %v, want ErrUnauthenticated", caller.ID, err)
		}
	})
}

func ago(d time.Duration) int64 { return time.Now().Add(-d).Unix() }

// TestTokenOfADevice checks a token that is tied to the key of a phone. It is
// worth nothing without a signature of that key for the same request.
func TestTokenOfADevice(t *testing.T) {
	r, phone, thief := newDeviceRealm(t), support.NewDevice(t), support.NewDevice(t)
	token := r.token(phone.Thumbprint(), nil)

	for _, tt := range []struct {
		name, scheme, target, address string
		changes                       map[string]any
	}{
		{"right", "DPoP ", "/things", things, nil},
		{"small letters", "dpop ", "/things", things, nil},
		{"the query isn't signed", "DPoP ", "/things?a=1", things, nil},
		{"special characters", "DPoP ", "/things/a%2Fb%20c", things + "/a%2Fb%20c", nil},
		{"almost a minute old", "DPoP ", "/things", things, map[string]any{"iat": ago(55 * time.Second)}},
		{"a clock that is a little ahead", "DPoP ", "/things", things, map[string]any{"iat": ago(-14 * time.Second)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			caller, err := r.ask(tt.target, tt.scheme+token, phone.Sign("GET", tt.address, token, tt.changes))
			if err != nil || caller.ID != "user-1" || caller.Name != "Test Person" || len(caller.Roles) != 1 {
				t.Errorf("caller = %+v, error %v", caller, err)
			}
		})
	}

	for name, changes := range map[string]map[string]any{
		"no type":                   {"typ": nil},
		"another type":              {"typ": "JWT"},
		"no algorithm":              {"alg": nil},
		"no key":                    {"jwk": nil},
		"private key":               {"jwk": phone.PrivateKey()},
		"no ID":                     {"jti": nil},
		"no method":                 {"htm": nil},
		"another method":            {"htm": "POST"},
		"no address":                {"htu": nil},
		"another path":              {"htu": publicURL + "/others"},
		"another host":              {"htu": "https://evil.example.com/service/things"},
		"address without https":     {"htu": "http://api.example.com/service/things"},
		"address from the request":  {"htu": "http://example.com/things"},
		"address with a query":      {"htu": things + "?a=1"},
		"no token":                  {"ath": nil},
		"another token":             {"ath": support.Hash("another token")},
		"no time":                   {"iat": nil},
		"time in words":             {"iat": "now"},
		"more than a minute old":    {"iat": ago(61 * time.Second)},
		"a clock that is far ahead": {"iat": ago(-17 * time.Second)},
	} {
		r.wantRefused(name, "DPoP "+token, phone.Sign("GET", things, token, changes))
	}

	one, two := phone.Sign("GET", things, token, nil), phone.Sign("GET", things, token, nil)
	parts := strings.Split(one, ".")
	asJSON, err := json.Marshal(map[string]string{"protected": parts[0], "payload": parts[1], "signature": parts[2]})
	if err != nil {
		t.Fatal(err)
	}
	unsigned := phone.Sign("GET", things, token, map[string]any{"alg": "none"})
	for name, proofs := range map[string][]string{
		"no header":                   nil,
		"empty header":                {""},
		"two headers":                 {one, two},
		"two signatures in a header":  {one + ", " + two},
		"signature of something else": {parts[0] + "." + parts[1] + "." + strings.Split(two, ".")[2]},
		"no signature":                {unsigned[:strings.LastIndex(unsigned, ".")+1]},
		"signature as JSON":           {string(asJSON)},
		"key of a thief":              {thief.Sign("GET", things, token, nil)},
		"thief who shows our key":     {thief.Sign("GET", things, token, map[string]any{"jwk": phone.PublicKey()})},
	} {
		r.wantRefused(name, "DPoP "+token, proofs...)
	}
	r.wantRefused("sent as a plain token", "Bearer "+token)
	r.wantRefused("sent as a plain token with a signature", "Bearer "+token, one)
}

// TestWrongTokenOfADevice checks wrong tokens with a signature that is right.
func TestWrongTokenOfADevice(t *testing.T) {
	r, phone := newDeviceRealm(t), support.NewDevice(t)
	key := phone.Thumbprint()
	noKey, keyInPlainToken := r.token("", nil), r.token(key, map[string]any{"typ": "Bearer"})
	for name, token := range map[string]string{
		"plain token":            r.sign(claimsWith(nil)),
		"key in a plain token":   keyInPlainToken,
		"no key":                 noKey,
		"key of another device":  r.token(support.NewDevice(t).Thumbprint(), nil),
		"ID token":               r.token(key, map[string]any{"typ": "ID"}),
		"no client":              r.token(key, map[string]any{"azp": ""}),
		"expired":                r.token(key, map[string]any{"exp": ago(time.Minute)}),
		"other realm":            r.token(key, map[string]any{"iss": "https://id.example.com/realms/other"}),
		"other service":          r.token(key, map[string]any{"aud": "other-service"}),
		"signed by someone else": newDeviceRealm(t).token(key, nil),
	} {
		r.wantRefused(name, "DPoP "+token, phone.Sign("GET", things, token, nil))
	}
	r.wantRefused("key in a plain token, sent as one", "Bearer "+keyInPlainToken)
	r.wantRefused("no key, sent as a plain token", "Bearer "+noKey)
	r.wantRefused("no key and no signature", "DPoP "+noKey)
}

// TestOtherKindsOfKeys has a signature that is right, but not made with ES256.
func TestOtherKindsOfKeys(t *testing.T) {
	r, key := newDeviceRealm(t), newKey(t)
	thumbprint, err := (&jose.JSONWebKey{Key: key.Public()}).Thumbprint(crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	token := r.token(base64.RawURLEncoding.EncodeToString(thumbprint), nil)
	content, err := json.Marshal(map[string]any{"jti": "1", "htm": "GET", "htu": things, "ath": support.Hash(token), "iat": ago(0)})
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{EmbedJWK: true}).WithType("dpop+jwt"))
	if err != nil {
		t.Fatal(err)
	}
	signature, err := signer.Sign(content)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := signature.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	r.wantRefused("RS256", "DPoP "+token, proof)
}
