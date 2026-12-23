# Design

## Rules

**Toggle.** The name is `snake_case`. Name and type never change, because apps
have them in their code. A toggle is archived, not deleted; its name stays
taken. For apps and other services an archived toggle doesn't exist.

**Value.** The first rule that fits a request gives the value, otherwise the
default does. The default should be the safe value that keeps the feature off;
the service can't check that. All conditions of a rule must fit:

| Condition | Fits when |
| --- | --- |
| `groups` | The user is in at least one of the groups. Never without a signed-in user |
| `platforms` | The platform is in the list: `ios`, `android_gms` or `android_no_gms` |
| `min_app_version` | The app has this version or a newer one. `1.10.0` is newer than `1.9.0` |
| `starts_at`, `ends_at` | The time is at or after `starts_at`, and before `ends_at` |

A condition that isn't set isn't checked. An empty one is refused, because it
could make a rule fit everyone by mistake. So is an unknown one.

**Types.** `bool`, `int` and `string`. A `string` can have a list of allowed
values and an `int` a smallest and a largest one. An `int` stops at
9007199254740991 both ways, the largest whole number that JavaScript holds
exactly. One wrong value refuses the whole save.

**Warnings.** A rule that can never match any more is saved, but the answer
warns: it has ended, or the rules above take every request that it fits.

**Categories.** They keep order in the admin panel; apps never see them. A
category with toggles, archived ones included, can't be deleted.

**History.** Every change raises one revision that all toggles share, and is
kept forever with its author and the toggle before and after it. A change names
the revision that the author has seen; if the toggle changed after that, the
answer is `409`. Restoring an old state is a new change.

A change in production needs no second person.

## Groups

`user-group-service` owns the groups. This service never copies them.

**Who is in a group.** The service asks for the groups of a user when they are
needed: somebody is signed in, an active toggle has a rule with a group, and the
last answer for this user is older than 10 seconds. One question serves all
toggles.

- An app request waits at most 50 ms. After that the last known groups of the
  user count, or none. A late answer counts for the next request.
- At most 100,000 users are remembered, which takes about 25 MB. Those who
  haven't asked for the longest time are forgotten first.
- A preview never guesses: without an answer it fails with `503`.

**A group in use can't be archived.** Otherwise a rule such as "blocked users:
off" would silently switch the feature on for them. A change registers the new
groups first, then saves the toggle, then releases the groups that it no longer
uses. If a message is lost, a group can stay protected without need for a while,
but never unprotected while in use.

- A change is refused if a new group doesn't exist or is archived, or if
  `user-group-service` can't be reached. A change without a new group doesn't
  ask it, so a feature can always be switched off.
- At the start and every hour the service sends the complete list, which repairs
  lost messages.
- Changes and complete lists lock the row of the global revision, so a list
  never erases what a change has just registered.

## Toggles in memory

Every instance keeps all active toggles in memory, so an app request makes no
database query. Every 2 seconds it reads the global revision and loads the
toggles again if it has changed. A change is therefore everywhere within 10
seconds, even if one attempt hangs.

While the database is down, a running instance answers the apps and other
services, and refuses everything under `/admin`. That is why `/readyz` needs the
database only until the toggles were loaded once.

## Roles

| Role | May |
| --- | --- |
| `viewer` | See toggles, categories and history; run a preview |
| `editor` | Also make changes in development only |
| `publisher` | Also make changes in production |
| `toggle-reader` | Use the internal API. For services |

The apps need no role. `AUTH_MODE=none` gives every request all roles and a
second factor.

## Sign-in

The service checks each access token by itself: signature, issuer, audience
(`feature-toggle-service`), expiry and type. It reads the roles from
`resource_access.feature-toggle-service.roles`.

- `/admin` and `/internal` accept only tokens of the realm `staff`,
  `/feature-toggles` only tokens of the realm `app`. All others get `401`.
- `/feature-toggles` also works without a token. A wrong or expired one is
  refused: a user whose sign-in has ended must not silently get the values of
  nobody.
- Under `/admin` a password alone is not enough. The claim `amr` must say that
  the person also used a passkey (`pop`) or an authenticator app (`otp`).
  Otherwise the answer is `403` with the code `second_factor_required`, and the
  person signs in again. Services have no second factor, so none gets in there.
  [Keycloak](../../keycloak/README.md#second-factor-for-staff) sets it up.
- A token can be tied to a key that never leaves a device (DPoP,
  [RFC 9449](https://www.rfc-editor.org/rfc/rfc9449)). Keycloak ties it when the
  app signs its request for the token with that key. The service then wants a
  signature with every request, so a copied token alone opens nothing. Such a
  token is refused as `Bearer`, and a plain one as `DPoP`.
- The signature names the method, the address without its query, the token and
  the time. The address must be `PUBLIC_URL` and the path, letter for letter. The
  time may be at most a minute old, or 15 seconds ahead if a clock is wrong.
- The service keeps no list of used signatures, which would cost a query for
  every request. Whoever copies a whole request can therefore send it again for a
  minute, with another query or body too. Only TLS prevents the copy.
- It downloads Keycloak's public keys at the first request and keeps them.
  While Keycloak is down, tokens signed with known keys still work; if the keys
  can't be loaded, the answer is `503`, not `401`.
- A token with an unknown key makes it download the keys again, but at most once
  a second, so that wrong tokens can't overload Keycloak.
- A role that is taken away stays in the tokens already given, for at most 5
  minutes.
- Another way to sign in is another `Authenticator` in `internal/auth`, chosen
  in `internal/app/app.go`.

For `user-group-service` this service has a token of its own. It is renewed when
two thirds of its life are over, so no request waits for Keycloak.
`golang.org/x/oauth2` gets it: the library for sign-in tokens brings it along
anyway.

## Not built yet

Metrics (requests, errors, response times and failed group lookups), and calls
from a browser page of another address (CORS), which the admin panel will need.
