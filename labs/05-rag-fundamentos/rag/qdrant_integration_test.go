//go:build integration

// This file only builds with `-tags=integration`, so `go test ./...` and
// `make test` never need Qdrant or network access — see rag/doc.go for why
// that split exists. Run it against a real Qdrant with:
//
//	make infra-up
//	go test -tags=integration ./labs/05-rag-fundamentos/rag/ -v -run Qdrant
//	make infra-down
package rag

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/qdrant/go-client/qdrant"
)

// qdrantTestAddr returns the gRPC address for the Qdrant instance under
// test, or skips if none is configured. QDRANT_URL is the same variable name
// .env.example uses for the labs themselves.
func qdrantTestAddr(t *testing.T) string {
	t.Helper()
	addr := os.Getenv("QDRANT_URL")
	if addr == "" {
		t.Skip("QDRANT_URL not set; run `make infra-up` and set QDRANT_URL=localhost:6334 to run this test")
	}
	return addr
}

// newTestQdrantStore builds a QdrantStore against a freshly, uniquely named
// collection and registers cleanup to drop it — so repeated or concurrent
// test runs never collide and never leave data behind. It uses fakeEmbedder,
// not a real Gemini call: this test's only external dependency is Qdrant
// itself, matching qdrantTestAddr's skip condition (QDRANT_URL alone, no
// Gemini credentials required).
func newTestQdrantStore(t *testing.T, dims int) *QdrantStore {
	t.Helper()
	addr := qdrantTestAddr(t)

	collection := fmt.Sprintf("adk-labs-test-%d-%d", time.Now().UnixNano(), os.Getpid())
	store, err := NewQdrantStore(context.Background(), QdrantConfig{
		Addr:       addr,
		APIKey:     os.Getenv("QDRANT_API_KEY"),
		Collection: collection,
	}, newFakeEmbedder(dims))
	if err != nil {
		t.Fatalf("NewQdrantStore: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if err := store.client.DeleteCollection(ctx, collection); err != nil {
			t.Logf("cleanup: delete collection %q: %v", collection, err)
		}
		if err := store.Close(); err != nil {
			t.Logf("cleanup: close qdrant client: %v", err)
		}
	})
	return store
}

// TestQdrantStore_Contract runs the exact same battery TestSliceRetriever_Contract
// runs, against a real Qdrant instance. This is the point of splitting
// RetrieverContract out: a QdrantStore either passes this unmodified, or it
// is not a valid Retriever.
func TestQdrantStore_Contract(t *testing.T) {
	RetrieverContract(t, func(chunks []Chunk) Retriever {
		store := newTestQdrantStore(t, 16)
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

// TestQdrantStore_IngestIsIdempotent proves, against real Qdrant, that
// ingesting the same corpus twice updates points in place instead of
// duplicating them: the point count must be identical after both ingests.
// This is the graded success criterion for the deterministic point-ID
// derivation in chunkPointID.
func TestQdrantStore_IngestIsIdempotent(t *testing.T) {
	store := newTestQdrantStore(t, 16)
	ctx := context.Background()

	if err := store.EnsureCollection(ctx); err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}

	chunks := contractCorpus()

	if err := store.Ingest(ctx, chunks); err != nil {
		t.Fatalf("first Ingest: %v", err)
	}
	firstCount := pointCount(t, store)
	if firstCount != uint64(len(chunks)) {
		t.Fatalf("after first ingest: %d points, want %d (one per chunk)", firstCount, len(chunks))
	}

	if err := store.Ingest(ctx, chunks); err != nil {
		t.Fatalf("second Ingest: %v", err)
	}
	secondCount := pointCount(t, store)

	t.Logf("point count after ingest #1: %d, after ingest #2: %d", firstCount, secondCount)
	if secondCount != firstCount {
		t.Fatalf("re-ingesting the same corpus changed the point count: %d -> %d; ingest is not idempotent",
			firstCount, secondCount)
	}
}

func pointCount(t *testing.T, store *QdrantStore) uint64 {
	t.Helper()
	exact := true
	count, err := store.client.Count(context.Background(), &qdrant.CountPoints{
		CollectionName: store.collection,
		Exact:          &exact,
	})
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	return count
}
