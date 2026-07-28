// Store is the solution to Lab 05's Exercício 4: the same rag.Retriever and
// rag.Ingester interfaces the lab already builds against Qdrant
// (../../rag/qdrant.go), reimplemented over PostgreSQL + the pgvector
// extension instead.
//
// The point of this exercise isn't PostgreSQL or pgvector specifically — it
// is proving that rag.Retriever was worth defining as an interface at all.
// Nothing outside this file changes to make that true: main.go in this same
// directory is the lab's own main.go with exactly one construction line
// different (New instead of rag.NewQdrantStore), and the tool declaration,
// the agent's Instruction, and the launcher wiring are all untouched,
// copy-pasted verbatim. If any of those needed to change to make pgvector
// work, the Retriever abstraction would have failed its one job. Store and
// main.go live in the same "package main" directory (not a separate
// importable package) because this is a standalone exercise solution meant
// to be read and run as one unit, not reused by another lab — the same
// pattern Lab 03's and Lab 04's solucao/ subdirectories already use.
//
// Driver choice: database/sql + a database/sql driver is deliberately NOT
// used here — pgx/v5 talks to PostgreSQL directly, the same way qdrant.go
// (the sibling implementation this file mirrors) talks to Qdrant directly
// via its own client rather than through a generic abstraction. gorm.io/gorm
// is already a dependency of this module (labs/03-sessions-estado uses it
// over SQLite via glebarez/sqlite), but only its SQLite dialector is
// vendored here — using GORM for Postgres would still mean adding a new
// direct dependency (gorm.io/driver/postgres), and that driver is itself
// built on pgx/v5's stdlib adapter, so going straight to pgx/v5 pulls one
// fewer layer for the same result. pgx/v5 also gives raw access to
// PostgreSQL's `<=>` operator (the pgvector distance operator this file's
// ORDER BY depends on) and to pgx.Batch, without an ORM's query builder
// getting in the way of either.
//
// github.com/pgvector/pgvector-go is used for exactly one thing:
// pgvector.Vector.String(), which formats a []float32 as the "[0.1,0.2,...]"
// text literal pgvector's input function parses. Rolling that formatting by
// hand would be a few lines, but getting float formatting exactly right
// (precision, no scientific notation pgvector can't parse) is exactly the
// kind of detail a maintained, single-purpose library is worth a dependency
// for — the same judgment call qdrant.go already made for
// github.com/google/uuid's deterministic UUIDv5 instead of hand-hashing.
//
// The query vector is passed as that same text literal, cast to vector in
// SQL ("$1::vector"), rather than registering pgvector's binary codec with
// pgx's type map. That registration is the more "production" way to do this
// — it avoids a text round-trip per vector — but it also means teaching pgx
// about a Postgres extension type before any query can run, which is exactly
// the kind of infrastructure ceremony this lab's Ingester/Retriever split
// exists to keep out of the interface's two implementations from having to
// agree on. The explicit cast is a few characters slower per call and a lot
// easier to read for a lab whose whole point is the interface, not the
// codec.
package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgv "github.com/pgvector/pgvector-go"

	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// ingestBatchSize caps how many rows go into a single pgx.Batch, mirroring
// rag.embedBatchSize / qdrantIngestBatchSize (both 32, unexported in the rag
// package) so every backend's embed-then-write loop stays in the same
// lockstep for the same reason: one embedding batch becomes one write batch.
const ingestBatchSize = 32

// Config configures a Store's connection.
type Config struct {
	// DSN is a PostgreSQL connection string, e.g.
	// "postgres://adk:adk@localhost:5433/adklabs?sslmode=disable" — the same
	// value .env.example's PGVECTOR_DSN carries.
	DSN string
	// Table is the table Store reads and writes. Defaults to "rag_chunks".
	Table string
}

