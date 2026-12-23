# Rules

This repository holds independent Go services and the settings of Keycloak,
where people and services sign in.

After adding, moving or renaming a file, or changing an import, run:

```bash
go run tools/check_structure.go
```

## Security comes first

Security is a main part of this project, and every change keeps it. Never
introduce a vulnerability: not for a deadline, a simpler solution, a test or a
temporary workaround. When security conflicts with convenience, speed or
another rule of this file, security wins. If a task can't be done safely, stop
and say why instead of shipping the unsafe version.

- **Closed by default:** every address needs sign-in and a role in
  `httpapi/router.go`, apart from `/healthz` and `/readyz`. App users have no
  roles, so the addresses for them need only sign-in. Another address that
  answers without sign-in shows nothing private, and `docs/design.md` says why
  it is open.
- **Second factor:** a password alone never opens `/admin`. `httpapi/router.go`
  asks for a passkey or an authenticator app on every address with a role, apart
  from `/internal`.
- **Whose data:** a role alone is not enough. When data belongs to a person,
  check that it is the caller's own. Who is calling comes from the token, never
  from the address or the body. Only `/internal` takes the ID of another person,
  and only from a service with the role for it.
- **Tokens:** only `auth` checks them: signature, issuer, audience, expiry and
  type. A token tied to the key of a device counts only with a signature of that
  key for the same request, and never as a plain token. `AUTH_MODE=none` stays
  impossible in production.
- **Input:** everything from outside is untrusted, answers of other services
  included. Check type, length and range, refuse unknown fields in requests, and
  limit the size of every body, upload and list.
- **SQL:** values are always parameters (`$1`), never put into the text of a
  query. A name that can't be a parameter, such as a sort column, comes from a
  fixed list in the code.
- **Calls to others:** never call an address that came from a request. Never set
  `InsecureSkipVerify`. Outside local development, connections use TLS.
- **Limits:** every server, request, query and outgoing call has a timeout.
  Whatever costs much or can be guessed also has a limit on how often it is
  called.
- **Answers:** return only the fields the caller may see. Errors never show SQL,
  stack traces or internal addresses.
- **Secrets and personal data:** never in the repository, an image or a log, and
  secrets never in an address. Production secrets come from the environment.
- **Rights:** a service, its database user and its Keycloak client have only the
  rights they need. Containers don't run as root.
- **Cryptography:** use the standard library, and `crypto/rand` for anything
  that must not be guessed. Compare secrets in constant time. Never invent an
  algorithm.
- **Dependencies:** add one only when it is needed and maintained. `go.sum`
  stays committed.
- **Checks:** never disable or skip a security check to make something pass. Fix
  the cause.

Every address that needs sign-in has tests that refuse a caller without a token,
with the wrong role, without a second factor under `/admin` and, where data
belongs to a person, a caller who asks for someone else's.

Before a change is finished, read its diff once as an attacker would, and run
in the folder of each changed service:

```bash
go vet ./...
```

```bash
go test -race ./...
```

```bash
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

A vulnerability found on the way, also outside the task, is always reported to
the owner. Never publish its details in an open issue or pull request before it
is fixed.

## Every service has the same structure

- Every folder in the root is a service and has the structure below, old or
  new.
- `keycloak` is the only exception: it is a finished product, so its folder
  holds only settings. `tools` holds the check.
- If a service needs something that has no place here, change the structure of
  all services, together with this file and the check. Never make a second
  exception.

The structure, with `user-group-service` as the example:

```text
user-group-service/
  cmd/server/main.go   starts the program, nothing else
  internal/
    app/               app.go creates all parts and passes them on; background jobs
    group/             business rules: service.go, store.go, errors.go, a file per topic
    httpapi/           router.go, middleware.go, health.go, errors.go, json.go, handlers
    postgres/          store.go, migrate.go, migrations/, queries
    auth/              who is calling: auth.go, keycloak.go, proof.go, noauth.go
    config/            config.go: the settings
  test/                mirrors internal/
    support/           helpers and fakes
    load/              load test, if the service needs one
  api/openapi.yaml     every request and answer
  docs/design.md       rules and decisions of the service
  README.md            how to run and test the service
  Dockerfile  .dockerignore  docker-compose.yml  go.mod  go.sum
```

### Names

- The folder, the module in `go.mod` and the client in Keycloak have the same
  name, and it ends with `-service`.
- The package with the business rules has the last word before `-service`:
  `group` in `user-group-service`, `toggle` in `feature-toggle-service`.
- Each system that a service calls has its own package,
  `internal/<system>client`. For example, `usergroupclient` calls
  `user-group-service`. It sends the token of the service itself, from
  `auth/service_token.go`, never that of a user.
- There are no other packages. Names such as `util`, `common` or `model` don't
  say what is inside.

### Imports

A request goes from `httpapi` to the business rules, and from there to
`postgres`.

| Package | May import from its own service | Uses HTTP | Uses SQL |
| --- | --- | --- | --- |
| `cmd/server` | `app` | no | no |
| `app` | every package | yes | yes |
| `httpapi` | business rules, `auth` | yes | no |
| `postgres` | business rules | no | yes |
| `<system>client` | business rules | yes | no |
| `auth` | nothing | yes | no |
| `config` | nothing | no | no |
| business rules | nothing | no | no |

What the business rules need from outside is an interface in their own package,
such as `group.Store`. `postgres` or a client implements it.

### Files

A topic has the same file name in every package:

| File | Holds |
| --- | --- |
| `group/imports.go` | Business rules of imports |
| `postgres/imports.go` | Queries |
| `httpapi/admin_imports.go` | Addresses under `/admin`, for people |
| `httpapi/internal_imports.go` | Addresses under `/internal`, for other services |
| `httpapi/app_imports.go` | All other addresses, for the apps |

`httpapi/router.go` lists every address with the roles that may use it. Change
it together with `api/openapi.yaml`.

### Tests

- The test of `internal/group/imports.go` is `test/group/imports_test.go`. No
  test stands next to the code. Most Go projects do that; this one doesn't, on
  purpose.
- Every file that does something has a test. A file that only declares things,
  such as `group/store.go`, needs none.
- Business rules are tested without a database, queries with a real PostgreSQL.

## Services are independent

- A service never imports another one, and they share no code.
- Each has its own database and database user. Others get its data only over
  HTTP, through `/internal`.
- These files are copies: the text is the same in every service, apart from the
  service's name. Change them in all services at once. What only one service
  needs goes into another file.
  - `auth/keycloak.go`, `auth/proof.go`, and `auth/service_token.go` in services
    that call others
  - `httpapi/middleware.go`, `httpapi/health.go`, `httpapi/json.go`
  - `postgres/migrate.go`
- The same job is done with the same library: `pgx` for PostgreSQL, `go-oidc`
  for sign-in tokens, `go-jose` for the signatures of devices, `oauth2` for the
  token of the service itself, the standard library for the rest. Another library
  needs a reason in `docs/design.md`.

## Every service behaves the same

- **Settings** are environment variables, read only in `config` and listed in
  the service's `README.md`. The same setting has the same name everywhere. No
  real secret is in the repository: the passwords in `docker-compose.yml` and in
  the realms are for local use.
- **Database changes** are new files in `postgres/migrations`, which run at the
  start. Never edit one that has already run.
- **Health:** `/healthz` says that the program runs, `/readyz` that it can also
  do its work. That needs the database, unless `docs/design.md` says how the
  service answers without it.
- **Stopping:** on `SIGTERM` it finishes the running requests first.
- **Logs** are JSON lines on standard output, without user IDs.
- **Errors** are returned or logged, never both. `httpapi/errors.go` turns them
  into answers with a `code` and a `message`.

## A new service

1. Copy `user-group-service` under the new name, and replace the name inside.
2. Replace the topics: business rules, queries, migrations, addresses, roles,
   tests, `api` and `docs`.
3. Take the next free ports: services use 8081, 8082 and so on, their databases
   5441, 5442 and so on.
4. Connect it to [Keycloak](keycloak/README.md#connect-a-service).
5. Add it to the table in [`README.md`](README.md) and run the check.

## Where these rules come from

- Folders: [Go, server project](https://go.dev/doc/modules/layout#server-project).
- Package names: [Go blog](https://go.dev/blog/package-names) and
  [Google's Go style guide](https://google.github.io/styleguide/go/best-practices#util-packages).
- Interfaces: [Go code review comments](https://go.dev/wiki/CodeReviewComments#interfaces).
- Copying a working service:
  [service template](https://microservices.io/patterns/service-template.html).
- Separate databases:
  [database per service](https://microservices.io/patterns/data/database-per-service.html).
- Settings, stopping and logs: [twelve-factor app](https://12factor.net).
- Health checks:
  [Kubernetes probes](https://kubernetes.io/docs/concepts/workloads/pods/probes/).
- Security: [OWASP API Security Top 10](https://owasp.org/API-Security/editions/2023/en/0x11-t10/),
  [Go security best practices](https://go.dev/doc/security/best-practices) and
  [avoiding SQL injection](https://go.dev/doc/database/sql-injection).
- The mirrored tests are our own choice.
