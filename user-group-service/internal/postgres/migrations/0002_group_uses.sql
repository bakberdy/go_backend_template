-- What other services use a group for. A group with a use can't be archived.
CREATE TABLE group_uses (
    service   text        NOT NULL,
    item      text        NOT NULL,
    group_key text        NOT NULL REFERENCES groups (key),
    added_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (service, item, group_key)
);

CREATE INDEX group_uses_by_group ON group_uses (group_key, service, item);
