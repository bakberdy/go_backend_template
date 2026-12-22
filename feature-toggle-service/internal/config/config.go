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
		OIDCIssuer:          issuer,
		OIDCKeysURL:         cmp.Or(getenv("OIDC_KEYS_URL"), issuer+endpoints+"certs"),
		OIDCTokenURL:        cmp.Or(getenv("OIDC_TOKEN_URL"), issuer+endpoints+"token"),
		OIDCClientSecret:    getenv("OIDC_CLIENT_SECRET"),
		AppOIDCIssuer:       appIssuer,
		AppOIDCKeysURL:      cmp.Or(getenv("APP_OIDC_KEYS_URL"), appIssuer+endpoints+"certs"),
	}

	var problems []error
	report := func(problem string) { problems = append(problems, errors.New(problem)) }
	if c.Environment != Development && c.Environment != Production {
		report(fmt.Sprintf("ENVIRONMENT must be %q or %q", Development, Production))
	}
	switch c.AuthMode {
	case AuthNone:
		if c.Environment != Development {
			report("AUTH_MODE=none is allowed only with ENVIRONMENT=development")
		}
	case AuthKeycloak:
		for _, realm := range []struct{ name, issuer string }{{"OIDC_ISSUER", c.OIDCIssuer}, {"APP_OIDC_ISSUER", c.AppOIDCIssuer}} {
			if scheme := webScheme(realm.issuer); scheme == "" {
				report(realm.name + " must be the address of a Keycloak realm")
			} else if c.Environment == Production && scheme != "https" {
				report(realm.name + " must use https in production")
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
	if webScheme(c.UserGroupServiceURL) == "" {
		report("USER_GROUP_SERVICE_URL must be the address of user-group-service")
	}
	return c, errors.Join(problems...)
}

// webScheme returns http or https, or "" if address is no web address.
func webScheme(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.Scheme
}
