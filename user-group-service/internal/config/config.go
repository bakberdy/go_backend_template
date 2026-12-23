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
	// PublicURL is the address of this service for its callers. An app signs it
	// with the key of its device.
	PublicURL string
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
		PublicURL:   strings.TrimSuffix(getenv("PUBLIC_URL"), "/"),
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
	// checkAddress reports a setting that isn't the web address it must be. In
	// production the connection must also be encrypted.
	checkAddress := func(name, address, kind string) {
		u, err := url.Parse(address)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			problems = append(problems, fmt.Errorf("%s must be %s", name, kind))
		} else if c.Environment == Production && u.Scheme != "https" {
			problems = append(problems, fmt.Errorf("%s must use https in production", name))
		}
	}
	if c.Environment != Development && c.Environment != Production {
		problems = append(problems, fmt.Errorf("ENVIRONMENT must be %q or %q", Development, Production))
	}
	switch c.AuthMode {
	case AuthNone:
		if c.Environment != Development {
			problems = append(problems, errors.New("AUTH_MODE=none is allowed only with ENVIRONMENT=development"))
		}
	case AuthKeycloak:
		checkAddress("PUBLIC_URL", c.PublicURL, "the address of this service for its callers")
		checkAddress("OIDC_ISSUER", c.OIDCIssuer, "the address of a Keycloak realm")
		// If it isn't set, it starts with the issuer, which is checked already.
		if address := getenv("OIDC_KEYS_URL"); address != "" {
			checkAddress("OIDC_KEYS_URL", address, "a web address")
		}
	default:
		problems = append(problems, errors.New(`AUTH_MODE must be "none" or "keycloak"`))
	}
	if c.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required"))
	}
	return c, errors.Join(problems...)
}
