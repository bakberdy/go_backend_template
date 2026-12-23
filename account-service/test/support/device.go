package support

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// Device is a phone with a key of its own. Its tokens are tied to that key, and
// it signs every request with it (DPoP, RFC 9449). It uses only the standard
// library, so a mistake in the library that checks the signatures shows up.
type Device struct {
	t    *testing.T
	key  *ecdsa.PrivateKey
	x, y string // the public key
}

// NewDevice returns a phone with a new key.
func NewDevice(t *testing.T) *Device {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := key.PublicKey.Bytes() // one byte for the format, then x and y
	if err != nil {
		t.Fatal(err)
	}
	return &Device{t: t, key: key, x: encode(point[1:33]), y: encode(point[33:])}
}

// PublicKey is the key as it stands in the header DPoP.
func (d *Device) PublicKey() map[string]any {
	return map[string]any{"kty": "EC", "crv": "P-256", "x": d.x, "y": d.y}
}

// PrivateKey is what a device must never send.
func (d *Device) PrivateKey() map[string]any {
	d.t.Helper()
	secret, err := d.key.Bytes()
	if err != nil {
		d.t.Fatal(err)
	}
	key := d.PublicKey()
	key["d"] = encode(secret)
	return key
}

// Thumbprint is the name of the key in a token (RFC 7638).
func (d *Device) Thumbprint() string {
	return Hash(fmt.Sprintf(`{"crv":"P-256","kty":"EC","x":%q,"y":%q}`, d.x, d.y))
}

// Sign returns the header DPoP for a request. The request for a token has no
// token yet. changes make the header wrong: they replace parts of it by name, or
// remove them with nil.
func (d *Device) Sign(method, address, token string, changes map[string]any) string {
	d.t.Helper()
	header := map[string]any{"typ": "dpop+jwt", "alg": "ES256", "jwk": d.PublicKey()}
	content := map[string]any{"jti": rand.Text(), "htm": method, "htu": address, "iat": time.Now().Unix()}
	if token != "" {
		content["ath"] = Hash(token)
	}
	for name, value := range changes {
		part := content
		if _, found := header[name]; found {
			part = header
		}
		if part[name] = value; value == nil {
			delete(part, name)
		}
	}
	text := encode(d.toJSON(header)) + "." + encode(d.toJSON(content))
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, d.key, sum[:])
	if err != nil {
		d.t.Fatal(err)
	}
	return text + "." + encode(slices.Concat(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))))
}

// Token signs a test user in on this device and returns an access token that
// Keycloak has tied to the key.
func (d *Device) Token(realm, user string) string {
	d.t.Helper()
	address := KeycloakURL(d.t) + "/realms/" + realm + "/protocol/openid-connect/token"
	form := url.Values{"grant_type": {"password"}, "client_id": {"local-cli"}, "username": {user}, "password": {"local-password"}}
	request, err := http.NewRequest("POST", address, strings.NewReader(form.Encode()))
	if err != nil {
		d.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("DPoP", d.Sign("POST", address, "", nil))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		d.t.Fatal(err)
	}
	defer response.Body.Close()
	var answer struct {
		Token   string `json:"access_token"`
		Kind    string `json:"token_type"`
		Problem string `json:"error_description"`
	}
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		d.t.Fatal(err)
	}
	if answer.Token == "" || answer.Kind != "DPoP" {
		d.t.Fatalf("Keycloak gave no token tied to the device, but %q: %s", answer.Kind, answer.Problem)
	}
	return answer.Token
}

func (d *Device) toJSON(value any) []byte {
	d.t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		d.t.Fatal(err)
	}
	return text
}

// Hash is the form in which signatures and tokens name something else.
func Hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return encode(sum[:])
}

func encode(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }
