# Keycloak

Signs people, services and app users in. It is independent: it has its own
database and knows nothing about the code of the services. A service only
downloads its public keys and checks tokens by itself.

## Run it

```bash
docker compose up -d --wait
```

Admin console: <http://localhost:8180>. The name and password are in
[`docker-compose.yml`](docker-compose.yml).

## Realms

| Realm | For | Clients |
| --- | --- | --- |
| `staff` | Employees and services | `admin-panel`, `feature-toggle-service`, `user-group-service` |
| `app` | Users of the mobile app | `mobile-app` |

A token of one realm is worth nothing in the other, so an app user can never
reach an admin address.

Roles belong to the service that checks them. They are described in the design
of [`user-group-service`](../user-group-service/docs/design.md#roles) and
[`feature-toggle-service`](../feature-toggle-service/docs/design.md#roles). App
users have no roles.

A service accepts a token only if its audience names the service. In the realm
`staff` Keycloak adds every service in which the caller has a role. In the realm
`app` nobody has one, so the clients there name `feature-toggle-service` by
themselves.

The test users `viewer`, `editor` and `publisher` (realm `staff`) and
`customer@example.com` (realm `app`) are in [`realms/`](realms), with their
password.

## The mobile app

`mobile-app` is set up for the
[Flutter template](https://github.com/bakberdy/flutter_project_template): it
signs people in on Keycloak's page in the browser (authorization code with
PKCE).

- **Redirect addresses** are the app's bundle ids, one for each flavor:
  `com.acme.app:/oauth2redirect` and
  `com.acme.app.development:/oauth2redirect`. An app under another bundle id
  puts its own in `realms/app-realm.json`, as redirect and as post-logout
  redirect addresses (`##` separates them there).
- **Staying signed in** needs the realm role `offline_access`. New accounts get
  it. A user added to a realm file needs `"realmRoles": ["default-roles-app"]`,
  or the app cannot sign them in.
- **`created_at`** in the user info is when the account was created, in
  milliseconds.

In the app's `config/env/client/config.development.json`:

```json
"OIDC_ISSUER": "http://localhost:8180/realms/app",
"OIDC_CLIENT_ID": "mobile-app"
```

On an Android emulator or device, forward the port first:
`adb reverse tcp:8180 tcp:8180`.

## Get a token by hand

The clients `local-cli` and `local-service` exist only for this. The first one
signs a person in, with `realms/app` instead of `realms/staff` an app user:

```bash
curl -s http://localhost:8180/realms/staff/protocol/openid-connect/token \
  -d grant_type=password -d client_id=local-cli -d username=publisher -d password=<password>
```

The second one is a service that may ask for feature toggles:

```bash
curl -s http://localhost:8180/realms/staff/protocol/openid-connect/token \
  -d grant_type=client_credentials -d client_id=local-service -d client_secret=<secret>
```

A token works for 5 minutes. After a role is taken away, the old token keeps it
until then.

## Change the realms

The files in `realms/` are read only when a realm doesn't exist yet. After
changing one, start again from nothing. This deletes every local user and
setting:

```bash
docker compose down -v && docker compose up -d --wait
```

To connect a new service: add a client with its roles to
`staff-realm.json`, and give those roles to the people and services that call
it. If the apps call it too, add it to the audience of the clients in
`app-realm.json`.

## Before production

This setup is for development only. Production needs its own: `start` instead
of `start-dev`, HTTPS, a real host name, new passwords and secrets kept outside
the repository, no `local-cli` and `local-service`, no test users and the real
redirect addresses.
Registration in the `app` realm also needs e-mail verification. Signing in by
phone, Apple and Google is not set up yet.
