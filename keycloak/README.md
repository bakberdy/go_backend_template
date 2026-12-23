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
`app` nobody has one, so the clients there name `account-service` and
`feature-toggle-service` by themselves.

The test users `viewer`, `editor` and `publisher` (realm `staff`) and
`customer@example.com` (realm `app`) are in [`realms/`](realms), with their
password. The first three also need a code on the sign-in page: add the key
`LOCALKEYLOCALKEYLOCALKEYLOCALKEY` to an authenticator app once.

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

## Registration and password

App users do this on Keycloak's pages, which the app opens in the browser like
the sign-in.

- **At registration** the password is chosen after the link in the mail is
  opened. Before that nobody gets a token. The page for the password waits
  5 minutes. After that the person uses "Forgot Password?".
- **`kc_action=UPDATE_PASSWORD`** in the sign-in address opens the page for a
  new password. The person always signs in again first: `app-realm.json` sets
  `max_auth_age` to 0, the default is 5 minutes. After "Cancel" the app gets
  `kc_action_status=cancelled`.
- **After a new password** the app gets `kc_action_status=success` and a code,
  as after a sign-in. It must exchange the code for new tokens: if "Sign out
  from other devices" was ticked, its old ones no longer work.
- **In the same browser** the link of a registration or a forgotten password
  leads back to the app with a code, if the app still waits for it. If the
  person closed the app's page, or that page returned the error
  `temporarily_unavailable` first, the app starts the sign-in again without
  `prompt=create` and gets a code; no page appears.
- **On another device**, in another browser or after more than 30 minutes, that
  link can't lead back to the app. The person opens the app and signs in again.
- **"Sign out from other devices"** is not ticked by default. If ticked, it also
  signs the app out on other phones.

## What app users can't change