// Store is a rag.Retriever and rag.Ingester backed by PostgreSQL + pgvector.
// It is the pgvector twin of rag.QdrantStore (../../rag/qdrant.go): same two
// interfaces, same constructor shape (ctx, config, rag.Embedder), same
// EnsureCollection/Ingest/Retrieve split.
type Store struct {
	pool  *pgxpool.Pool
	table string
	dims  int
	emb   rag.Embedder
}

// New connects to PostgreSQL and returns a Store that reads and writes
// cfg.Table using emb for both document and query embeddings. It does not
// create the table or the vector extension — call EnsureCollection before
// Ingest, exactly like rag.NewQdrantStore.
func New(ctx context.Context, cfg Config, emb rag.Embedder) (*Store, error) {
	if cfg.DSN == "" {
		return nil, fmt.Errorf("pgvector: Config.DSN is required")
	}
	if emb == nil {
		return nil, fmt.Errorf("pgvector: Store requires a non-nil rag.Embedder")
	}
	table := cfg.Table
	if table == "" {
		table = "rag_chunks"
	}

	pool, err := pgxpool.New(ctx, cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("pgvector: connect: %w", err)
	}

	return &Store{pool: pool, table: table, dims: emb.Dimensions(), emb: emb}, nil
}

// Close tears down the underlying connection pool.
func (s *Store) Close() {
	s.pool.Close()
}

// tableIdent returns s.table quoted as a safe SQL identifier. s.table is
// always a value this package's own caller chose (Config.Table or the
// "rag_chunks" default), never end-user input, but sanitizing it costs
// nothing and means the string-formatted SQL below is never one config typo
// away from a broken query.
func (s *Store) tableIdent() string {
	return pgx.Identifier{s.table}.Sanitize()
}

