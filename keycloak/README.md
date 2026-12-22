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
