// Package store persists sources, documents, chunks, ingest runs, and API keys.
package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pgvector/pgvector-go"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
	"github.com/pressly/goose/v3"

	"github.com/mojtaba-esk/cairn/internal/chunk"
)

// Store is a pgx-backed repository.
type Store struct {
	pool *pgxpool.Pool
	dim  int
}

// Source is an ingest root.
type Source struct {
	ID                   uuid.UUID `json:"id"`
	Kind                 string    `json:"kind"`
	URI                  string    `json:"uri"`
	EmbeddingFingerprint string    `json:"embedding_fingerprint"`
}

// Document is one ingested file.
type Document struct {
	ID          uuid.UUID
	SourceID    uuid.UUID
	Path        string
	ContentHash string
	Status      string
	Error       string
}

// Chunk is a retrieval unit.
type Chunk struct {
	ID                   uuid.UUID `json:"chunk_id"`
	DocumentID           uuid.UUID `json:"document_id"`
	Ordinal              int       `json:"ordinal"`
	Text                 string    `json:"text"`
	HeadingTrail         []string  `json:"heading"`
	HeadingAnchor        string    `json:"heading_anchor"`
	StartLine            int       `json:"start_line"`
	EndLine              int       `json:"end_line"`
	Page                 *int      `json:"page,omitempty"`
	TokenCount           int       `json:"token_count"`
	Embedding            []float32 `json:"-"`
	EmbeddingFingerprint string    `json:"embedding_fingerprint"`
	Path                 string    `json:"path"`
	Score                float64   `json:"score"`
	Source               string    `json:"source"`
}

// IngestRun tracks an async ingest.
type IngestRun struct {
	ID         uuid.UUID  `json:"id"`
	SourceID   *uuid.UUID `json:"source_id,omitempty"`
	Status     string     `json:"status"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// Open connects to Postgres and registers pgvector types.
func Open(ctx context.Context, url string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
			return err
		}
		return pgxvec.RegisterTypes(ctx, conn)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Ping checks connectivity.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Pool exposes the underlying pool for health checks.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// Dim returns the configured embedding dimension.
func (s *Store) Dim() int { return s.dim }

// Migrate applies embedded goose migrations.
func (s *Store) Migrate(ctx context.Context) error {
	db := stdlib.OpenDBFromPool(s.pool)
	defer func() { _ = db.Close() }()
	sub, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, sub)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("migrate up: %w", err)
	}
	return nil
}

// MigrateDown rolls back the latest migration.
func (s *Store) MigrateDown(ctx context.Context) error {
	db := stdlib.OpenDBFromPool(s.pool)
	defer func() { _ = db.Close() }()
	sub, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, sub)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	if _, err := p.Down(ctx); err != nil {
		return fmt.Errorf("migrate down: %w", err)
	}
	return nil
}

// MigrationStatus returns applied goose versions.
func (s *Store) MigrationStatus(ctx context.Context) ([]string, error) {
	db := stdlib.OpenDBFromPool(s.pool)
	defer func() { _ = db.Close() }()
	sub, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, sub)
	if err != nil {
		return nil, err
	}
	st, err := p.Status(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(st))
	for _, m := range st {
		out = append(out, fmt.Sprintf("%d %s %s", m.Source.Version, m.Source.Path, m.State))
	}
	return out, nil
}

// EnsureDim records the embedding dimension and builds the HNSW index.
func (s *Store) EnsureDim(ctx context.Context, dim int) error {
	if dim <= 0 || dim > 2000 {
		return fmt.Errorf("embedding dim %d is outside 1..2000", dim)
	}
	var existing string
	err := s.pool.QueryRow(ctx, `SELECT value FROM schema_meta WHERE key='embed_dim'`).Scan(&existing)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("read embed_dim: %w", err)
	}
	if existing != "" {
		got, convErr := strconv.Atoi(existing)
		if convErr != nil {
			return fmt.Errorf("invalid stored embed_dim %q", existing)
		}
		if got != dim {
			return fmt.Errorf("embedding dimension is %d but config wants %d; run cairn reindex after changing cairn.yaml", got, dim)
		}
		s.dim = dim
		return s.ensureIndex(ctx, dim)
	}
	return s.setDim(ctx, dim)
}

// ResetDim changes the stored embedding dimension. The chunks table must be empty.
func (s *Store) ResetDim(ctx context.Context, dim int) error {
	if dim <= 0 || dim > 2000 {
		return fmt.Errorf("embedding dim %d is outside 1..2000", dim)
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM chunks`).Scan(&n); err != nil {
		return fmt.Errorf("count chunks: %w", err)
	}
	if n > 0 {
		return fmt.Errorf("cannot change embedding dimension while %d chunks remain", n)
	}
	if _, err := s.pool.Exec(ctx, `DROP INDEX IF EXISTS chunks_embedding_hnsw`); err != nil {
		return fmt.Errorf("drop hnsw index: %w", err)
	}
	return s.setDim(ctx, dim)
}