A stolen password must not be enough to take over an account. So app users
change nothing but the password on Keycloak's pages, and Keycloak
[mails](#mails) them about it. Everything else is switched off in
`app-realm.json`:

- **The other pages**, such as those for a new e-mail address, an authenticator
  app, a passkey or the name. If the app asks for one with `kc_action`, it gets
  `kc_action_status=error`.
- **The account pages and their API**: the client `account`. They answer 404.

Only staff change an e-mail address, in the admin console.

A Keycloak that already runs [doesn't read the files again](#change-the-realms).
To keep its users, do this in the admin console, in the realm `app`:

1. **Authentication → Required actions:** leave only Verify Email, Update
   Password, Verify Profile and Update User Locale enabled.
2. **Clients → account:** switch **Enabled** off.
3. **Clients → mobile-app → Client scopes → mobile-app-dedicated → Scope:**
   switch **Full scope allowed** off.
4. **Realm settings → Events → Event listeners:** add `email`, then **Save**.

## Second factor for staff

A stolen password must not open the admin panel. So people in the realm `staff`
sign in with their password and a passkey, or a code from an authenticator app.
The services refuse everybody else under `/admin`.

- **A new person** gets an account with a temporary password. At the first
  sign-in Keycloak asks for a new password and a passkey. For somebody who can't
  use passkeys, first replace **Webauthn Register** with **Configure OTP** in
  the **Required user actions** of the account.
- **Until the second factor is set up**, whoever has the password can set up
  their own. Hand the password over in person or by phone, and let the person
  sign in soon.
- **After the loss of a device**, make sure that the right person is asking.
  Then open the account: delete the passkey or the authenticator app under
  **Credentials** and set a new temporary password there, end all sessions under
  **Sessions**, and add **Webauthn Register** to the **Required user actions**.
  A session that goes on stays signed in on the lost device.
- **Only an administrator** can take a second factor away. Everything that a
  password alone would open is switched off: the account pages and their API
  (the client `account`), and `admin-cli`, which gives a token even to somebody
  who has a passkey. Leave "Forgot password" off too. With Keycloak's own flow
  for it a mailbox is enough to replace the second factor.
- **Passkeys belong to the host name** of Keycloak. If it changes, everybody
  needs a new one.

The admin panel has to:

- **Sign the person in again** with `prompt=login` when a service answers with
  the code `second_factor_required`. This also happens right after the first
  sign-in: the second factor is set up then, but not used yet.
- **Open `kc_action=webauthn-register`** if the same answer comes again. Then
  the person has no second factor and sets one up there.
- **Offer a second one as a reserve**, on another device. The same address adds
  a passkey, `kc_action=CONFIGURE_TOTP` an authenticator app. The person always
  signs in again first.

A Keycloak that already runs [doesn't read the files again](#change-the-realms).
To keep its users, do this in the admin console, in the realm `staff`. Update
the services only after that, or nobody gets in:

1. **Authentication → Flows → browser:** set **WebAuthn Authenticator** to
   Alternative. Then open the settings of three steps and enter the
   **Authenticator Reference**: `pwd` for Username Password Form, `pop` for
   WebAuthn Authenticator and `otp` for OTP Form. The **Authenticator Reference
   Max Age** is always 36000, which is how long a session can last. The alias
   can be anything.
2. **Authentication → Required actions:** leave only Verify Email, Configure
   OTP, Update Password, Webauthn Register, Verify Profile and Update User
   Locale enabled, and make Webauthn Register a default action. In the settings
   of Configure OTP, Update Password and Webauthn Register, set **Maximum Age of
   Authentication** to 0.
3. **Clients → admin-panel → Client scopes → admin-panel-dedicated:** add the
   mapper **Authentication Method Reference (AMR)**, under any name.
4. **Clients → account** and **Clients → admin-cli:** switch **Enabled** off.
5. **Users:** add Webauthn Register to the **Required user actions** of
   everybody who has no second factor.

## Mails

By default no mail leaves this computer: [Mailpit](https://mailpit.axllent.org)
catches them all. Read them at <http://localhost:8025>.

To use a real mail server, copy [`.env.example`](.env.example) to `.env` and
fill it in. Keycloak reads these values only when it creates the realm, so
[start again from nothing](#change-the-realms) after every change.

If a mail is missing, the page or `docker compose logs keycloak` says why. A
person gets at most one mail of the same kind every 30 seconds.

After every new password, also the first one at registration, Keycloak mails the
person that it was changed. The event listener `email` in `app-realm.json` does
that. The option `--spi-events-listener--email--include-events=UPDATE_PASSWORD`
in `docker-compose.yml` keeps it to this mail: without it, one also goes out
after every wrong password.

## Get a token by hand

The clients `local-cli` and `local-service` exist only for this. The first one
signs a person in, with `realms/app` instead of `realms/staff` an app user. It
needs no code, but tells the services that there was one:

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

Keep all 14 `requiredActions` in both files. Keycloak drops most of those that
aren't listed, `VERIFY_EMAIL` included. To switch one off, set `enabled` to
`false`.

## Connect a service

- **If people or other services call it,** add a client with its roles to
  `staff-realm.json`, and give them those roles.
- **If the apps call it,** add it to the audience of the clients in
  `app-realm.json`, as `account-service` is there.

A Keycloak that already runs [doesn't read the files again](#change-the-realms).
To keep its users, do the same in the admin console. The second one is in the
realm `app` under **Clients → mobile-app → Client scopes →
mobile-app-dedicated**: choose **Add mapper → By configuration → Audience**,
enter any name and the service as **Included Custom Audience**, then **Save**.
Tokens name the service from the next renewal on.

## Before production

This setup is for development only. Production needs its own: `start` instead of
`start-dev`, HTTPS, a real host name, new passwords and secrets kept outside the
repository, no `local-cli` and `local-service`, no test users and the real
redirect addresses. `local-cli` matters most: with it, a password alone opens
`/admin`.

Refresh tokens must [work only once](#refresh-tokens) there too, in both realms.
The realm `app` must be [closed](#what-app-users-cant-change) in the same way,
and the realm `staff` must ask for a [second factor](#second-factor-for-staff).

The administrators in the realm `master` need one too, because they can take it
away from everybody else. Give each of them an authenticator app (**Configure
OTP**): `admin-cli` then asks for the code as well. It never asks for a passkey,
so whoever uses one there must first switch off **Direct access grants** of that
client.

For the mails it needs a real mail server, a sender domain with SPF and DKIM,
the same [start option](#mails) and the product's name as `displayName` of the
realm `app`, because the mails show it (now "App users").

Signing in by phone, Apple and Google is not set up yet.
