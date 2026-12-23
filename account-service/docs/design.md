# Design

The service is built in steps. The first sections describe what works today.
[The plan](#the-plan) is approved but not built yet; each step moves its part
up.

## What is kept where

[Keycloak](../../keycloak/README.md) signs the users in and keeps their
password, e-mail address and sessions. This service has no copy of them. It
keeps what Keycloak doesn't know, under the ID that the user has there.

## Rules

**Display name.** The name that the app shows.

- It has 2 to 40 characters. They are counted as in the app: as Unicode code
  points, without the spaces around the name, which are dropped.
- Hidden characters are refused, such as a line break or one that turns the
  direction of the text around. The two that join others are fine: some emojis
  and Persian names need them.
- Until the user saves a name, it is the one from the registration. That one
  comes with every token and isn't stored here. If it is missing or breaks the
  rules, the display name is empty.
- The user name never takes its place, because for an app user it is the e-mail
  address.
- Only the user sees the name. Before anybody else does, the service needs a
  list of names that nobody may take, such as "Support".

## Who may call

Only app users. They have no roles, and each of them reaches only their own
data: the ID comes from the token, and no request names a user.

With `AUTH_MODE=none` the user is the one in the header `X-Debug-User-Id`, or
`local-developer`.

## Sign-in

The service checks each access token by itself: signature, issuer, audience
(`account-service`), expiry and type. Only tokens of the realm `app` count.

- A token can be tied to a key that never leaves a device (DPoP,
  [RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)). Keycloak ties it when the
  app signs its request for the token with that key. The service then wants a
  signature with every request, so a copied token alone opens nothing. Such a
  token is refused as `Bearer`, and a plain one as `DPoP`.
- The signature names the method, the address without its query, the token and
  the time. The address must be `PUBLIC_URL` and the path, letter for letter.
  The time may be at most a minute old, or 15 seconds ahead if a clock is wrong.
- The service keeps no list of used signatures, which would cost a query for
  every request. Whoever copies a whole request can therefore send it again for
  a minute, with another query or body too. Only TLS prevents the copy.
- It downloads Keycloak's public keys at the first request and keeps them. While
  Keycloak is down, tokens signed with known keys still work; if the keys can't
  be loaded, the answer is `503`, not `401`.
- A token with an unknown key makes it download the keys again, but at most once
  a second, so that wrong tokens can't overload Keycloak.
- After a user signs out or is deleted in Keycloak, the tokens already given
  still work, for at most 5 minutes.
- Another way to sign in is another `Authenticator` in `internal/auth`, chosen
  in `internal/app/app.go`.

## The plan

A stolen password alone must never be enough to take over an account. So
whatever could do that also needs a device that the user trusts. Before a
sensitive action, the other services ask this one about that device.

```mermaid
flowchart LR
    app["App with a key of its device"]
    others["Other services"]
    service["account-service"]
    database[("Its database")]
    mail["Mail server"]
    groups["user-group-service"]
    proxy["Proxy: lets only three requests through"]
    keycloak["Keycloak, realm app"]

    app -- "signs in" --> keycloak
    app -- "token and signature" --> service
    others -- "is this session trusted?" --> service
    service --- database
    service -- "mails" --> mail
    service -- "read groups, erase a user" --> groups
    service -- "list sessions, end one, delete a user" --> proxy
    proxy --> keycloak
```

| Word | Means |
| --- | --- |
| Signed in | The token is tied to the key of a device, and that key signed this request |
| Trusted | Signed in, and also: the key is approved and linked to this session, Keycloak still lists the session, the signature wasn't used before, and no recovery is running |
| Fresh | The password was entered at most 5 minutes ago |

User, session and time of the sign-in come only from the token. If Keycloak
doesn't answer, whatever needs a trusted device gets `503`. App users never get
an authenticator app or a passkey; those are for staff.

### Addresses

| Address | Needs | Step |
| --- | --- | --- |
| `GET`, `PUT`, `DELETE /profile/photo` | signed in | 6 |
| `GET /preferences`, `PUT /preferences/language`, `PUT /preferences/notifications/{kind}` | signed in | 7 |
| `GET /legal-documents`, `GET /legal-documents/{code}` | nothing: people read these texts before they register | 8 |
| `GET /consents`, `PUT /consents/{code}` | signed in | 8 |
| `GET /sessions` | signed in; without trust it shows only the own one | 9 |
| `DELETE /sessions/{sid}` | the own one: signed in; from step 11 on also others: trusted | 9 |
| `GET /devices` | signed in; without trust it shows only the own one | 11 |
| `PUT /devices/current` | signed in; links the key to the session | 11 |
| `GET /internal/users/{id}/sessions/{sid}/trust` | role `trust-reader`, for services | 11 |
| `POST /devices/{id}/approve`, `DELETE /devices/{id}` | trusted and fresh | 12 |
| `POST /recovery/code` | fresh | 13 |
| `POST /recovery` | fresh, and the code from the mail | 13 |
| `GET /recovery` | signed in | 13 |
| `DELETE /recovery` | trusted and fresh, although a recovery is running | 13 |
| `POST /account/deletion` | trusted and fresh | 15 |
| `GET /account/deletion` | signed in | 15 |
| `POST /data-exports`, `GET /data-exports/{id}/file` | trusted and fresh | 17 |
| `GET /data-exports/{id}` | signed in | 17 |

This service gets no addresses under `/admin`. `user-group-service` gets
`DELETE /internal/users/{id}` with a role of its own.

### Tables

| Table | Holds |
| --- | --- |
| `accounts` | Also the language, and whether the account ever had a trusted device |
| `photos` | The photo |
| `notification_choices` | The choices that differ from the default |
| `legal_documents` | The texts by code, version and language |
| `consents` | Who accepted or withdrew which version, and when. Rows are only added |
| `consent_proofs` | The same after the deletion of an account, with the date when the proof goes too |
| `devices` | Thumbprint of the key, name, pending or trusted, session |
| `used_signatures` | `jti` and key of the signatures that were used for a trusted request, for a minute |
| `ended_sessions` | Sessions that are refused, and whether Keycloak has ended them |
| `recoveries` | New device, hash of the code, end of the wait |
| `mails` | Mails that aren't sent yet. The address comes from the token and goes with the mail |
| `data_exports` | State, file, end |
| `deletions` | Finished steps, last day |

### Planned rules

**Photo.** JPEG or PNG, up to 5 MB. The size in pixels is checked before the
picture is opened. It is saved again with 512 pixels a side at most, which also
drops the place where it was taken. Only its owner can load it.

**Preferences.** The language is `ru`, `kk`, `en` or none, which means that of
the device. Notifications of the kinds `system` and `security` are always on;
`account` and `general` are on until the user switches them off.

**Terms and age.** The app is for adults only. It asks for both before the
registration and sends the answer after the first sign-in. Until then the
service refuses profile, photo and preferences with the code `terms_required`.
It stores no date of birth.

**Consents.** Optional ones are off until the user gives them, and can be
withdrawn at any time. A new version of a text asks again. The texts come with a
release, as a migration.

**Devices.** The ID of a device is the thumbprint of its key. The key stays on
it after a log-out, so the device is known at the next sign-in.

**Used signatures.** The service remembers `jti` and key, not the text of the
signature, because that can be rewritten into a second valid one. A `jti` that
is too long is refused.

**Mails** never have a text that the user typed. Otherwise anybody could write
to strangers in our name.

**Limits.** Every user has a limit on how often they can ask for mails, codes,
exports and photos.

**Token.** Later steps also read the session (`sid`), the time of the sign-in
(`auth_time`), the e-mail address and the thumbprint of the key.
`auth/keycloak.go` is the same in all services, so all of them get a new field
at once.

**Law.** Consents, export and deletion are there for the laws of the EU and of
Kazakhstan. Without them the service must not have real users, and a lawyer
checks the texts and periods first. How long the proof of consents is kept is a
required setting without a default.

### Flows

**Every sign-in.** The app links its key to the new session. The first device of
an account is trusted at once, but only after a fresh sign-in and if the account
never had a trusted one; the row in `accounts` is locked, so two devices can't
both be the first. A known device stays trusted. Any other one is pending: it
can do everything that needs no trust, and the user gets a mail.

**New device**

1. It shows a code to scan, which is its ID and valid for 10 minutes.
2. On a trusted device the user signs in again, scans the code and confirms.

**Lost device**

1. On another trusted device the user signs in again and removes the lost one.
2. The service refuses its key and session at once and then ends the session in
   Keycloak.

**All devices lost**, or the app was installed again on the only one and the key
is gone

1. On the new device the user signs in again and enters a code from a mail. It
   has 8 digits, is valid for 10 minutes and allows 5 tries.
2. A wait of 7 days begins. The user gets a mail, the trusted devices show a
   warning, and nothing that needs trust works.
3. The owner can cancel it on a trusted device after signing in again.
4. After the wait the next fresh sign-in makes the new device trusted and
   removes all others.

**End of a session.** The service refuses the session first and then ends it in
Keycloak. If Keycloak doesn't answer, the app gets `503`, the session stays
refused, and a job tries again.

**Question of another service.** It checks the signature of the device itself
and asks here whether the session is trusted. Without an answer it refuses the
sensitive action.

**Deletion**

1. The service refuses the user at once and sends a mail.
2. It deletes the user in Keycloak and erases them in `user-group-service`.
3. It puts the proof of consents aside and deletes its own data.

A job repeats what failed. There is no undo, and after 14 days at most
everything is gone, so backups must not be kept longer either. On the last day
`user-group-service` erases the user once more, because an import can bring the
ID back.

**Unused accounts.** Keycloak deletes registrations that nobody finishes in 7
days, and accounts without a sign-in for 24 months, with a mail 30 days before.
Once a week this service asks for the sessions of every account and erases those
that Keycloak no longer knows.

**Export.** A JSON file with the data of this service, name, e-mail address and
groups. It is kept for 7 days.

### Keycloak

- **The Admin API** is used only to list the sessions of a user, to end one and
  to delete a user. The client `account-service` in the realm `app` needs the
  role `manage-users` and the scope `kc-admin-api` for that.
- **Its secret** could take over every account. So it comes only from the
  environment, is never logged and is replaced from time to time. A proxy lets
  only the three requests and the one for the token through. Everything else
  raises an alarm, and `/admin` is closed to the internet.
- **A second client** in the realm `staff`, with another secret, calls
  `user-group-service`.
- **The app has offline sessions.** Keycloak lists them under
  `/users/{id}/offline-sessions/{client}`, so `mobile-app` needs a fixed `id` in
  the realm file, and ends one only with `?isOffline=true`.
- **Everybody signs in at least once a year:**
  `offlineSessionMaxLifespanEnabled` with 31536000 seconds. A renewed token is
  no sign-in, so without this rule Keycloak would also delete people who use the
  app every day.
- **Two workflows** delete accounts. For unfinished registrations: from
  `user-created` until `user-authenticated`, `delete-user` after 7 days. For
  unused accounts: again from every `user-authenticated`, `notify-user` after 23
  months and `delete-user` 30 days later. Realm files don't hold them, so a
  script creates them.
- **Only staff** change a wrong e-mail address, and only if the person writes
  from the old one.

### The app

- It asks Keycloak for its tokens itself, because its library for the sign-in
  can't send a signature, and also checks the `nonce` itself.
- It signs out at Keycloak's address `/revoke`. The usual one for a log-out
  refuses tokens that are tied to a key.
- It corrects its clock with the header `Date` of our answers. Keycloak refuses
  a signature that is half a minute off.
- It takes the display name from `GET /profile`. Today it shows the name in
  Keycloak, which a user can't change.
- It turns HEIC photos into JPEG, and sends its token also to load a photo or an
  export. No secret is in an address.
- It scans codes with `flutter_zxing`, which also works without Google services.

### Known limits

- Somebody who controls the mailbox can set a new password and becomes trusted
  after 7 days, unless the owner cancels.
- A thief with an unlocked trusted device and its open mailbox can act as the
  owner.
- The service can't check yet that a key is in secure hardware.
- Push tokens and the list of notifications need another service.
- Not tried on real phones yet: how long signing takes, and whether the key
  survives when the app is installed again on an iPhone.

### Steps

Each step is one pull request.

| Step | What | State |
| --- | --- | --- |
| 1 | Close the realm `app` | Done |
| 2 | App: remove the page for a new e-mail address | Done |
| 3 | Second factor for staff | Done |
| 4 | Both other services accept tokens tied to a device | Done |
| 5 | This service with the display name | Done |
| 6 | Photo | |
| 7 | Preferences | |
| 8 | Legal documents, consents, terms and age | |
| 9 | Client in Keycloak, proxy, sessions | |
| 10 | Mails | |
| 11 | Keys of devices, first trusted device, question about trust | |
| 12 | Approve and remove devices | |
| 13 | All devices lost | |
| 14 | `user-group-service`: erase a user | |
| 15 | Deletion | |
| 16 | Unused accounts | |
| 17 | Export | |
| 18 | App: profile and preferences | |
| 19 | App: terms, consents and sessions | |
| 20 | App: key of the device, signed requests | |
| 21 | App: approve and remove devices, all devices lost | |
| 22 | App: deletion and export | |
| 23 | Keycloak refuses app sign-ins without a key. Until then all services also accept plain tokens | |
