// Package config reads the settings of the service from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	Development = "development"
	Production  = "production"

	AuthNone     = "none"
	AuthKeycloak = "keycloak"
)

// Config holds the settings of the service.
type Config struct {
	Environment string
	AuthMode    string
	DatabaseURL string
	HTTPAddr    string
	// OIDCIssuer is the address of the Keycloak realm, as its tokens name it.
	OIDCIssuer string
	// OIDCKeysURL is where the service downloads the public keys of the realm.
	OIDCKeysURL string
}

// Load reads the settings through getenv and reports every problem at once.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Environment: getenv("ENVIRONMENT"),
		AuthMode:    getenv("AUTH_MODE"),
		DatabaseURL: getenv("DATABASE_URL"),
		HTTPAddr:    getenv("HTTP_ADDR"),
		OIDCIssuer:  strings.TrimSuffix(getenv("OIDC_ISSUER"), "/"),
		OIDCKeysURL: getenv("OIDC_KEYS_URL"),
	}
	if c.OIDCKeysURL == "" {
		c.OIDCKeysURL = c.OIDCIssuer + "/protocol/openid-connect/certs"
	}
	if c.HTTPAddr == "" {
		// Only this computer can reach the service unless a setting opens it.
		c.HTTPAddr = "127.0.0.1:8081"
	}

	var problems []error
	if c.Environment != Development && c.Environment != Production {
		problems = append(problems, fmt.Errorf("ENVIRONMENT must be %q or %q", Development, Production))
	}
	switch c.AuthMode {
	case AuthNone:
		if c.Environment != Development {
			problems = append(problems, errors.New("AUTH_MODE=none is allowed only with ENVIRONMENT=development"))
		}
	case AuthKeycloak:
		if u, err := url.Parse(c.OIDCIssuer); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			problems = append(problems, errors.New("OIDC_ISSUER must be the address of a Keycloak realm"))
		} else if c.Environment == Production && u.Scheme != "https" {
			problems = append(problems, errors.New("OIDC_ISSUER must use https in production"))
		}
	default:
		problems = append(problems, errors.New(`AUTH_MODE must be "none" or "keycloak"`))
	}
	if c.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required"))
	}
	return c, errors.Join(problems...)
}