func (s *Store) setDim(ctx context.Context, dim int) error {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO schema_meta(key, value) VALUES ('embed_dim', $1)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
	`, strconv.Itoa(dim)); err != nil {
		return fmt.Errorf("store embed_dim: %w", err)
	}
	if _, err := s.pool.Exec(ctx, fmt.Sprintf(`ALTER TABLE chunks ALTER COLUMN embedding TYPE vector(%d)`, dim)); err != nil {
		return fmt.Errorf("set vector dim: %w", err)
	}
	s.dim = dim
	return s.ensureIndex(ctx, dim)
}

func (s *Store) ensureIndex(ctx context.Context, dim int) error {
	_, err := s.pool.Exec(ctx, fmt.Sprintf(
		`CREATE INDEX IF NOT EXISTS chunks_embedding_hnsw ON chunks USING hnsw ((embedding::vector(%d)) vector_cosine_ops)`,
		dim,
	))
	if err != nil {
		return fmt.Errorf("create hnsw index: %w", err)
	}
	return nil
}

// UpsertSource inserts or returns an existing source.
func (s *Store) UpsertSource(ctx context.Context, kind, uri, fingerprint string) (Source, error) {
	id := uuid.New()
	var src Source
	err := s.pool.QueryRow(ctx, `
		INSERT INTO sources (id, kind, uri, embedding_fingerprint)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (kind, uri) DO UPDATE SET updated_at = now(), embedding_fingerprint = EXCLUDED.embedding_fingerprint
		RETURNING id, kind, uri, COALESCE(embedding_fingerprint, '')
	`, id, kind, uri, fingerprint).Scan(&src.ID, &src.Kind, &src.URI, &src.EmbeddingFingerprint)
	if err != nil {
		return Source{}, fmt.Errorf("upsert source: %w", err)
	}
	return src, nil
}

// ListSources returns all sources.
func (s *Store) ListSources(ctx context.Context) ([]Source, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, kind, uri, COALESCE(embedding_fingerprint, '') FROM sources ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Source
	for rows.Next() {
		var src Source
		if err := rows.Scan(&src.ID, &src.Kind, &src.URI, &src.EmbeddingFingerprint); err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

// GetSource loads one source.
func (s *Store) GetSource(ctx context.Context, id uuid.UUID) (Source, error) {
	var src Source
	err := s.pool.QueryRow(ctx, `SELECT id, kind, uri, COALESCE(embedding_fingerprint, '') FROM sources WHERE id=$1`, id).
		Scan(&src.ID, &src.Kind, &src.URI, &src.EmbeddingFingerprint)
	if err != nil {
		return Source{}, err
	}
	return src, nil
}

// DeleteSource removes a source and its documents.
func (s *Store) DeleteSource(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sources WHERE id=$1`, id)
	return err
}

// GetDocument looks up a document by source and path.
func (s *Store) GetDocument(ctx context.Context, sourceID uuid.UUID, path string) (Document, error) {
	var d Document
	err := s.pool.QueryRow(ctx, `
		SELECT id, source_id, path, content_hash, status, COALESCE(error, '')
		FROM documents WHERE source_id=$1 AND path=$2
	`, sourceID, path).Scan(&d.ID, &d.SourceID, &d.Path, &d.ContentHash, &d.Status, &d.Error)
	return d, err
}

