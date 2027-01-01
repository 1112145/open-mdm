-- AI assistants such as Claude, ChatGPT and Gemini work for a person, with the
-- rights of that person. None may connect until an administrator allows it.
CREATE TABLE assistant_settings (
    only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    allowed  text[] NOT NULL DEFAULT '{}',
    -- they may also change things, not only read
    write    boolean NOT NULL DEFAULT false
);
INSERT INTO assistant_settings DEFAULT VALUES;

-- Other apps that an administrator has added, each with an id and a secret.
CREATE TABLE apps (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         text NOT NULL,
    redirect_uri text NOT NULL,
    secret_hash  bytea NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- What a person has allowed one assistant or app. Deleting the row takes all of
-- it back.
CREATE TABLE connections (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    assistant    text,
    app_id       bigint REFERENCES apps (id) ON DELETE CASCADE,
    write        boolean NOT NULL,
    -- sent with the request for permission, checked when tokens are collected
    client_id    text NOT NULL,
    redirect_uri text NOT NULL,
    challenge    text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- when it last received tokens, about every hour while it is in use
    used_at      timestamptz NOT NULL DEFAULT now(),
    CHECK ((assistant IS NULL) <> (app_id IS NULL))
);
CREATE INDEX connections_user_idx ON connections (user_id);
CREATE INDEX connections_app_idx ON connections (app_id);

CREATE TABLE connection_tokens (
    token_hash    bytea PRIMARY KEY,
    connection_id bigint NOT NULL REFERENCES connections (id) ON DELETE CASCADE,
    kind          text NOT NULL CHECK (kind IN ('code', 'access', 'refresh')),
    expires_at    timestamptz NOT NULL,
    -- Codes and most refresh tokens work once. A used one stays for some days,
    -- because someone who brings it again may have stolen it.
    used_at       timestamptz
);
CREATE INDEX connection_tokens_connection_idx ON connection_tokens (connection_id);
CREATE INDEX connection_tokens_expiry_idx ON connection_tokens (expires_at);
