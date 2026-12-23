# Design

## Rules

**Groups.** The key is `snake_case` and never changes, because other services
store it. A group is archived, not deleted; its key stays taken. For other
services an archived group doesn't exist.

**Member file.** UTF-8 text, one user ID per line, at most 50 MB and 1,000,000
IDs. Empty lines, spaces around an ID and repeated IDs are fine. An ID is any
text up to 128 characters without spaces. One wrong line refuses the whole
file; the answer lists the first 100 wrong lines.

**Import.** An upload changes nothing. It answers with a preview: how many
members would be added, removed and kept. Confirming applies it completely or
not at all.

- `add` adds the IDs, `remove` removes them, `replace` makes the group equal to
  the file.
- If the members changed after the preview, confirming fails with `409` and the
  file must be uploaded again.
- An import that nobody confirms in 24 hours is deleted.

**Download.** The file has the format of an upload, so it can be edited and
uploaded back. The history records who downloaded it.

**Uses.** Another service tells which of its items use which groups, for example
which feature toggle has a rule with the group. A group in use can't be
archived, because a rule such as "blocked users: off" would silently stop
working. The answer lists what uses the group.

- Adding the uses of an item removes none. If one of the groups is unknown or
  archived, nothing is added.
- The complete list of a service replaces everything it used before. Here
  unknown and archived groups are left out and named in the answer, so that one
  of them doesn't leave all others unprotected.
- The token says which service it is (`azp`), never the request.
- This service calls no other one. A service that is switched off for good
  sends an empty list first, or its groups can never be archived.
- Adding a use and archiving lock the same row of `groups`, so neither can miss
  the other. Adding a use doesn't wait for a running import.

## Roles

| Role | May |
| --- | --- |
| `viewer` | See groups, imports and history |
| `editor` | Also download members; make changes in development only |
| `publisher` | Also make changes in production |
| `group-reader` | Use the internal API. For services |

`AUTH_MODE=none` gives every request all roles and a second factor.

## Large files

An upload is checked line by line into a temporary file and then copied to
PostgreSQL, so memory use doesn't depend on its size. The container needs a
writable `/tmp`.

## Sign-in

The service checks each access token by itself: signature, issuer, audience
(`user-group-service`), expiry and type. It reads the roles from
`resource_access.user-group-service.roles`.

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

## Not built yet

Metrics, groups based on rules, undoing an import, and calls from a browser page
of another address (CORS), which the admin panel will need.