// ListDocumentPaths returns indexed paths for a source.
func (s *Store) ListDocumentPaths(ctx context.Context, sourceID uuid.UUID) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT path FROM documents WHERE source_id=$1`, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReplaceDocument transactionally replaces a document and its chunks.
func (s *Store) ReplaceDocument(ctx context.Context, doc Document, chunks []Chunk, ftsLang string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if doc.ID == uuid.Nil {
		doc.ID = uuid.New()
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO documents (id, source_id, path, content_hash, status, error, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6, now())
		ON CONFLICT (source_id, path) DO UPDATE SET
			content_hash=EXCLUDED.content_hash,
			status=EXCLUDED.status,
			error=EXCLUDED.error,
			updated_at=now()
	`, doc.ID, doc.SourceID, doc.Path, doc.ContentHash, doc.Status, nullIfEmpty(doc.Error))
	if err != nil {
		return fmt.Errorf("upsert document: %w", err)
	}
	var docID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM documents WHERE source_id=$1 AND path=$2`, doc.SourceID, doc.Path).Scan(&docID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM chunks WHERE document_id=$1`, docID); err != nil {
		return err
	}
	headings := make([][]string, len(chunks))
	anchors := make([]string, len(chunks))
	bodies := make([]string, len(chunks))
	path := ""
	for i, c := range chunks {
		headings[i] = c.HeadingTrail
		anchors[i] = c.HeadingAnchor
		bodies[i] = c.Text
		if path == "" {
			path = c.Path
		}
	}
	indexTexts := chunk.IndexDocument(path, headings, anchors, bodies)
	for i, c := range chunks {
		if c.ID == uuid.Nil {
			c.ID = uuid.New()
		}
		if c.HeadingTrail == nil {
			c.HeadingTrail = []string{}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO chunks (
				id, document_id, ordinal, text, heading_trail, heading_anchor,
				start_line, end_line, page, token_count, embedding, tsv, embedding_fingerprint
			) VALUES (
				$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11, to_tsvector($12::regconfig, $14), $13
			)
		`, c.ID, docID, c.Ordinal, c.Text, c.HeadingTrail, c.HeadingAnchor,
			c.StartLine, c.EndLine, c.Page, c.TokenCount, pgvector.NewVector(c.Embedding), ftsLang, c.EmbeddingFingerprint,
			indexTexts[i])
		if err != nil {
			return fmt.Errorf("insert chunk: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// MarkDocumentFailed records a parse/ingest failure without aborting the run.
func (s *Store) MarkDocumentFailed(ctx context.Context, sourceID uuid.UUID, path, hash, msg string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO documents (id, source_id, path, content_hash, status, error, updated_at)
		VALUES ($1,$2,$3,$4,'failed',$5, now())
		ON CONFLICT (source_id, path) DO UPDATE SET status='failed', error=EXCLUDED.error, content_hash=EXCLUDED.content_hash, updated_at=now()
	`, uuid.New(), sourceID, path, hash, msg)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		DELETE FROM chunks WHERE document_id IN (
			SELECT id FROM documents WHERE source_id=$1 AND path=$2
		)
	`, sourceID, path)
	return err
}

// DeleteMissing removes documents whose paths are no longer present.
func (s *Store) DeleteMissing(ctx context.Context, sourceID uuid.UUID, keep []string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM documents WHERE source_id=$1 AND NOT (path = ANY($2))`, sourceID, keep)
	return err
}

// SearchVector returns nearest chunks for the active fingerprint.
func (s *Store) SearchVector(ctx context.Context, embedding []float32, fingerprint string, k, efSearch int) ([]Chunk, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if efSearch > 0 {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL hnsw.ef_search = %d`, efSearch)); err != nil {
			return nil, fmt.Errorf("set ef_search: %w", err)
		}
	}
	rows, err := tx.Query(ctx, `
		SELECT c.id, c.document_id, c.ordinal, c.text, c.heading_trail, c.heading_anchor,
		       c.start_line, c.end_line, c.page, c.token_count, c.embedding_fingerprint, d.path,
		       1 - (c.embedding <=> $1) AS score
		FROM chunks c
		JOIN documents d ON d.id = c.document_id
		WHERE c.embedding_fingerprint = $2 AND d.status = 'indexed' AND c.embedding IS NOT NULL
		ORDER BY c.embedding <=> $1
		LIMIT $3
	`, pgvector.NewVector(embedding), fingerprint, k)
	if err != nil {
		return nil, fmt.Errorf("vector search: %w", err)
	}
	defer rows.Close()
	hits, err := scanChunks(rows, "vector")
	if err != nil {
		return nil, err
	}
	return hits, tx.Commit(ctx)
}

// SearchFTS returns full-text hits.
func (s *Store) SearchFTS(ctx context.Context, query, fingerprint, lang string, k int) ([]Chunk, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, c.document_id, c.ordinal, c.text, c.heading_trail, c.heading_anchor,
		       c.start_line, c.end_line, c.page, c.token_count, c.embedding_fingerprint, d.path,
		       ts_rank_cd(c.tsv, to_tsquery($1::regconfig, $2)) AS score
		FROM chunks c
		JOIN documents d ON d.id = c.document_id
		WHERE c.embedding_fingerprint = $3 AND d.status = 'indexed'
		  AND c.tsv @@ to_tsquery($1::regconfig, $2)
		ORDER BY score DESC
		LIMIT $4
	`, lang, query, fingerprint, k)
	if err != nil {
		return nil, fmt.Errorf("fts search: %w", err)
	}
	defer rows.Close()
	return scanChunks(rows, "fts")
}

