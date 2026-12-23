package auth

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	// proofLife is how long a signature counts after it was made.
	proofLife = time.Minute
	// clockDrift is how far the clock of a device may be ahead. Keycloak allows
	// the same.
	clockDrift = 15 * time.Second
)

// provenKey checks the header DPoP (RFC 9449), in which an app signs each
// request with a key that never leaves the device: the method, the address and
// the token. It returns the thumbprint of that key. Anybody can make a key, so
// the result means nothing until the token names the same one.
func provenKey(r *http.Request, address, token string) (string, error) {
	proofs := r.Header.Values("DPoP")
	if len(proofs) != 1 {
		return "", errors.New("the request needs exactly one DPoP header")
	}
	// The secure hardware of phones signs with ES256, so nothing else is needed.
	proof, err := jwt.ParseSigned(proofs[0], []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return "", errors.New("the DPoP header is no JWT signed with ES256")
	}
	header := proof.Headers[0]
	if header.ExtraHeaders[jose.HeaderType] != "dpop+jwt" || header.JSONWebKey == nil {
		return "", errors.New("the DPoP header has a wrong type or no key")
	}
	var signed struct {
		ID       string           `json:"jti"`
		Method   string           `json:"htm"`
		Address  string           `json:"htu"`
		Token    string           `json:"ath"`
		IssuedAt *jwt.NumericDate `json:"iat"`
	}
	if err := proof.Claims(header.JSONWebKey, &signed); err != nil {
		return "", errors.New("the DPoP header has a wrong signature or content")
	}
	hash := sha256.Sum256([]byte(token))
	age := time.Since(signed.IssuedAt.Time())
	switch {
	case signed.ID == "":
		return "", errors.New("the DPoP header has no ID")
	case signed.Method != r.Method:
		return "", errors.New("the DPoP header is for another method")
	case signed.Address != address:
		return "", errors.New("the DPoP header is for another address, or PUBLIC_URL is wrong")
	case signed.Token != base64.RawURLEncoding.EncodeToString(hash[:]):
		return "", errors.New("the DPoP header is for another token")
	case age > proofLife || age < -clockDrift:
		return "", errors.New("the DPoP header is too old, or a clock is wrong")
	}
	thumbprint, err := header.JSONWebKey.Thumbprint(crypto.SHA256)
	if err != nil {
		return "", errors.New("the DPoP header has a wrong key")
	}
	return base64.RawURLEncoding.EncodeToString(thumbprint), nil
}
