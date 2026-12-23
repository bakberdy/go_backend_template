// Package config reads the settings of the service from environment variables.
package config

import (
	"cmp"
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
	// UserGroupServiceURL is the address of user-group-service.
	UserGroupServiceURL string

	// PublicURL is the address of this service for its callers. An app signs it
	// with the key of its device.
	PublicURL string

	// OIDCIssuer is the address of the Keycloak realm of people and services, as
	// its tokens name it.
	OIDCIssuer string
	// OIDCKeysURL is where the service downloads the public keys of the realm.
	OIDCKeysURL string
	// OIDCTokenURL is where the service gets a token of its own, with its secret.
	OIDCTokenURL     string
	OIDCClientSecret string

	// AppOIDCIssuer and AppOIDCKeysURL are those of the realm of the app users.
	AppOIDCIssuer  string
	AppOIDCKeysURL string
}

// Load reads the settings through getenv and reports every problem at once.
func Load(getenv func(string) string) (Config, error) {
	const endpoints = "/protocol/openid-connect/"
	issuer := strings.TrimSuffix(getenv("OIDC_ISSUER"), "/")
	appIssuer := strings.TrimSuffix(getenv("APP_OIDC_ISSUER"), "/")
	c := Config{
		Environment: getenv("ENVIRONMENT"),
		AuthMode:    getenv("AUTH_MODE"),
		DatabaseURL: getenv("DATABASE_URL"),
		// Only this computer can reach the service unless a setting opens it.
		HTTPAddr:            cmp.Or(getenv("HTTP_ADDR"), "127.0.0.1:8082"),
		UserGroupServiceURL: getenv("USER_GROUP_SERVICE_URL"),
		PublicURL:           strings.TrimSuffix(getenv("PUBLIC_URL"), "/"),
		OIDCIssuer:          issuer,
		OIDCKeysURL:         cmp.Or(getenv("OIDC_KEYS_URL"), issuer+endpoints+"certs"),
		OIDCTokenURL:        cmp.Or(getenv("OIDC_TOKEN_URL"), issuer+endpoints+"token"),
		OIDCClientSecret:    getenv("OIDC_CLIENT_SECRET"),
		AppOIDCIssuer:       appIssuer,
		AppOIDCKeysURL:      cmp.Or(getenv("APP_OIDC_KEYS_URL"), appIssuer+endpoints+"certs"),
	}

	var problems []error
	report := func(problem string) { problems = append(problems, errors.New(problem)) }
	// checkAddress reports a setting that isn't the web address it must be. In
	// production the connection must also be encrypted.
	checkAddress := func(name, address, kind string) {
		u, err := url.Parse(address)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			report(name + " must be " + kind)
		} else if c.Environment == Production && u.Scheme != "https" {
			report(name + " must use https in production")
		}
	}
	if c.Environment != Development && c.Environment != Production {
		report(fmt.Sprintf("ENVIRONMENT must be %q or %q", Development, Production))
	}
	switch c.AuthMode {
	case AuthNone:
		if c.Environment != Development {
			report("AUTH_MODE=none is allowed only with ENVIRONMENT=development")
		}
	case AuthKeycloak:
		checkAddress("PUBLIC_URL", c.PublicURL, "the address of this service for its callers")
		checkAddress("OIDC_ISSUER", c.OIDCIssuer, "the address of a Keycloak realm")
		checkAddress("APP_OIDC_ISSUER", c.AppOIDCIssuer, "the address of a Keycloak realm")
		// If one isn't set, it starts with an issuer, which is checked already.
		for _, name := range []string{"OIDC_KEYS_URL", "OIDC_TOKEN_URL", "APP_OIDC_KEYS_URL"} {
			if address := getenv(name); address != "" {
				checkAddress(name, address, "a web address")
			}
		}
		if c.OIDCClientSecret == "" {
			report("OIDC_CLIENT_SECRET is required")
		}
	default:
		report(`AUTH_MODE must be "none" or "keycloak"`)
	}
	if c.DatabaseURL == "" {
		report("DATABASE_URL is required")
	}
	checkAddress("USER_GROUP_SERVICE_URL", c.UserGroupServiceURL, "the address of user-group-service")
	return c, errors.Join(problems...)
}
