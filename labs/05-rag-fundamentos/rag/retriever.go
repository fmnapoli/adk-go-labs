package rag

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Result is one hit, with the score the backend reported. Scores are only
// comparable within a single backend and metric.
type Result struct {
	Chunk Chunk
	Score float32
}

// Retriever is the lab's own abstraction — the ADK Go has none. Everything
// downstream (the function tool, Lab 12's hybrid search, Lab 19) depends only
// on this, which is what makes the pgvector exercise a drop-in swap.
type Retriever interface {
	Retrieve(ctx context.Context, query string, topK int) ([]Result, error)
}

// Ingester is implemented by backends that can be populated. Kept separate
// from Retriever: reading and writing have different lifecycles, and Lab 19
// only ever writes.
type Ingester interface {
	EnsureCollection(ctx context.Context) error
	Ingest(ctx context.Context, chunks []Chunk) error
}

// cosine returns the cosine similarity of a and b, in [-1, 1] for non-zero
// vectors of matching length. It returns an error rather than propagating a
// silent NaN: a length mismatch or a zero vector (which has no direction, so
// "similarity" is undefined) is always a bug in the caller, and a NaN score
// would otherwise sort unpredictably and corrupt every result after it.
func cosine(a, b []float32) (float32, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("rag: cosine: vector length mismatch (%d vs %d)", len(a), len(b))
	}
	var dot, normA, normB float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}
	if normA == 0 || normB == 0 {
		return 0, fmt.Errorf("rag: cosine: zero vector has no direction")
	}
	return float32(dot / (math.Sqrt(normA) * math.Sqrt(normB))), nil
}

// sliceRetriever is an in-memory Retriever over a fixed slice of Chunk,
// scored by cosine similarity against embeddings computed once at
// construction. It is a real fallback for when Qdrant isn't up, and it is
// the vehicle RetrieverContract uses to exercise the contract itself in
// tests that must not touch the network.
type sliceRetriever struct {
	emb    Embedder
	chunks []Chunk
	vecs   [][]float32
}

// NewSliceRetriever embeds every chunk's text with emb once, up front, and
// returns a Retriever that scores queries against those vectors by cosine
// similarity. Retrieve only ever embeds the query, not the corpus.
func NewSliceRetriever(ctx context.Context, emb Embedder, chunks []Chunk) (Retriever, error) {
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	vecs, err := emb.EmbedDocuments(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("rag: embed corpus for slice retriever: %w", err)
	}
	if len(vecs) != len(chunks) {
		return nil, fmt.Errorf("rag: embed corpus for slice retriever: got %d vectors for %d chunks",
			len(vecs), len(chunks))
	}
	return &sliceRetriever{emb: emb, chunks: chunks, vecs: vecs}, nil
}

func (r *sliceRetriever) Retrieve(ctx context.Context, query string, topK int) ([]Result, error) {
	if topK <= 0 {
		return nil, fmt.Errorf("rag: topK must be > 0, got %d", topK)
	}
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("rag: query must not be empty")
	}

	qvec, err := r.emb.EmbedQuery(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("rag: embed query: %w", err)
	}

	results := make([]Result, 0, len(r.chunks))
	for i, c := range r.chunks {
		score, err := cosine(qvec, r.vecs[i])
		if err != nil {
			return nil, fmt.Errorf("rag: score chunk %q: %w", c.ID, err)
		}
		results = append(results, Result{Chunk: c, Score: score})
	}

	sort.Slice(results, func(i, j int) bool { return results[i].Score > results[j].Score })

	if topK > len(results) {
		topK = len(results)
	}
	return results[:topK], nil
}
