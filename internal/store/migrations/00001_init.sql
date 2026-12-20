-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE schema_meta (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE sources (
    id UUID PRIMARY KEY,
    kind TEXT NOT NULL,
    uri TEXT NOT NULL,
    embedding_fingerprint TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (kind, uri)
);

CREATE TABLE documents (
    id UUID PRIMARY KEY,
    source_id UUID NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    status TEXT NOT NULL,
    error TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (source_id, path)
);

CREATE TABLE chunks (
    id UUID PRIMARY KEY,
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    ordinal INT NOT NULL,
    text TEXT NOT NULL,
    heading_trail TEXT[] NOT NULL DEFAULT '{}',
    heading_anchor TEXT NOT NULL DEFAULT '',
    start_line INT NOT NULL,
    end_line INT NOT NULL,
    page INT,
    token_count INT NOT NULL,
    embedding vector,
    tsv tsvector,
    embedding_fingerprint TEXT NOT NULL
);

CREATE INDEX chunks_document_id_idx ON chunks (document_id);
CREATE INDEX chunks_fingerprint_idx ON chunks (embedding_fingerprint);
CREATE INDEX chunks_tsv_idx ON chunks USING GIN (tsv);

CREATE TABLE ingest_runs (
    id UUID PRIMARY KEY,
    source_id UUID REFERENCES sources(id) ON DELETE SET NULL,
    status TEXT NOT NULL,
    error TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

CREATE TABLE api_keys (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    hash BYTEA NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS api_keys;
DROP TABLE IF EXISTS ingest_runs;
DROP TABLE IF EXISTS chunks;
DROP TABLE IF EXISTS documents;
DROP TABLE IF EXISTS sources;
DROP TABLE IF EXISTS schema_meta;
