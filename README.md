# Go backend template

Independent backend services for new products. Each folder is a complete
service with its own Go module, database, configuration and documentation. A
service never imports another one or reads its database: they talk only over
HTTP, through `/internal/...` addresses.

| Service | Job | State |
| --- | --- | --- |
| [`account-service`](account-service/README.md) | What belongs to the account of an app user, such as the name | In progress: the display name works |
| [`user-group-service`](user-group-service/README.md) | Named groups of user IDs, for feature toggles, pushes and others | Built |
| [`feature-toggle-service`](feature-toggle-service/README.md) | Features switched on and off by rules, without an app release | Built |
| [`keycloak`](keycloak/README.md) | Sign-in of people, services and app users | Development setup |

Every service has the same structure. [`AGENTS.md`](AGENTS.md) describes it,
together with the steps to add a new one. Keycloak is the only exception: it is
a finished product, so its folder holds only settings.

A service can also run without Keycloak (`AUTH_MODE=none`), but only in
development.
