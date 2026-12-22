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

## Refresh tokens

In both realms a refresh token works only once: each renewal gives a new one. If
a used one comes again, Keycloak refuses it and ends the session of that client,
so its newest token stops working too. A stolen copy is therefore worth nothing
once both it and the real one were used. The settings are `revokeRefreshToken`
and `refreshTokenMaxReuse` in the files in [`realms/`](realms).

Every client, the app as well as the admin panel:

- **Renews one at a time**, across browser tabs too. Two renewals with the same
  token end the session.
- **Saves the new refresh token first**, before it uses the new access token.
- **Signs the person in again** when a renewal is refused. This also happens on
  a phone that missed the answer to its last renewal, because the token it still
  has was already used.

A Keycloak that already runs [doesn't read the files again](#change-the-realms).
To keep its users, switch this on in the admin console, in both realms: **Realm
settings → Tokens → Refresh tokens → Revoke Refresh Token**, leave **Refresh
Token Max Reuse** at 0, then **Save**. This signs nobody out.

## Registration, password and e-mail address

App users do this on Keycloak's pages, which the app opens in the browser like
the sign-in.

- **At registration** the password is chosen after the link in the mail is
  opened. Before that nobody gets a token. The page for the password waits
  5 minutes. After that the person uses "Forgot Password?".
- **`kc_action=UPDATE_PASSWORD` and `kc_action=UPDATE_EMAIL`** in the sign-in
  address open the pages for a new password and a new e-mail address. The person
  always signs in again first: `app-realm.json` sets `max_auth_age` to 0 for
  both, the default is 5 minutes. After "Cancel" the app gets
  `kc_action_status=cancelled`.
- **After a new password** the app gets `kc_action_status=success` and a code,
  as after a sign-in. It must exchange the code for new tokens: if "Sign out
  from other devices" was ticked, its old ones no longer work.
- **After an e-mail change** the person returns to the app by themselves. The
  new address counts once the link in the new mailbox is opened. Until then the
  old one stays valid, but a new sign-in stops at the page "Update email".
  Entering the old address there cancels the change. The link works for 1 hour;
  after that, the same page sends a new one.
- **In the same browser** the link of a registration or a forgotten password
  leads back to the app with a code, if the app still waits for it. If the
  person closed the app's page, or that page returned the error
  `temporarily_unavailable` first, the app starts the sign-in again without
  `prompt=create` and gets a code; no page appears.
- **On another device**, in another browser or after more than 30 minutes, that
  link can't lead back to the app. The person opens the app and signs in again.
- **"Sign out from other devices"** is not ticked by default. If ticked, it also
  signs the app out on other phones, and after an e-mail change on this one too.

## Mails

By default no mail leaves this computer: [Mailpit](https://mailpit.axllent.org)
catches them all. Read them at <http://localhost:8025>.

To use a real mail server, copy [`.env.example`](.env.example) to `.env` and
fill it in. Keycloak reads these values only when it creates the realm, so
[start again from nothing](#change-the-realms) after every change.

If a mail is missing, the page or `docker compose logs keycloak` says why. A
person gets at most one mail of the same kind every 30 seconds.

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

Keep all 14 `requiredActions` in `app-realm.json`. Keycloak drops most of those
that aren't listed, `VERIFY_EMAIL` included.

To connect a new service: add a client with its roles to
`staff-realm.json`, and give those roles to the people and services that call
it. If the apps call it too, add it to the audience of the clients in
`app-realm.json`.

## Before production

This setup is for development only. Production needs its own: `start` instead
of `start-dev`, HTTPS, a real host name, new passwords and secrets kept outside
the repository, no `local-cli` and `local-service`, no test users and the real
redirect addresses.

Refresh tokens must [work only once](#refresh-tokens) there too, in both realms.

For the mails it needs a real mail server, a sender domain with SPF and DKIM,
and the product's name as `displayName` of the realm `app`, because the mails
show it (now "App users").

Signing in by phone, Apple and Google is not set up yet.
