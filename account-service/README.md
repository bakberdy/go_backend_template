# Account service

Keeps what belongs to the account of an app user. For now that is the display
name; [the plan](docs/design.md#the-plan) adds a photo, preferences, consents,
trusted devices, a data export and the deletion of the account. Sign-in,
password, e-mail address and sessions stay in [Keycloak](../keycloak/README.md).

## Run it

You need Go 1.27 and Docker.

```bash
docker compose up -d --wait database
ENVIRONMENT=development AUTH_MODE=none DATABASE_URL=postgres://account:account@127.0.0.1:5443/account go run ./cmd/server
```

The service creates its tables by itself and listens on
`http://127.0.0.1:8083`. To run it in Docker too:
`docker compose --profile service up --build`.

## Try it

```bash
api=http://127.0.0.1:8083
curl $api/profile
curl -X PUT $api/profile -H 'Content-Type: application/json' -d '{"display_name":"Clara"}'
curl $api/profile
curl $api/profile -H 'X-Debug-User-Id: user-1'
```

Without sign-in, the header `X-Debug-User-Id: user-1` says which user asks.

## Run it with sign-in

Start [Keycloak](../keycloak/README.md), then run the service with:

```bash
ENVIRONMENT=development AUTH_MODE=keycloak PUBLIC_URL=http://127.0.0.1:8083 APP_OIDC_ISSUER=http://localhost:8180/realms/app DATABASE_URL=postgres://account:account@127.0.0.1:5443/account go run ./cmd/server
```

Every request then needs the header `Authorization: Bearer <access token>`, with
a token from the realm `app`. A token that is
[tied to a device](docs/design.md#sign-in) comes as
`Authorization: DPoP <access token>`, together with a signature in the header
`DPoP`.

## Settings

| Variable | Value |
| --- | --- |
| `ENVIRONMENT` | `development` or `production`. Required |
| `AUTH_MODE` | `keycloak` or `none`. Required. `none` works only in development |
| `APP_OIDC_ISSUER` | Address of the Keycloak realm of the app users, exactly as its tokens name it. Required with `keycloak`; `https` in production |
| `APP_OIDC_KEYS_URL` | Where to download the public keys, if the service reaches Keycloak by another address; `https` in production. Default: the `certs` address of the issuer |
| `DATABASE_URL` | PostgreSQL address. Required; with `sslmode=verify-full` in production |
| `PUBLIC_URL` | Address of this service for its callers, exactly as they write it, such as `https://account.example.com`. [Devices sign it](docs/design.md#sign-in). Required with `keycloak`; `https` in production |
| `HTTP_ADDR` | Where to listen. Default `127.0.0.1:8083` |

With `AUTH_MODE=none` everyone who reaches the service can be any user, so the
service refuses to start that way in production.

In production it also refuses to start with an address that isn't encrypted,
even inside a private network. `sslmode=verify-full` checks the certificate of
the database too; if a private authority signed it, add `sslrootcert=<file>` to
the address.

The service itself answers over plain HTTP. In production, something in front of
it must offer `https`.

## Structure

Every service here has the [same structure](../AGENTS.md). This one has one
topic so far:

| Topic | Rules: `account/` | Database: `postgres/` | Apps: `httpapi/` |
| --- | --- | --- | --- |
| Profile | `profile.go` | `profile.go` | `app_profile.go` |

## Test it

```bash
TEST_DATABASE_URL=postgres://account:account@127.0.0.1:5443/account TEST_KEYCLOAK_URL=http://localhost:8180 go test -race -count=1 ./test/...
```

Without `TEST_DATABASE_URL` the database tests are skipped, and without
`TEST_KEYCLOAK_URL` the tests with real Keycloak tokens. Go measures coverage
only next to a test by default, so name the source folders:

```bash
go test -coverpkg=./internal/... -coverprofile=cover.out ./test/... && go tool cover -html=cover.out
```

## Read more

- [`docs/design.md`](docs/design.md): the rules, how sign-in works and the plan.
- [`api/openapi.yaml`](api/openapi.yaml): every request and answer.
