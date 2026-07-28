package rag

import (
	"context"
	"errors"
	"math"
	"testing"
)

// stubRetriever is a network-free Retriever whose results are configured per
// query up front, so Evaluate's tests can assert on HitRateAtK and MRR
// without depending on any real scoring.
type stubRetriever struct {
	results map[string][]string // query -> chunk IDs, best first
	err     error
}

func (s *stubRetriever) Retrieve(_ context.Context, query string, topK int) ([]Result, error) {
	if s.err != nil {
		return nil, s.err
	}
	ids := s.results[query]
	if topK < len(ids) {
		ids = ids[:topK]
	}
	out := make([]Result, len(ids))
	for i, id := range ids {
		out[i] = Result{Chunk: Chunk{ID: id}}
	}
	return out, nil
}

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestEvaluate_HitRateAtK(t *testing.T) {
	ctx := context.Background()

	t.Run("always hits", func(t *testing.T) {
		r := &stubRetriever{results: map[string][]string{
			"q1": {"a", "x"},
			"q2": {"b", "y"},
		}}
		cases := []GoldenCase{
			{Query: "q1", RelevantIDs: []string{"a"}},
			{Query: "q2", RelevantIDs: []string{"b"}},
		}
		m, err := Evaluate(ctx, r, cases, 2)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if !almostEqual(m.HitRateAtK, 1.0) {
			t.Errorf("HitRateAtK = %v, want 1.0", m.HitRateAtK)
		}
	})

	t.Run("never hits", func(t *testing.T) {
		r := &stubRetriever{results: map[string][]string{
			"q1": {"x", "y"},
			"q2": {"z"},
		}}
		cases := []GoldenCase{
			{Query: "q1", RelevantIDs: []string{"a"}},
			{Query: "q2", RelevantIDs: []string{"b"}},
		}
		m, err := Evaluate(ctx, r, cases, 2)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if !almostEqual(m.HitRateAtK, 0.0) {
			t.Errorf("HitRateAtK = %v, want 0.0", m.HitRateAtK)
		}
	})

	t.Run("half hits", func(t *testing.T) {
		r := &stubRetriever{results: map[string][]string{
			"q1": {"a"},
			"q2": {"z"},
		}}
		cases := []GoldenCase{
			{Query: "q1", RelevantIDs: []string{"a"}},
			{Query: "q2", RelevantIDs: []string{"b"}},
		}
		m, err := Evaluate(ctx, r, cases, 2)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if !almostEqual(m.HitRateAtK, 0.5) {
			t.Errorf("HitRateAtK = %v, want 0.5", m.HitRateAtK)
		}
	})
}

// TestEvaluate_MRR checks each rank position in isolation (one case per
// Evaluate call) so a wrong reciprocal-rank computation at one rank can't
// hide behind an average that happens to come out close to some other case.
func TestEvaluate_MRR(t *testing.T) {
	ctx := context.Background()
	r := &stubRetriever{results: map[string][]string{
		"first":  {"a", "x", "y"}, // relevant chunk at rank 1
		"second": {"x", "a", "y"}, // relevant chunk at rank 2
		"third":  {"x", "y", "a"}, // relevant chunk at rank 3
		"absent": {"x", "y", "z"}, // relevant chunk not returned at all
	}}
	cases := []GoldenCase{
		{Query: "first", RelevantIDs: []string{"a"}},
		{Query: "second", RelevantIDs: []string{"a"}},
		{Query: "third", RelevantIDs: []string{"a"}},
		{Query: "absent", RelevantIDs: []string{"a"}},
	}

	want := map[string]float64{"first": 1.0, "second": 0.5, "third": 1.0 / 3.0, "absent": 0.0}
	for _, c := range cases {
		m, err := Evaluate(ctx, r, []GoldenCase{c}, 3)
		if err != nil {
			t.Fatalf("Evaluate(%q): %v", c.Query, err)
		}
		if !almostEqual(m.MRR, want[c.Query]) {
			t.Errorf("Evaluate(%q).MRR = %v, want %v", c.Query, m.MRR, want[c.Query])
		}
	}
}

func TestEvaluate_KLargerThanResultsDoesNotPanic(t *testing.T) {
	r := &stubRetriever{results: map[string][]string{"q": {"a"}}} // only 1 result
	cases := []GoldenCase{{Query: "q", RelevantIDs: []string{"a"}}}
	m, err := Evaluate(context.Background(), r, cases, 50) // k way beyond len(results)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !almostEqual(m.HitRateAtK, 1.0) || !almostEqual(m.MRR, 1.0) {
		t.Errorf("Evaluate with k > len(results) = %+v, want HitRateAtK=1 MRR=1", m)
	}
}

func TestEvaluate_CaseWithoutRelevantIDsIsValidationError(t *testing.T) {
	r := &stubRetriever{results: map[string][]string{"q": {"a"}}}
	cases := []GoldenCase{
		{Query: "q", RelevantIDs: nil},
	}
	if _, err := Evaluate(context.Background(), r, cases, 5); err == nil {
		t.Fatal("Evaluate with an empty RelevantIDs case = nil error, want an error " +
			"(a golden case with no answer key must fail loudly, not silently inflate the metric)")
	}
}

func TestEvaluate_EmptyCasesReturnsZeroNWithoutError(t *testing.T) {
	r := &stubRetriever{}
	m, err := Evaluate(context.Background(), r, nil, 5)
	if err != nil {
		t.Fatalf("Evaluate(nil cases): %v", err)
	}
	if m.N != 0 {
		t.Errorf("N = %d, want 0", m.N)
	}
	if m.HitRateAtK != 0 || m.MRR != 0 {
		t.Errorf("Metrics = %+v, want zero value (no division by zero)", m)
	}
}

func TestEvaluate_KNotPositiveIsError(t *testing.T) {
	r := &stubRetriever{results: map[string][]string{"q": {"a"}}}
	cases := []GoldenCase{{Query: "q", RelevantIDs: []string{"a"}}}
	for _, k := range []int{0, -1} {
		if _, err := Evaluate(context.Background(), r, cases, k); err == nil {
			t.Errorf("Evaluate(k=%d) = nil error, want an error", k)
		}
	}
}

func TestEvaluate_RetrieveErrorPropagates(t *testing.T) {
	wantErr := errors.New("boom")
	r := &stubRetriever{err: wantErr}
	cases := []GoldenCase{{Query: "q", RelevantIDs: []string{"a"}}}
	_, err := Evaluate(context.Background(), r, cases, 3)
	if err == nil || !errors.Is(err, wantErr) {
		t.Fatalf("Evaluate error = %v, want an error wrapping %v", err, wantErr)
	}
}

func TestEvaluate_N(t *testing.T) {
	r := &stubRetriever{results: map[string][]string{"q1": {"a"}, "q2": {"b"}, "q3": {"c"}}}
	cases := []GoldenCase{
		{Query: "q1", RelevantIDs: []string{"a"}},
		{Query: "q2", RelevantIDs: []string{"b"}},
		{Query: "q3", RelevantIDs: []string{"c"}},
	}
	m, err := Evaluate(context.Background(), r, cases, 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if m.N != 3 {
		t.Errorf("N = %d, want 3", m.N)
	}
}
