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

// contractCorpus and RetrieverContract itself moved to contract.go (a
// regular, non-_test.go file) so that a Retriever implementation living in a
// different package — Lab 05 Exercício 4's pgvector solution — can import
// this package and call rag.RetrieverContract from its own _test.go file.
// _test.go files are never compiled into the archive other packages import,
// exported or not, so leaving RetrieverContract here would make it
// unreachable from outside this package despite being exported. See
// contract.go's doc comment on RetrieverContract for the full reasoning.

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
