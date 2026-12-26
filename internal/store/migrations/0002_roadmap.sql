-- Source records keep the raw values, the clean values used for matching, and
-- the reason any value was refused.
ALTER TABLE source_records
    ADD COLUMN clean  jsonb NOT NULL DEFAULT '{}',
    ADD COLUMN issues jsonb NOT NULL DEFAULT '{}',
    ADD COLUMN keys   bigint[] NOT NULL DEFAULT '{}';
CREATE INDEX source_issues_idx ON source_records (entity_type, id) WHERE issues <> '{}';

-- Keys are 64-bit hashes of domain, attribute and value. A collision only costs
-- an extra comparison.
DROP TABLE match_keys;
CREATE TABLE match_keys (
    key              bigint NOT NULL,
    source_record_id bigint NOT NULL,
    PRIMARY KEY (key, source_record_id)
);

ALTER TABLE golden_records ADD COLUMN retired_at timestamptz;
DROP INDEX golden_live_idx;
CREATE INDEX golden_live_idx ON golden_records (entity_type, id) WHERE merged_into IS NULL AND retired_at IS NULL;

ALTER TABLE golden_history
    ADD COLUMN provenance jsonb NOT NULL DEFAULT '{}',
    ADD COLUMN actor      text NOT NULL DEFAULT 'system';

ALTER TABLE match_reviews ADD COLUMN decided_by text;

-- Values entered by a person. They win over every source until removed.
CREATE TABLE golden_overrides (
    golden_id  uuid NOT NULL REFERENCES golden_records (id),
    attribute  text NOT NULL,
    value      text NOT NULL,
    actor      text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (golden_id, attribute)
);

CREATE TABLE audit_log (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at          timestamptz NOT NULL DEFAULT now(),
    actor       text NOT NULL,
    action      text NOT NULL,
    entity_type text,
    golden_id   uuid,
    -- never holds attribute values, so that erasing a person is complete
    details     jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX audit_golden_idx ON audit_log (golden_id) WHERE golden_id IS NOT NULL;
CREATE INDEX audit_split_idx ON audit_log (((details->>'source_record')::bigint)) WHERE action = 'split';

-- Domain models. Files seed version 1; later versions come from the web app.
CREATE TABLE models (
    entity_type text NOT NULL,
    version     integer NOT NULL,
    definition  jsonb NOT NULL,
    actor       text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (entity_type, version)
);

-- The change feed. Rows are written with the change itself; position is given
-- afterwards by one writer at a time, so readers never miss a late commit.
CREATE TABLE changes (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    position    bigint UNIQUE,
    entity_type text NOT NULL,
    golden_id   uuid NOT NULL,
    version     integer NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('created', 'updated', 'merged', 'deleted')),
    merged_into uuid,
    at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX changes_unplaced_idx ON changes (id) WHERE position IS NULL;
CREATE SEQUENCE change_position;

CREATE TABLE webhooks (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    url             text NOT NULL,
    secret          text NOT NULL,
    position        bigint NOT NULL,
    active          boolean NOT NULL DEFAULT true,
    failures        integer NOT NULL DEFAULT 0,
    last_error      text NOT NULL DEFAULT '',
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    created_by      text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE jobs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type text NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('load', 'rematch')),
    status      text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'failed')),
    name        text NOT NULL DEFAULT '',
    actor       text NOT NULL,
    total       bigint NOT NULL DEFAULT 0,
    done        bigint NOT NULL DEFAULT 0,
    bad         bigint NOT NULL DEFAULT 0,
    cursor      bigint NOT NULL DEFAULT 0,
    attempts    integer NOT NULL DEFAULT 0,
    error       text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX jobs_open_idx ON jobs (id) WHERE status IN ('queued', 'running');

CREATE TABLE job_rows (
    job_id     bigint NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    line       bigint NOT NULL,
    record     jsonb NOT NULL,
    error      text NOT NULL DEFAULT '',
    PRIMARY KEY (job_id, line)
);

CREATE TABLE users (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider   text NOT NULL,
    subject    text NOT NULL,
    email      text NOT NULL DEFAULT '',
    name       text NOT NULL DEFAULT '',
    role       text NOT NULL DEFAULT '' CHECK (role IN ('', 'viewer', 'steward', 'admin')),
    created_at timestamptz NOT NULL DEFAULT now(),
    last_login timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject)
);
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE TABLE api_keys (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         text NOT NULL,
    -- a source key loads records of that source; an empty source means read only
    source       text NOT NULL DEFAULT '',
    hash         bytea NOT NULL UNIQUE,
    created_by   text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at   timestamptz
);

CREATE TABLE code_lists (
    name  text PRIMARY KEY,
    label text NOT NULL
);
CREATE TABLE codes (
    list  text NOT NULL REFERENCES code_lists (name) ON DELETE CASCADE,
    code  text NOT NULL,
    label text NOT NULL,
    PRIMARY KEY (list, code)
);
CREATE TABLE code_mappings (
    list        text NOT NULL,
    source      text NOT NULL,
    source_code text NOT NULL,
    code        text NOT NULL,
    PRIMARY KEY (list, source, source_code),
    FOREIGN KEY (list, code) REFERENCES codes (list, code) ON DELETE CASCADE
);

-- Links hang on source records, so they follow merges and splits by themselves.
-- The target is named by its source id and may arrive later.
CREATE TABLE record_links (
    from_id      bigint NOT NULL REFERENCES source_records (id) ON DELETE CASCADE,
    type         text NOT NULL,
    to_type      text NOT NULL,
    to_source    text NOT NULL,
    to_source_id text NOT NULL,
    PRIMARY KEY (from_id, type, to_type, to_source, to_source_id)
);
CREATE INDEX record_links_target_idx ON record_links (to_type, to_source, to_source_id);

-- Sampled pairs for measuring match quality. weight is how many real pairs one
-- sampled pair stands for.
CREATE TABLE quality_pairs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type text NOT NULL,
    a_id        bigint NOT NULL REFERENCES source_records (id) ON DELETE CASCADE,
    b_id        bigint NOT NULL REFERENCES source_records (id) ON DELETE CASCADE,
    weight      double precision NOT NULL,
    same        boolean,
    actor       text,
    labelled_at timestamptz,
    UNIQUE (a_id, b_id)
);
CREATE INDEX quality_pairs_b_idx ON quality_pairs (b_id);

-- Records loaded before this version need clean values and new keys.
INSERT INTO jobs (entity_type, kind, name, actor, total)
SELECT entity_type, 'rematch', 'Upgrade', 'system', count(*) FROM source_records GROUP BY entity_type;
