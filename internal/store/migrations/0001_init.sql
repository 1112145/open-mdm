CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE golden_records (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type text NOT NULL,
    attributes  jsonb NOT NULL DEFAULT '{}',
    -- attribute name -> id of the source record that supplied the value
    provenance  jsonb NOT NULL DEFAULT '{}',
    search_text text NOT NULL DEFAULT '',
    version     integer NOT NULL DEFAULT 0,
    -- set when this record was absorbed by another; old ids stay resolvable
    merged_into uuid REFERENCES golden_records (id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX golden_live_idx ON golden_records (entity_type, id) WHERE merged_into IS NULL;
CREATE INDEX golden_search_idx ON golden_records USING gin (search_text gin_trgm_ops);
CREATE INDEX golden_merged_idx ON golden_records (merged_into) WHERE merged_into IS NOT NULL;

CREATE TABLE golden_history (
    golden_id  uuid NOT NULL REFERENCES golden_records (id),
    version    integer NOT NULL,
    attributes jsonb NOT NULL,
    reason     text NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (golden_id, version)
);

CREATE TABLE source_records (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type       text NOT NULL,
    source            text NOT NULL,
    source_id         text NOT NULL,
    attributes        jsonb NOT NULL,
    golden_id         uuid NOT NULL REFERENCES golden_records (id),
    source_updated_at timestamptz NOT NULL,
    UNIQUE (entity_type, source, source_id)
);
CREATE INDEX source_golden_idx ON source_records (golden_id);

CREATE TABLE match_keys (
    entity_type      text NOT NULL,
    key              text NOT NULL,
    source_record_id bigint NOT NULL REFERENCES source_records (id) ON DELETE CASCADE,
    PRIMARY KEY (entity_type, key, source_record_id)
);
CREATE INDEX match_keys_record_idx ON match_keys (source_record_id);

-- One row per pair a person must decide on, or has decided on.
CREATE TABLE match_reviews (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type text NOT NULL,
    a_id        bigint NOT NULL REFERENCES source_records (id) ON DELETE CASCADE,
    b_id        bigint NOT NULL REFERENCES source_records (id) ON DELETE CASCADE,
    score       double precision NOT NULL,
    status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'merged', 'rejected')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    decided_at  timestamptz,
    CHECK (a_id < b_id),
    UNIQUE (a_id, b_id)
);
CREATE INDEX match_reviews_pending_idx ON match_reviews (entity_type, id) WHERE status = 'pending';
CREATE INDEX match_reviews_b_idx ON match_reviews (b_id);
CREATE INDEX match_reviews_rejected_idx ON match_reviews (a_id, b_id) WHERE status = 'rejected';
