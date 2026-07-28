package rag

import (
	"context"
	"hash/fnv"
	"math"
	"math/rand"
	"testing"
)

// fakeEmbedder is a deterministic, network-free Embedder for tests: the same
// text always hashes to the same vector, and different text (overwhelmingly
// likely) hashes to a different one. That's exactly what RetrieverContract
// needs to check ranking and exact-match behavior without calling a real
// embeddings API.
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

// vector derives a deterministic pseudo-embedding from text: it hashes text
// with FNV-1a and uses the hash to seed a PRNG, so identical text always
// produces the identical vector and unrelated text produces an unrelated
// one — deterministic and network-free, which is all the contract needs.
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
		// Ties: contractCorpus's own doc comment establishes that its four
		// chunks are deliberately distinct in topic and wording so a
		// deterministic embedder never ties two of them together. With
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

func TestSliceRetriever_Contract(t *testing.T) {
	RetrieverContract(t, func(chunks []Chunk) Retriever {
		r, err := NewSliceRetriever(context.Background(), newFakeEmbedder(16), chunks)
		if err != nil {
			t.Fatalf("NewSliceRetriever: %v", err)
		}
		return r
	})
}

func TestCosine(t *testing.T) {
	tests := []struct {
		name    string
		a, b    []float32
		want    float32
		wantErr bool
	}{
		{name: "identical vectors", a: []float32{1, 2, 3}, b: []float32{1, 2, 3}, want: 1},
		{name: "orthogonal vectors", a: []float32{1, 0}, b: []float32{0, 1}, want: 0},
		{name: "opposite vectors", a: []float32{1, 2}, b: []float32{-1, -2}, want: -1},
		{name: "length mismatch is an error", a: []float32{1, 2}, b: []float32{1, 2, 3}, wantErr: true},
		{name: "zero vector is an error, not NaN", a: []float32{0, 0}, b: []float32{1, 2}, wantErr: true},
		{name: "both zero vectors is an error, not NaN", a: []float32{0, 0}, b: []float32{0, 0}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := cosine(tt.a, tt.b)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("cosine() = %v, nil error, want an error", got)
				}
				if math.IsNaN(float64(got)) {
					t.Fatalf("cosine() = NaN on error path, want the zero value")
				}
				return
			}
			if err != nil {
				t.Fatalf("cosine() error = %v, want nil", err)
			}
			if diff := math.Abs(float64(got - tt.want)); diff > 1e-6 {
				t.Errorf("cosine() = %v, want %v", got, tt.want)
			}
		})
	}
}
