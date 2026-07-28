//go:build integration

// This file only builds with `-tags=integration`, so `go test ./...` and
// `make test` never need PostgreSQL or network access — the same split
// rag/qdrant_integration_test.go uses, for the same reason (see
// rag/doc.go). Run it against a real pgvector with:
//
//	make infra-up-pgvector
//	go test -tags=integration ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/ -v
//	make infra-down
package main

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand"
	"os"
	"testing"
	"time"

	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// fakeEmbedder is a deterministic, network-free rag.Embedder: the same text
// always hashes to the same vector, different text hashes to a different
// one. It is a separate copy of rag's own unexported fakeEmbedder
// (retriever_test.go) rather than a reused one — this file lives in a
// different package and rag.RetrieverContract's fixture helpers are
// intentionally unexported, so every backend that runs the contract
// (rag_test.go's TestSliceRetriever_Contract, qdrant_integration_test.go's
// TestQdrantStore_Contract, and this file) builds its own.
type fakeEmbedder struct {
	dims int
}

func newFakeEmbedder(dims int) *fakeEmbedder { return &fakeEmbedder{dims: dims} }

func (f *fakeEmbedder) Dimensions() int { return f.dims }

func (f *fakeEmbedder) EmbedDocuments(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = f.vector(t)
	}
	return out, nil
}

func (f *fakeEmbedder) EmbedQuery(_ context.Context, text string) ([]float32, error) {
	return f.vector(text), nil
}

// vector derives a deterministic pseudo-embedding from text by seeding a PRNG
// from its FNV-1a hash — identical text always produces the identical
// vector, unrelated text produces an unrelated one.
func (f *fakeEmbedder) vector(text string) []float32 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(text))
	rng := rand.New(rand.NewSource(int64(h.Sum64()))) //nolint:gosec // deterministic test fixture, not a security use of rand

	v := make([]float32, f.dims)
	for i := range v {
		v[i] = rng.Float32()*2 - 1
	}
	return v
}

// idempotencyFixture is a small, fixed set of chunks with distinct text —
// only used to prove Ingest doesn't duplicate rows on a second call, not to
// exercise ranking (that's what rag.RetrieverContract's own internal fixture
// does, via TestPgvectorStore_Contract below).
func idempotencyFixture() []rag.Chunk {
	return []rag.Chunk{
		{ID: "runbooks#0", DocID: "runbooks", Title: "Runbooks", Section: "Ingest", Text: "restart the ingest pod when the queue backs up", Source: "runbooks.md"},
		{ID: "runbooks#1", DocID: "runbooks", Title: "Runbooks", Section: "Scaling", Text: "check disk pressure on the node before scaling out", Source: "runbooks.md"},
		{ID: "security#0", DocID: "security", Title: "Security", Section: "TLS", Text: "rotate the TLS certificate before it expires", Source: "security.md"},
	}
}

// testDSN returns PGVECTOR_DSN, or skips if it isn't set. Same variable name
// .env.example and the exercise's own main.go use.
func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("PGVECTOR_DSN")
	if dsn == "" {
		t.Skip("PGVECTOR_DSN not set; run `make infra-up-pgvector` and set PGVECTOR_DSN to run this test")
	}
	return dsn
}

// newTestStore builds a Store against a freshly, uniquely named table and
// registers cleanup to drop it, so repeated or concurrent test runs never
// collide and never leave data behind — mirroring
// rag/qdrant_integration_test.go's newTestQdrantStore. It uses fakeEmbedder,
// not real Gemini: this test's only external dependency is PostgreSQL
// itself, matching testDSN's skip condition (PGVECTOR_DSN alone, no Gemini
// credentials required).
func newTestStore(t *testing.T, dims int) *Store {
	t.Helper()
	dsn := testDSN(t)

	table := fmt.Sprintf("adk_labs_test_%d_%d", time.Now().UnixNano(), os.Getpid())
	store, err := New(context.Background(), Config{DSN: dsn, Table: table}, newFakeEmbedder(dims))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := store.pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", store.tableIdent())); err != nil {
			t.Logf("cleanup: drop table %q: %v", table, err)
		}
		store.Close()
	})
	return store
}

// TestPgvectorStore_Contract runs the exact same battery
// TestSliceRetriever_Contract and TestQdrantStore_Contract run, against a
// real PostgreSQL + pgvector instance, via the unmodified
// rag.RetrieverContract. This is the graded proof for Exercício 4: a Store
// either passes this unmodified, or it is not a valid rag.Retriever — no
// partial credit, no "close enough" ranking.
func TestPgvectorStore_Contract(t *testing.T) {
	rag.RetrieverContract(t, func(chunks []rag.Chunk) rag.Retriever {
		store := newTestStore(t, 16)
		ctx := context.Background()
		if err := store.EnsureCollection(ctx); err != nil {
			t.Fatalf("EnsureCollection: %v", err)
		}
		if err := store.Ingest(ctx, chunks); err != nil {
			t.Fatalf("Ingest: %v", err)
		}
		return store
	})
}

// TestPgvectorStore_IngestIsIdempotent proves, against real PostgreSQL, that
// ingesting the same corpus twice updates rows in place instead of
// duplicating them: the row count must be identical after both ingests. This
// is the pgvector twin of rag/qdrant_integration_test.go's
// TestQdrantStore_IngestIsIdempotent, and the graded success criterion for
// the ON CONFLICT (id) DO UPDATE clause in Store.Ingest.
func TestPgvectorStore_IngestIsIdempotent(t *testing.T) {
	store := newTestStore(t, 16)
	ctx := context.Background()

	if err := store.EnsureCollection(ctx); err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}

	chunks := idempotencyFixture()

	if err := store.Ingest(ctx, chunks); err != nil {
		t.Fatalf("first Ingest: %v", err)
	}
	firstCount := rowCount(t, store)
	if firstCount != len(chunks) {
		t.Fatalf("after first ingest: %d rows, want %d (one per chunk)", firstCount, len(chunks))
	}

	if err := store.Ingest(ctx, chunks); err != nil {
		t.Fatalf("second Ingest: %v", err)
	}
	secondCount := rowCount(t, store)

	t.Logf("row count after ingest #1: %d, after ingest #2: %d", firstCount, secondCount)
	if secondCount != firstCount {
		t.Fatalf("re-ingesting the same corpus changed the row count: %d -> %d; ingest is not idempotent",
			firstCount, secondCount)
	}
}

func rowCount(t *testing.T, store *Store) int {
	t.Helper()
	var n int
	sql := fmt.Sprintf("SELECT COUNT(*) FROM %s", store.tableIdent())
	if err := store.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatalf("count rows in %q: %v", store.table, err)
	}
	return n
}
