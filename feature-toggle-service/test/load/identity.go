package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// identity plays Keycloak: it signs tokens for anybody in both realms.
type identity struct {
	*httptest.Server
	signer jose.Signer
}

func startIdentity() (*identity, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "load"}}, nil)
	if err != nil {
		return nil, err
	}
	id := &identity{signer: signer}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /realms/{realm}/protocol/openid-connect/certs", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "load", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("POST /realms/staff/protocol/openid-connect/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": id.token("staff", "feature-toggle-service", "group-reader"), "token_type": "Bearer", "expires_in": 300,
		})
	})
	id.Server = httptest.NewServer(mux)
	return id, nil
}

func (id *identity) issuer(realm string) string { return id.URL + "/realms/" + realm }

// token signs somebody in at both services, with this role or without one. The
// second factor opens /admin.
func (id *identity) token(realm, subject, role string) string {
	services := []string{"feature-toggle-service", "user-group-service"}
	access := map[string]any{}
	for _, service := range services {
		if role != "" {
			access[service] = map[string]any{"roles": []string{role}}
		}
	}
	payload, err := json.Marshal(map[string]any{
		"iss": id.issuer(realm), "sub": subject, "aud": services, "azp": "feature-toggle-service", "typ": "Bearer",
		"exp": time.Now().Add(time.Hour).Unix(), "resource_access": access, "amr": []string{"pwd", "otp"},
	})
	if err != nil {
		panic(err)
	}
	signature, err := id.signer.Sign(payload)
	if err != nil {
		panic(err)
	}
	token, err := signature.CompactSerialize()
	if err != nil {
		panic(err)
	}
	return token
}