func scanChunks(rows pgx.Rows, source string) ([]Chunk, error) {
	var out []Chunk
	for rows.Next() {
		var c Chunk
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.Ordinal, &c.Text, &c.HeadingTrail, &c.HeadingAnchor,
			&c.StartLine, &c.EndLine, &c.Page, &c.TokenCount, &c.EmbeddingFingerprint, &c.Path, &c.Score); err != nil {
			return nil, err
		}
		c.Source = source
		out = append(out, c)
	}
	return out, rows.Err()
}

// CountFingerprints returns how many chunks use a fingerprint other than the active one.
func (s *Store) CountFingerprints(ctx context.Context, fingerprint string) (other int, err error) {
	err = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM chunks WHERE embedding_fingerprint <> $1`, fingerprint).Scan(&other)
	return other, err
}

// CreateRun inserts an ingest run.
func (s *Store) CreateRun(ctx context.Context, sourceID uuid.UUID) (IngestRun, error) {
	run := IngestRun{ID: uuid.New(), SourceID: &sourceID, Status: "running", StartedAt: time.Now().UTC()}
	_, err := s.pool.Exec(ctx, `INSERT INTO ingest_runs (id, source_id, status) VALUES ($1,$2,$3)`, run.ID, sourceID, run.Status)
	return run, err
}

// FinishRun marks a run complete or failed.
func (s *Store) FinishRun(ctx context.Context, id uuid.UUID, status, errMsg string) error {
	_, err := s.pool.Exec(ctx, `UPDATE ingest_runs SET status=$2, error=$3, finished_at=now() WHERE id=$1`, id, status, nullIfEmpty(errMsg))
	return err
}

// Audit writes an ingest/admin event. It must not include document contents.
func (s *Store) Audit(ctx context.Context, actor, action, target string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO audit_events (id, actor, action, target) VALUES ($1,$2,$3,$4)`, uuid.New(), actor, action, target)
	return err
}

// AuditEvent is an ingest/admin record without document contents.
type AuditEvent struct {
	Actor  string
	Action string
	Target string
	At     time.Time
}

// ListAudit returns recent audit events, newest first.
func (s *Store) ListAudit(ctx context.Context, limit int) ([]AuditEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `SELECT actor, action, target, at FROM audit_events ORDER BY at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEvent
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.Actor, &e.Action, &e.Target, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// InterruptRunning marks leftover running ingest jobs after a crash.
func (s *Store) InterruptRunning(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE ingest_runs SET status='interrupted', error='process stopped before ingest finished', finished_at=now() WHERE status='running'`)
	return err
}

// GetRun loads an ingest run.
func (s *Store) GetRun(ctx context.Context, id uuid.UUID) (IngestRun, error) {
	var r IngestRun
	err := s.pool.QueryRow(ctx, `SELECT id, source_id, status, COALESCE(error,''), started_at, finished_at FROM ingest_runs WHERE id=$1`, id).
		Scan(&r.ID, &r.SourceID, &r.Status, &r.Error, &r.StartedAt, &r.FinishedAt)
	return r, err
}

// APIKey is a stored credential. The plaintext secret is never persisted.
type APIKey struct {
	Name   string
	Hash   []byte
	Scopes []string
}

// InsertAPIKey stores a hashed key with admin scope.
func (s *Store) InsertAPIKey(ctx context.Context, name string, hash []byte) error {
	return s.InsertAPIKeyScoped(ctx, name, hash, []string{"admin"})
}

