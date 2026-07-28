//go:build integration

// This file only builds with `-tags=integration`, so `go test ./...` and
// `make test` never need Qdrant or network access — see rag/doc.go for why
// that split exists. Run it against a real Qdrant with:
//
//	make infra-up
//	go test -tags=integration ./labs/05-rag-fundamentos/rag/ -v -run Hybrid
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

// newTestHybridStore builds a HybridStore against a freshly, uniquely named
// collection and registers cleanup to drop it — so repeated or concurrent
// test runs never collide and never leave data behind. It uses fakeEmbedder
// for the dense side and NewBM25Encoder (built over contractCorpus's own
// text) for the sparse side, not a real Gemini call: this test's only
// external dependency is Qdrant itself, matching qdrantTestAddr's skip
// condition (QDRANT_URL alone, no Gemini credentials required).
func newTestHybridStore(t *testing.T, dims int) *HybridStore {
	t.Helper()
	addr := qdrantTestAddr(t)

	corpus := contractCorpus()
	texts := make([]string, len(corpus))
	for i, c := range corpus {
		texts[i] = c.Text
	}
	enc := NewBM25Encoder(DefaultSparseDim, 1.5, 0.75, texts)

	collection := fmt.Sprintf("adk-labs-test-hybrid-%d-%d", time.Now().UnixNano(), os.Getpid())
	store, err := NewHybridStore(context.Background(), QdrantConfig{
		Addr:       addr,
		APIKey:     os.Getenv("QDRANT_API_KEY"),
		Collection: collection,
	}, newFakeEmbedder(dims), enc)
	if err != nil {
		t.Fatalf("NewHybridStore: %v", err)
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

// TestHybridStore_Contract runs the exact same battery TestSliceRetriever_Contract
// and TestQdrantStore_Contract run, against a real HybridStore (dense +
// sparse, fused server-side with RRF). This is the point of splitting
// RetrieverContract out: a HybridStore either passes this unmodified, or it
// is not a valid Retriever — including the "partial topK returns the best
// K, not merely a sorted K" subtest, which is exactly the kind of thing a
// fusion bug could get wrong while still returning a plausibly-sorted list.
func TestHybridStore_Contract(t *testing.T) {
	RetrieverContract(t, func(chunks []Chunk) Retriever {
		store := newTestHybridStore(t, 16)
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

// TestHybridStore_IngestIsIdempotent proves, against real Qdrant, that
// ingesting the same corpus twice updates points in place instead of
// duplicating them: the point count must be identical after both ingests.
// This is the same graded success criterion TestQdrantStore_IngestIsIdempotent
// checks for QdrantStore, applied to HybridStore's shared chunkPointID
// derivation.
func TestHybridStore_IngestIsIdempotent(t *testing.T) {
	store := newTestHybridStore(t, 16)
	ctx := context.Background()

	if err := store.EnsureCollection(ctx); err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}

	chunks := contractCorpus()

	if err := store.Ingest(ctx, chunks); err != nil {
		t.Fatalf("first Ingest: %v", err)
	}
	firstCount := hybridPointCount(t, store)
	if firstCount != uint64(len(chunks)) {
		t.Fatalf("after first ingest: %d points, want %d (one per chunk)", firstCount, len(chunks))
	}

	if err := store.Ingest(ctx, chunks); err != nil {
		t.Fatalf("second Ingest: %v", err)
	}
	secondCount := hybridPointCount(t, store)

	t.Logf("point count after ingest #1: %d, after ingest #2: %d", firstCount, secondCount)
	if secondCount != firstCount {
		t.Fatalf("re-ingesting the same corpus changed the point count: %d -> %d; ingest is not idempotent",
			firstCount, secondCount)
	}
}

func hybridPointCount(t *testing.T, store *HybridStore) uint64 {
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
