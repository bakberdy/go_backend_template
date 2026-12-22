CREATE TABLE categories (
    key         text PRIMARY KEY,
    name        text    NOT NULL,
    description text    NOT NULL,
    sort_order  integer NOT NULL
);

CREATE TABLE toggles (
    name           text PRIMARY KEY,
    category_key   text    NOT NULL REFERENCES categories (key),
    description    text    NOT NULL,
    type           text    NOT NULL CHECK (type IN ('bool', 'int', 'string')),
    allowed_values text[],
    min            bigint,
    max            bigint,
    "default"      jsonb   NOT NULL,
    rules          jsonb   NOT NULL,
    owner          text    NOT NULL,
    remove_after   date,
    archived       boolean NOT NULL,
    -- The global revision of the last change of this toggle.
    revision       bigint  NOT NULL
);

CREATE INDEX toggles_by_category ON toggles (category_key);

-- Every change of any toggle. Nothing is ever deleted here.
CREATE TABLE toggle_history (
    revision        bigint PRIMARY KEY,
    toggle_name     text        NOT NULL REFERENCES toggles (name),
    before          jsonb,
    after           jsonb       NOT NULL,
    changed_by_id   text        NOT NULL,
    changed_by_name text        NOT NULL,
    changed_at      timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX toggle_history_by_toggle ON toggle_history (toggle_name, revision DESC);

-- A single row. Whoever changes a toggle locks it first, so changes happen one
-- after another and the numbers have no gaps.
CREATE TABLE global_revision (
    only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    revision bigint NOT NULL
);

INSERT INTO global_revision (revision) VALUES (0);