// InsertAPIKeyScoped stores a hashed key and its scopes.
func (s *Store) InsertAPIKeyScoped(ctx context.Context, name string, hash []byte, scopes []string) error {
	if len(scopes) == 0 {
		scopes = []string{"admin"}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO api_keys (id, name, hash, scopes) VALUES ($1,$2,$3,$4) ON CONFLICT (hash) DO NOTHING`, uuid.New(), name, hash, scopes)
	return err
}

// DeleteNamedAPIKeys removes stored hashes for the given key names.
func (s *Store) DeleteNamedAPIKeys(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM api_keys WHERE name = ANY($1)`, names)
	return err
}

// DeleteAPIKeysWithPrefix removes stored hashes whose names start with prefix.
func (s *Store) DeleteAPIKeysWithPrefix(ctx context.Context, prefix string) error {
	if prefix == "" {
		return fmt.Errorf("prefix is required")
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM api_keys WHERE name LIKE $1`, prefix+"%")
	return err
}

// LookupAPIKey loads one stored key by hash.
func (s *Store) LookupAPIKey(ctx context.Context, hash []byte) (APIKey, error) {
	var k APIKey
	err := s.pool.QueryRow(ctx, `SELECT name, hash, scopes FROM api_keys WHERE hash=$1`, hash).Scan(&k.Name, &k.Hash, &k.Scopes)
	return k, err
}

// ListAPIKeyHashes returns stored key hashes.
func (s *Store) ListAPIKeyHashes(ctx context.Context) ([][]byte, error) {
	keys, err := s.ListAPIKeys(ctx)
	if err != nil {
		return nil, err
	}
	out := make([][]byte, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.Hash)
	}
	return out, nil
}

// ListAPIKeys returns stored hashes and scopes.
func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, hash, scopes FROM api_keys`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.Name, &k.Hash, &k.Scopes); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// GetChunk loads one chunk by id.
func (s *Store) GetChunk(ctx context.Context, id uuid.UUID) (Chunk, error) {
	var c Chunk
	err := s.pool.QueryRow(ctx, `
		SELECT c.id, c.document_id, c.ordinal, c.text, c.heading_trail, c.heading_anchor,
		       c.start_line, c.end_line, c.page, c.token_count, c.embedding_fingerprint, d.path
		FROM chunks c
		JOIN documents d ON d.id = c.document_id
		WHERE c.id=$1 AND d.status='indexed'
	`, id).Scan(&c.ID, &c.DocumentID, &c.Ordinal, &c.Text, &c.HeadingTrail, &c.HeadingAnchor,
		&c.StartLine, &c.EndLine, &c.Page, &c.TokenCount, &c.EmbeddingFingerprint, &c.Path)
	return c, err
}

// ListChunksByDocument returns indexed chunks for a document in ordinal order.
func (s *Store) ListChunksByDocument(ctx context.Context, documentID uuid.UUID) ([]Chunk, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id, c.document_id, c.ordinal, c.text, c.heading_trail, c.heading_anchor,
		       c.start_line, c.end_line, c.page, c.token_count, c.embedding_fingerprint, d.path,
		       0::float8 AS score
		FROM chunks c
		JOIN documents d ON d.id = c.document_id
		WHERE c.document_id=$1
		ORDER BY c.ordinal
	`, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChunks(rows, "")
}

// DocumentText concatenates chunk bodies for a unique indexed document path.
func (s *Store) DocumentText(ctx context.Context, path string) (string, error) {
	var sources int
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT source_id) FROM documents WHERE path=$1 AND status='indexed'
	`, path).Scan(&sources); err != nil {
		return "", err
	}
	if sources == 0 {
		return "", nil
	}
	if sources > 1 {
		return "", fmt.Errorf("ambiguous document path")
	}
	rows, err := s.pool.Query(ctx, `
		SELECT c.text FROM chunks c
		JOIN documents d ON d.id = c.document_id
		WHERE d.path=$1 AND d.status='indexed'
		ORDER BY c.ordinal
	`, path)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return "", err
		}
		parts = append(parts, t)
	}
	return strings.Join(parts, "\n"), rows.Err()
}

// ClearChunks drops chunk embeddings so ingest can rebuild them. Callers should re-ingest.
func (s *Store) ClearChunks(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM chunks`)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE documents SET status='pending', content_hash=''`)
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
