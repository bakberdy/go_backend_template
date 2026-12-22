CREATE TABLE groups (
    key          text PRIMARY KEY,
    name         text        NOT NULL,
    description  text        NOT NULL DEFAULT '',
    archived     boolean     NOT NULL DEFAULT false,
    member_count integer     NOT NULL DEFAULT 0,
    revision     bigint      NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- The "C" collation keeps the order of IDs the same on every server, which the
-- page cursor relies on.
CREATE TABLE group_members (
    group_key text COLLATE "C" NOT NULL REFERENCES groups (key),
    user_id   text COLLATE "C" NOT NULL,
    added_at  timestamptz      NOT NULL DEFAULT now(),
    PRIMARY KEY (group_key, user_id)
);

CREATE INDEX group_members_by_user ON group_members (user_id, group_key);

CREATE TABLE imports (
    id                uuid PRIMARY KEY     DEFAULT gen_random_uuid(),
    group_key         text        NOT NULL REFERENCES groups (key),
    mode              text        NOT NULL CHECK (mode IN ('add', 'remove', 'replace')),
    status            text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed')),
    based_on_revision bigint      NOT NULL,
    file_ids          integer     NOT NULL,
    added             integer     NOT NULL,
    removed           integer     NOT NULL,
    unchanged         integer     NOT NULL,
    created_by_id     text        NOT NULL,
    created_by_name   text        NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    confirmed_at      timestamptz
);

CREATE INDEX imports_by_group ON imports (group_key, created_at DESC);

-- The IDs of a pending import. They are deleted when it is confirmed.
CREATE TABLE import_rows (
    import_id uuid             NOT NULL REFERENCES imports (id) ON DELETE CASCADE,
    user_id   text COLLATE "C" NOT NULL,
    PRIMARY KEY (import_id, user_id)
);

CREATE TABLE group_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_key  text        NOT NULL REFERENCES groups (key),
    action     text        NOT NULL,
    actor_id   text        NOT NULL,
    actor_name text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX group_events_by_group ON group_events (group_key, id DESC);
