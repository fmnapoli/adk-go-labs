package rag

import (
	"context"
	"testing"
)

// contractCorpus is the fixed corpus every RetrieverContract run shares.
// Each chunk's text is distinct in both topic and wording so a deterministic
// embedder never accidentally ties two chunks together, which would make the
// ordering and exact-match assertions flaky in a way that has nothing to do
// with whether the Retriever under test is correct.
func contractCorpus() []Chunk {
	return []Chunk{
		{ID: "runbooks#0", DocID: "runbooks", Title: "Runbooks", Section: "Ingest", Text: "restart the ingest pod when the queue backs up", Source: "runbooks.md"},
		{ID: "runbooks#1", DocID: "runbooks", Title: "Runbooks", Section: "Scaling", Text: "check disk pressure on the node before scaling out", Source: "runbooks.md"},
		{ID: "security#0", DocID: "security", Title: "Security", Section: "TLS", Text: "rotate the TLS certificate before it expires", Source: "security.md"},
		{ID: "security#1", DocID: "security", Title: "Security", Section: "Access", Text: "revoke API keys that have not been used in ninety days", Source: "security.md"},
	}
}

// RetrieverContract runs the same battery against any Retriever
// implementation, given a constructor over a fixed chunk slice. Every
// backend — the in-memory sliceRetriever, the Qdrant-backed store, and the
// pgvector exercise a learner writes later — has to pass this unmodified:
// it is what turns "is this a valid Retriever" into a testable question
// instead of a matter of opinion.
//
// This lives in a regular (non-_test.go) file, not next to
// TestSliceRetriever_Contract in retriever_test.go, on purpose:
// go test/go vet/go build never compile a package's _test.go files into the
// archive that OTHER packages import, so a RetrieverContract defined in a
// _test.go file would be invisible to Exercício 4's pgvector package (a
// different package/directory that needs to call rag.RetrieverContract from
// its own _test.go file) even though the symbol is exported. Keeping it here
// is what makes "any backend can prove itself against the same contract,
// including one written later in a different package" literally true rather
// than aspirational.
//
// newRetriever is expected to fail the enclosing test (via t.Fatal, from a
// *testing.T captured in the closure) if construction itself fails; its
// signature has no error return so contract subtests can call it freely.
func RetrieverContract(t *testing.T, newRetriever func([]Chunk) Retriever) {
	t.Helper()
	ctx := context.Background()
	corpus := contractCorpus()

	// Constructed once, outside every t.Run below, on purpose: newRetriever
	// closes over the *testing.T passed to RetrieverContract, not the
	// per-subtest one t.Run hands to its func(t *testing.T). Calling a
	// method that can fail the test (t.Fatal, t.Skip, ...) from inside
	// newRetriever while a subtest is running panics with "subtest may have
	// called FailNow on a parent test" — Go's testing package does not allow
	// a parent test to be failed from a running child. Building the
	// Retriever up front, before any subtest starts, sidesteps that
	// entirely, and also means backends that ingest over the network (the
	// Qdrant-backed one) only pay that cost once per contract run instead of
	// once per assertion.
	r := newRetriever(corpus)

	t.Run("topK is respected", func(t *testing.T) {
		results, err := r.Retrieve(ctx, "restart the ingest pod", 2)
		if err != nil {
			t.Fatalf("Retrieve: %v", err)
		}
		if len(results) > 2 {
			t.Fatalf("got %d results, want <= 2 (topK)", len(results))
		}
	})

	t.Run("results are ordered by descending score", func(t *testing.T) {
		results, err := r.Retrieve(ctx, "restart the ingest pod", len(corpus))
		if err != nil {
			t.Fatalf("Retrieve: %v", err)
		}
		for i := 1; i < len(results); i++ {
			if results[i].Score > results[i-1].Score {
				t.Fatalf("results not sorted by descending score: result[%d].Score=%v > result[%d].Score=%v",
					i, results[i].Score, i-1, results[i-1].Score)
			}
		}
	})

	t.Run("topK larger than the corpus returns everything, no error", func(t *testing.T) {
		results, err := r.Retrieve(ctx, "certificate rotation", len(corpus)*10)
		if err != nil {
			t.Fatalf("Retrieve: %v", err)
		}
		if len(results) != len(corpus) {
			t.Fatalf("got %d results, want %d (the whole corpus)", len(results), len(corpus))
		}
	})

	t.Run("partial topK returns the best K, not merely a sorted K", func(t *testing.T) {
		// This is the subtest that catches a Retriever which sorts correctly
		// but truncates from the wrong end (e.g. an inverted ORDER BY paired
		// with a real LIMIT in a pgvector implementation): every other
		// subtest here either doesn't bound topK below len(corpus), or only
		// checks the returned count/order, so the truncation branch of a
		// buggy implementation could return the worst K, sorted descending
		// among themselves, and still pass.
		//
		// The check: whatever a full, untruncated retrieval ranks 1..k must
		// be exactly what a topK=k retrieval returns, in the same order.
		// That's "the returned set for topK=k is a prefix of the topK=N
		// ranking" — true for any correct implementation regardless of its
		// scoring function, so this doesn't assume cosine similarity or any
		// particular score values.
		//
		// Ties: contractCorpus's own doc comment already establishes that
		// its four chunks are deliberately distinct in topic and wording so
		// a deterministic embedder never ties two of them together. With
		// fakeEmbedder that means two independent PRNG-derived float32
		// vectors would have to collide exactly, which is astronomically
		// unlikely — so this assertion compares chunk IDs and order
		// directly rather than building tie-tolerant "score >= boundary"
		// logic. If a real tie ever did occur here, among 4 clearly
		// distinct chunks, that would itself be worth investigating rather
		// than being expected fixture noise.
		const k = 2 // strictly less than len(corpus) (4), so truncation runs
		if k >= len(corpus) {
			t.Fatalf("test bug: k=%d must be < len(corpus)=%d", k, len(corpus))
		}

		full, err := r.Retrieve(ctx, "restart the ingest pod", len(corpus))
		if err != nil {
			t.Fatalf("Retrieve(topK=%d): %v", len(corpus), err)
		}
		if len(full) != len(corpus) {
			t.Fatalf("Retrieve(topK=%d) returned %d results, want %d", len(corpus), len(full), len(corpus))
		}

		partial, err := r.Retrieve(ctx, "restart the ingest pod", k)
		if err != nil {
			t.Fatalf("Retrieve(topK=%d): %v", k, err)
		}
		if len(partial) != k {
			t.Fatalf("Retrieve(topK=%d) returned %d results, want %d", k, len(partial), k)
		}

		for i, res := range partial {
			if res.Chunk.ID != full[i].Chunk.ID {
				t.Errorf("Retrieve(topK=%d)[%d] = %q, want %q (rank %d of the full ranking): "+
					"partial topK did not return the best K results",
					k, i, res.Chunk.ID, full[i].Chunk.ID, i)
			}
		}
	})

	t.Run("topK <= 0 is an error", func(t *testing.T) {
		for _, topK := range []int{0, -1} {
			if _, err := r.Retrieve(ctx, "restart the ingest pod", topK); err == nil {
				t.Errorf("Retrieve(topK=%d) = nil error, want an error", topK)
			}
		}
	})

	t.Run("empty query is an error", func(t *testing.T) {
		for _, q := range []string{"", "   ", "\t\n"} {
			if _, err := r.Retrieve(ctx, q, 3); err == nil {
				t.Errorf("Retrieve(query=%q) = nil error, want an error", q)
			}
		}
	})

	t.Run("every returned chunk exists in the ingested corpus", func(t *testing.T) {
		results, err := r.Retrieve(ctx, "disk pressure node scaling", len(corpus))
		if err != nil {
			t.Fatalf("Retrieve: %v", err)
		}
		known := make(map[string]Chunk, len(corpus))
		for _, c := range corpus {
			known[c.ID] = c
		}
		for _, res := range results {
			want, ok := known[res.Chunk.ID]
			if !ok {
				t.Fatalf("Retrieve returned chunk ID %q, which is not in the ingested corpus (invented result)", res.Chunk.ID)
			}
			if res.Chunk.Text != want.Text {
				t.Errorf("chunk %q: Text = %q, want %q", res.Chunk.ID, res.Chunk.Text, want.Text)
			}
		}
	})

	t.Run("the exact text of a chunk ranks that chunk first", func(t *testing.T) {
		for _, c := range corpus {
			results, err := r.Retrieve(ctx, c.Text, len(corpus))
			if err != nil {
				t.Fatalf("Retrieve(%q): %v", c.Text, err)
			}
			if len(results) == 0 {
				t.Fatalf("Retrieve(%q): no results", c.Text)
			}
			if results[0].Chunk.ID != c.ID {
				t.Errorf("Retrieve(%q): top result = %q, want %q", c.Text, results[0].Chunk.ID, c.ID)
			}
		}
	})
}
