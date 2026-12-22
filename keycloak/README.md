# Keycloak

Signs people and services in. It is independent: it has its own database and
knows nothing about the code of the services. A service only downloads its
public keys and checks tokens by itself.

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

Roles belong to the service that checks them. The roles of
`user-group-service` are described in its
[design](../user-group-service/docs/design.md#roles).

The test users `viewer`, `editor` and `publisher` (realm `staff`) and
`customer@example.com` (realm `app`) are in [`realms/`](realms), with their
password.

## Get a token by hand

The client `local-cli` exists only for this.

```bash
curl -s http://localhost:8180/realms/staff/protocol/openid-connect/token \
  -d grant_type=password -d client_id=local-cli -d username=publisher -d password=<password>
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
it.

## Before production

This setup is for development only. Production needs its own: `start` instead
of `start-dev`, HTTPS, a real host name, new passwords and secrets kept outside
the repository, no `local-cli`, no test users and the real redirect addresses.
Registration in the `app` realm also needs e-mail verification. Signing in by
phone, Apple and Google is not set up yet.
