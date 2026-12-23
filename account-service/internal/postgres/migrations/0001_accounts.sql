CREATE TABLE accounts (
    user_id      text PRIMARY KEY, -- the ID in Keycloak
    display_name text NOT NULL
);