// EnsureCollection creates the pgvector extension, the table (sized for
// s.emb's dimensions) and an HNSW index over the embedding column, if they
// don't already exist. It is idempotent: safe to call on every startup, the
// same contract rag.QdrantStore.EnsureCollection makes.
//
// The id column is TEXT PRIMARY KEY holding Chunk.ID directly ("<DocID>#<index>"
// — see rag/chunk.go). Unlike qdrant.go, which has to derive a UUIDv5 from
// Chunk.ID because Qdrant point IDs must be a UUID or a uint64, PostgreSQL's
// primary key has no such restriction: Chunk.ID is already a valid TEXT key,
// so re-ingesting the same corpus can rely on ON CONFLICT (id) DO UPDATE
// directly, with no derived-ID indirection to keep in sync.
func (s *Store) EnsureCollection(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector"); err != nil {
		return fmt.Errorf("pgvector: create extension vector: %w", err)
	}

	createTable := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
		id        TEXT PRIMARY KEY,
		doc_id    TEXT NOT NULL,
		title     TEXT NOT NULL,
		section   TEXT NOT NULL,
		text      TEXT NOT NULL,
		source    TEXT NOT NULL,
		embedding vector(%d) NOT NULL
	)`, s.tableIdent(), s.dims)
	if _, err := s.pool.Exec(ctx, createTable); err != nil {
		return fmt.Errorf("pgvector: create table %q: %w", s.table, err)
	}

	// HNSW over vector_cosine_ops so ORDER BY embedding <=> $1 (Retrieve,
	// below) can use the index instead of a full sequential scan. Distance
	// metric has to match cosine here the same way rag.QdrantStore's
	// VectorParams.Distance is set to qdrant.Distance_Cosine — both backends
	// index the same embeddings under the same metric, or "score" would mean
	// two different things depending on which Retriever answered.
	createIndex := fmt.Sprintf(
		`CREATE INDEX IF NOT EXISTS %s_embedding_hnsw ON %s USING hnsw (embedding vector_cosine_ops)`,
		s.table, s.tableIdent())
	if _, err := s.pool.Exec(ctx, createIndex); err != nil {
		return fmt.Errorf("pgvector: create hnsw index on %q: %w", s.table, err)
	}
	return nil
}

// Ingest embeds chunks in batches and upserts them into the table. ON
// CONFLICT (id) DO UPDATE makes re-ingesting the same corpus idempotent: a
// Chunk.ID that already exists gets its row overwritten in place, so
// ingesting twice never duplicates rows — the same property
// chunkPointID/Upsert give rag.QdrantStore, verified the same way (Task 4)
// and re-verified here via TestPgvectorStore_IngestIsIdempotent.
func (s *Store) Ingest(ctx context.Context, chunks []rag.Chunk) error {
	if len(chunks) == 0 {
		return nil
	}

	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	vecs, err := s.emb.EmbedDocuments(ctx, texts)
	if err != nil {
		return fmt.Errorf("pgvector: embed %d chunks: %w", len(chunks), err)
	}
	if len(vecs) != len(chunks) {
		return fmt.Errorf("pgvector: embed %d chunks: got %d vectors back", len(chunks), len(vecs))
	}

	upsert := fmt.Sprintf(`
		INSERT INTO %s (id, doc_id, title, section, text, source, embedding)
		VALUES ($1, $2, $3, $4, $5, $6, $7::vector)
		ON CONFLICT (id) DO UPDATE SET
			doc_id    = EXCLUDED.doc_id,
			title     = EXCLUDED.title,
			section   = EXCLUDED.section,
			text      = EXCLUDED.text,
			source    = EXCLUDED.source,
			embedding = EXCLUDED.embedding`, s.tableIdent())

	for start := 0; start < len(chunks); start += ingestBatchSize {
		end := min(start+ingestBatchSize, len(chunks))

		batch := &pgx.Batch{}
		for i := start; i < end; i++ {
			c := chunks[i]
			batch.Queue(upsert, c.ID, c.DocID, c.Title, c.Section, c.Text, c.Source, pgv.NewVector(vecs[i]).String())
		}

		br := s.pool.SendBatch(ctx, batch)
		for i := start; i < end; i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return fmt.Errorf("pgvector: upsert chunk %q: %w", chunks[i].ID, err)
			}
		}
		if err := br.Close(); err != nil {
			return fmt.Errorf("pgvector: close batch [%d:%d): %w", start, end, err)
		}
	}
	return nil
}

// Retrieve embeds query and runs a nearest-neighbor search against the
// table, ordering by pgvector's cosine-distance operator "<=>" and reporting
// 1-distance as Score so it means the same thing rag.QdrantStore.Retrieve's
// Score means: higher is more similar, in the same [-1, 1] range
// rag/retriever.go's own cosine() produces — required for
// rag.RetrieverContract's "results are ordered by descending score" and
// "partial topK returns the best K" subtests, which assume exactly that
// direction regardless of which Retriever they're run against.
func (s *Store) Retrieve(ctx context.Context, query string, topK int) ([]rag.Result, error) {
	if topK <= 0 {
		return nil, fmt.Errorf("pgvector: topK must be > 0, got %d", topK)
	}
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("pgvector: query must not be empty")
	}

	qvec, err := s.emb.EmbedQuery(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("pgvector: embed query: %w", err)
	}
	qtext := pgv.NewVector(qvec).String()

	sql := fmt.Sprintf(`
		SELECT id, doc_id, title, section, text, source, 1 - (embedding <=> $1::vector) AS score
		FROM %s
		ORDER BY embedding <=> $1::vector
		LIMIT $2`, s.tableIdent())

	rows, err := s.pool.Query(ctx, sql, qtext, topK)
	if err != nil {
		return nil, fmt.Errorf("pgvector: query table %q: %w", s.table, err)
	}
	defer rows.Close()

	var results []rag.Result
	for rows.Next() {
		var c rag.Chunk
		var score float32
		if err := rows.Scan(&c.ID, &c.DocID, &c.Title, &c.Section, &c.Text, &c.Source, &score); err != nil {
			return nil, fmt.Errorf("pgvector: scan row: %w", err)
		}
		results = append(results, rag.Result{Chunk: c, Score: score})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pgvector: read rows: %w", err)
	}
	return results, nil
}
