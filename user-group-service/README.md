# User group service

Keeps named groups of user IDs. People fill a group by uploading a text file;
other services ask which groups a user is in, or read the members of a group.
They also tell which groups they use, and such a group can't be archived.

## Run it

You need Go 1.27 and Docker.

```bash
docker compose up -d --wait database
ENVIRONMENT=development AUTH_MODE=none DATABASE_URL=postgres://usergroup:usergroup@127.0.0.1:5441/usergroup go run ./cmd/server
```

The service creates its tables by itself and listens on
`http://127.0.0.1:8081`. To run it in Docker too:
`docker compose --profile service up --build`.

## Try it

```bash
api=http://127.0.0.1:8081
curl $api/admin/groups -H 'Content-Type: application/json' -d '{"key":"beta_testers","name":"Beta testers"}'
printf 'user-1\nuser-2\n' > members.txt
curl "$api/admin/groups/beta_testers/imports?mode=add" -H 'Content-Type: text/plain' --data-binary @members.txt
curl -X POST $api/admin/groups/beta_testers/imports/<id from the answer>/confirm
curl $api/internal/users/user-1/groups
curl -OJ $api/admin/groups/beta_testers/members.txt
```

## Run it with sign-in

Start [Keycloak](../keycloak/README.md), then run the service with:

```bash
ENVIRONMENT=development AUTH_MODE=keycloak PUBLIC_URL=http://127.0.0.1:8081 OIDC_ISSUER=http://localhost:8180/realms/staff DATABASE_URL=postgres://usergroup:usergroup@127.0.0.1:5441/usergroup go run ./cmd/server
```

Every request then needs the header `Authorization: Bearer <access token>`. A
token that is [tied to a device](docs/design.md#sign-in) comes as
`Authorization: DPoP <access token>`, together with a signature in the header
`DPoP`.

## Settings

| Variable | Value |
| --- | --- |
| `ENVIRONMENT` | `development` or `production`. Required |
| `AUTH_MODE` | `keycloak` or `none`. Required. `none` works only in development |
| `OIDC_ISSUER` | Address of the Keycloak realm, exactly as its tokens name it. Required with `keycloak`; `https` in production |
| `OIDC_KEYS_URL` | Where to download the public keys, if the service reaches Keycloak by another address; `https` in production. Default: the `certs` address of the issuer |
| `DATABASE_URL` | PostgreSQL address. Required; with `sslmode=verify-full` in production |
| `PUBLIC_URL` | Address of this service for its callers, exactly as they write it, such as `https://groups.example.com`. [Devices sign it](docs/design.md#sign-in). Required with `keycloak`; `https` in production |
| `HTTP_ADDR` | Where to listen. Default `127.0.0.1:8081` |

With `AUTH_MODE=none` everyone who reaches the service can do everything, so
the service refuses to start that way in production.

In production it also refuses to start with an address that isn't encrypted,
even inside a private network. `sslmode=verify-full` checks the certificate of
the database too; if a private authority signed it, add `sslrootcert=<file>` to
the address.

The service itself answers over plain HTTP. In production, something in front of
it must offer `https`, or `feature-toggle-service` refuses its address.

## Structure

Every service here has the [same structure](../AGENTS.md). This one has five
topics:

| Topic | Rules: `group/` | Database: `postgres/` | People: `httpapi/` | Services: `httpapi/` |
| --- | --- | --- | --- | --- |
| Groups | `groups.go` | `groups.go` | `admin_groups.go` | `internal_groups.go` |
| Imports | `imports.go`, `member_file.go` | `imports.go` | `admin_imports.go` | |
| Members | `members.go` | `members.go` | `admin_members.go` | `internal_members.go` |
| History | `history.go` | `history.go` | `admin_history.go` | |
| Uses | `uses.go` | `uses.go` | | `internal_uses.go` |

Every hour `app/cleanup.go` deletes the imports that nobody confirmed.

## Test it

```bash
TEST_DATABASE_URL=postgres://usergroup:usergroup@127.0.0.1:5441/usergroup TEST_KEYCLOAK_URL=http://localhost:8180 go test -race -count=1 ./test/...
```

Without `TEST_DATABASE_URL` the database tests are skipped, and without
`TEST_KEYCLOAK_URL` the tests with real Keycloak tokens. Go measures coverage
only next to a test by default, so name the source folders:

```bash
go test -coverpkg=./internal/... -coverprofile=cover.out ./test/... && go tool cover -html=cover.out
```

After changing a query, also run `./test/load/load_test.sh`: some slow query
plans appear only in groups of several hundred thousand members.

## Read more

- [`docs/design.md`](docs/design.md): the rules, the roles and how sign-in
  works.
- [`api/openapi.yaml`](api/openapi.yaml): every request and answer.
