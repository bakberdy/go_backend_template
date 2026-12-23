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
	// AppOIDCIssuer is the address of the Keycloak realm of the app users, as its
	// tokens name it.
	AppOIDCIssuer string
	// AppOIDCKeysURL is where the service downloads the public keys of the realm.
	AppOIDCKeysURL string
}

// Load reads the settings through getenv and reports every problem at once.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Environment:    getenv("ENVIRONMENT"),
		AuthMode:       getenv("AUTH_MODE"),
		DatabaseURL:    getenv("DATABASE_URL"),// хранить url базы в одном url как будто не надо ллучше разделить на host, port, user, password, dbname и тд и открыть отдельную структуру Databasemotherfucker и туда все 
		HTTPAddr:       getenv("HTTP_ADDR"),
		PublicURL:      strings.TrimSuffix(getenv("PUBLIC_URL"), "/"),
		AppOIDCIssuer:  strings.TrimSuffix(getenv("APP_OIDC_ISSUER"), "/"),
		AppOIDCKeysURL: getenv("APP_OIDC_KEYS_URL"),
	}
	if c.AppOIDCKeysURL == "" {
		c.AppOIDCKeysURL = c.AppOIDCIssuer + "/protocol/openid-connect/certs"
	}
	if c.HTTPAddr == "" {
		// Only this computer can reach the service unless a setting opens it.
		c.HTTPAddr = "127.0.0.1:8083"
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
	if c.Environment != Development && c.Environment != Production {  // like za etot etot prikol s razdeleniem environment no ia бы не хранил константы в прям тут открыть отедльно папку constants и там хранить все константы 
		problems = append(problems, fmt.Errorf("ENVIRONMENT must be %q or %q", Development, Production))
	}
	switch c.AuthMode {
	case AuthNone:
		if c.Environment != Development {
			problems = append(problems, errors.New("AUTH_MODE=none is allowed only with ENVIRONMENT=development"))
		}
	case AuthKeycloak:
		checkAddress("PUBLIC_URL", c.PublicURL, "the address of this service for its callers")
		checkAddress("APP_OIDC_ISSUER", c.AppOIDCIssuer, "the address of a Keycloak realm")
		// If it isn't set, it starts with the issuer, which is checked already.
		if address := getenv("APP_OIDC_KEYS_URL"); address != "" {
			checkAddress("APP_OIDC_KEYS_URL", address, "a web address")
		}
	default:
		problems = append(problems, errors.New(`AUTH_MODE must be "none" or "keycloak"`))
	}
	if c.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required"))
	}
	return c, errors.Join(problems...)
}
