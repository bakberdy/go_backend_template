# Feature toggle service

Switches features of the apps on and off without a release. A toggle has a
default value and rules for platforms, app versions, dates and
[user groups](../user-group-service/README.md). People manage toggles, the apps
get their values in one request, and other services can ask for a single value.

A toggle is no permission check: never protect data with one.

## Run it

You need Go 1.27 and Docker.

```bash
docker compose up -d --wait database
ENVIRONMENT=development AUTH_MODE=none USER_GROUP_SERVICE_URL=http://127.0.0.1:8081 DATABASE_URL=postgres://featuretoggle:featuretoggle@127.0.0.1:5442/featuretoggle go run ./cmd/server
```

The service creates its tables by itself and listens on
`http://127.0.0.1:8082`. Only rules with groups need `user-group-service`;
without it the log has one error a minute. To run the service in Docker too:
`docker compose --profile service up --build`.

## Try it

```bash
api=http://127.0.0.1:8082
curl $api/admin/categories -H 'Content-Type: application/json' -d '{"key":"seasonal","name":"Seasonal"}'
curl $api/admin/feature-toggles -H 'Content-Type: application/json' -d '{"name":"seasonal_badge","category":"seasonal","type":"bool","default":false,"rules":[{"when":{"platforms":["ios"]},"value":true}],"owner":"mobile"}'
curl $api/feature-toggles -H 'X-Platform: ios' -H 'X-App-Version: 1.5.0'
curl "$api/internal/feature-toggles/seasonal_badge?platform=android_gms&app_version=1.5.0"
curl $api/admin/feature-toggles/seasonal_badge/history
```

Without sign-in, the header `X-Debug-User-Id: user-1` says which app user asks.

## Run it with sign-in

Start [Keycloak](../keycloak/README.md) and `user-group-service` with sign-in,
then run the service with:

```bash
ENVIRONMENT=development AUTH_MODE=keycloak PUBLIC_URL=http://127.0.0.1:8082 OIDC_ISSUER=http://localhost:8180/realms/staff OIDC_CLIENT_SECRET=local-secret APP_OIDC_ISSUER=http://localhost:8180/realms/app USER_GROUP_SERVICE_URL=http://127.0.0.1:8081 DATABASE_URL=postgres://featuretoggle:featuretoggle@127.0.0.1:5442/featuretoggle go run ./cmd/server
```

Requests then need the header `Authorization: Bearer <access token>`: from the
realm `staff` for `/admin` and `/internal`, and from the realm `app` for
`/feature-toggles`, where it may also be left out. A token that is
[tied to a device](docs/design.md#sign-in) comes as
`Authorization: DPoP <access token>`, together with a signature in the header
`DPoP`.

## Settings

| Variable | Value |
| --- | --- |
| `ENVIRONMENT` | `development` or `production`. Required |
| `AUTH_MODE` | `keycloak` or `none`. Required. `none` works only in development |
| `OIDC_ISSUER` | Address of the Keycloak realm of people and services, exactly as its tokens name it. Required with `keycloak`; `https` in production |
| `OIDC_KEYS_URL` | Where to download the public keys, if the service reaches Keycloak by another address; `https` in production. Default: the `certs` address of the issuer |
| `OIDC_TOKEN_URL` | Where the service gets a token of its own; `https` in production. Default: the `token` address of the issuer |
| `OIDC_CLIENT_SECRET` | Secret of the client `feature-toggle-service`. Required with `keycloak` |
| `APP_OIDC_ISSUER`, `APP_OIDC_KEYS_URL` | The same for the realm of the app users |
| `USER_GROUP_SERVICE_URL` | Address of `user-group-service`. Required; `https` in production |
| `DATABASE_URL` | PostgreSQL address. Required; with `sslmode=verify-full` in production |
| `PUBLIC_URL` | Address of this service for its callers, exactly as they write it, such as `https://toggles.example.com`. [Devices sign it](docs/design.md#sign-in). Required with `keycloak`; `https` in production |
| `HTTP_ADDR` | Where to listen. Default `127.0.0.1:8082` |

With `AUTH_MODE=none` everyone who reaches the service can do everything, so
the service refuses to start that way in production.

In production it also refuses to start with an address that isn't encrypted,
even inside a private network. `sslmode=verify-full` checks the certificate of
the database too; if a private authority signed it, add `sslrootcert=<file>` to
the address.

The service itself answers over plain HTTP. In production, something in front of
it must offer `https`.

## Structure

Every service here has the [same structure](../AGENTS.md). This one has these
topics:

| Topic | Rules: `toggle/` | Database: `postgres/` | People: `httpapi/` | Others: `httpapi/` |
| --- | --- | --- | --- | --- |
| Toggles | `toggles.go`, `draft.go`, `warnings.go` | `toggles.go` | `admin_toggles.go` | |
| Values | `values.go`, `rules.go`, `typed_value.go`, `app_version.go` | | | `app_values.go`, `internal_values.go` |
| Preview | `preview.go` | | `admin_preview.go` | |
| History | `history.go` | `history.go` | `admin_history.go` | |
| Categories | `categories.go` | `categories.go` | `admin_categories.go` | |
| Groups | `groups.go`, `group_uses.go` | | | |

`usergroupclient` calls `user-group-service`. `app/jobs.go` refreshes the
toggles in memory, sends the complete list of used groups and renews the token
of this service.

## Test it

```bash
TEST_DATABASE_URL=postgres://featuretoggle:featuretoggle@127.0.0.1:5442/featuretoggle TEST_KEYCLOAK_URL=http://localhost:8180 go test -race -count=1 ./test/...
```

Without `TEST_DATABASE_URL` the database tests are skipped, and without
`TEST_KEYCLOAK_URL` the tests with real Keycloak tokens. Go measures coverage
only next to a test by default, so name the source folders:

```bash
go test -coverpkg=./internal/... -coverprofile=cover.out ./test/... && go tool cover -html=cover.out
```

After changing how values are worked out or how groups are looked up, also run
`./test/load/load_test.sh`. It measures `GET /feature-toggles` together with a
real `user-group-service` and fails if 95% of the requests take longer than 100
ms.

## Read more

- [`docs/design.md`](docs/design.md): the rules, the roles, the groups and how
  sign-in works.
- [`api/openapi.yaml`](api/openapi.yaml): every request and answer.
