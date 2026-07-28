package rag

import (
	"context"
	"errors"
	"iter"
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/model"
)

// fakeLLM is a deterministic, network-free model.LLM: respond computes the
// (response, error) pair from the request that would have been sent, so
// tests can both control what "the model" answers and assert on what was
// asked (e.g. how many candidates a batched prompt actually contained).
type fakeLLM struct {
	respond func(req *model.LLMRequest) (*model.LLMResponse, error)
}

func (f *fakeLLM) Name() string { return "fake-llm" }

func (f *fakeLLM) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		resp, err := f.respond(req)
		yield(resp, err)
	}
}

// fakeLLMText builds a fakeLLM that always answers with text, ignoring the
// request.
func fakeLLMText(text string) *fakeLLM {
	return &fakeLLM{
		respond: func(*model.LLMRequest) (*model.LLMResponse, error) {
			return &model.LLMResponse{Content: genai.NewContentFromText(text, genai.RoleModel)}, nil
		},
	}
}

// rerankCandidates returns 4 distinct Results in descending-score order, the
// fixture every llmReranker test below reorders.
func rerankCandidates() []Result {
	return []Result{
		{Chunk: Chunk{ID: "a"}, Score: 0.9},
		{Chunk: Chunk{ID: "b"}, Score: 0.8},
		{Chunk: Chunk{ID: "c"}, Score: 0.7},
		{Chunk: Chunk{ID: "d"}, Score: 0.6},
	}
}

func idsOf(results []Result) []string {
	ids := make([]string, len(results))
	for i, r := range results {
		ids[i] = r.Chunk.ID
	}
	return ids
}

func TestLLMReranker_ValidPermutation_ReordersAndAssignsDescendingScore(t *testing.T) {
	in := rerankCandidates() // a, b, c, d
	m := fakeLLMText("[1,0,3,2]")
	rr := NewLLMReranker(m, 10)

	out, err := rr.Rerank(context.Background(), "query", in, 4)
	if err != nil {
		t.Fatalf("Rerank: %v", err)
	}

	wantIDs := []string{"b", "a", "d", "c"}
	if got := idsOf(out); !equalStrings(got, wantIDs) {
		t.Fatalf("Rerank order = %v, want %v", got, wantIDs)
	}
	for i := 1; i < len(out); i++ {
		if out[i].Score >= out[i-1].Score {
			t.Fatalf("Rerank scores not strictly descending: out[%d].Score=%v >= out[%d].Score=%v",
				i, out[i].Score, i-1, out[i-1].Score)
		}
	}
}

func TestLLMReranker_TopKTruncatesAfterReordering(t *testing.T) {
	in := rerankCandidates()
	m := fakeLLMText("[3,2,1,0]") // reverse: d, c, b, a
	rr := NewLLMReranker(m, 10)

	out, err := rr.Rerank(context.Background(), "query", in, 2)
	if err != nil {
		t.Fatalf("Rerank: %v", err)
	}
	if want := []string{"d", "c"}; !equalStrings(idsOf(out), want) {
		t.Fatalf("Rerank(topK=2) = %v, want %v", idsOf(out), want)
	}
}

func TestLLMReranker_MalformedOutput(t *testing.T) {
	in := rerankCandidates() // n=4
	tests := []struct {
		name       string
		text       string
		wantErrSub string
	}{
		{name: "out-of-range index", text: "[0,1,2,4]", wantErrSub: "out-of-range index 4"},
		{name: "duplicate index", text: "[0,0,2,3]", wantErrSub: "duplicate index 0"},
		{name: "incomplete: too short", text: "[0,1,2]", wantErrSub: "incomplete permutation"},
		{name: "incomplete: too long", text: "[0,1,2,3,0]", wantErrSub: "incomplete permutation"},
		{name: "not JSON at all", text: "the model rambles instead of answering", wantErrSub: "parse permutation JSON"},
		{name: "JSON but not an int array", text: `{"order":[0,1,2,3]}`, wantErrSub: "parse permutation JSON"},
		{name: "empty text content", text: "", wantErrSub: "model returned no text content"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := fakeLLMText(tt.text)
			rr := NewLLMReranker(m, 10)

			_, err := rr.Rerank(context.Background(), "query", in, 4)
			if err == nil {
				t.Fatalf("Rerank() = nil error, want an error containing %q", tt.wantErrSub)
			}
			if !strings.Contains(err.Error(), tt.wantErrSub) {
				t.Errorf("Rerank() error = %q, want it to contain %q", err.Error(), tt.wantErrSub)
			}
		})
	}
}

func TestLLMReranker_NilContentIsAnError(t *testing.T) {
	m := &fakeLLM{respond: func(*model.LLMRequest) (*model.LLMResponse, error) {
		return &model.LLMResponse{Content: nil}, nil
	}}
	rr := NewLLMReranker(m, 10)

	_, err := rr.Rerank(context.Background(), "query", rerankCandidates(), 4)
	if err == nil || !strings.Contains(err.Error(), "model returned no content") {
		t.Fatalf("Rerank() error = %v, want it to contain %q", err, "model returned no content")
	}
}

func TestLLMReranker_TransportErrorPropagates(t *testing.T) {
	wantErr := errors.New("boom: rate limited")
	m := &fakeLLM{respond: func(*model.LLMRequest) (*model.LLMResponse, error) {
		return nil, wantErr
	}}
	rr := NewLLMReranker(m, 10)

	_, err := rr.Rerank(context.Background(), "query", rerankCandidates(), 4)
	if err == nil || !errors.Is(err, wantErr) {
		t.Fatalf("Rerank() error = %v, want it to wrap %v", err, wantErr)
	}
}

// TestLLMReranker_BatchCapsPromptSizeAndPreservesTail proves NewLLMReranker's
// batch policy end to end: with 5 candidates and batch=3, only the first 3
// (already the base Retriever's best 3, by construction) are sent to the
// model — the prompt names N=3, not N=5 — and the last 2 keep their original
// relative order, appended after the reranked head.
func TestLLMReranker_BatchCapsPromptSizeAndPreservesTail(t *testing.T) {
	in := []Result{
		{Chunk: Chunk{ID: "a", Text: "restart the ingest pod when the queue backs up"}, Score: 0.95},
		{Chunk: Chunk{ID: "b", Text: "check disk pressure before scaling out"}, Score: 0.90},
		{Chunk: Chunk{ID: "c", Text: "rotate the TLS certificate before it expires"}, Score: 0.85},
		{Chunk: Chunk{ID: "d", Text: "revoke unused API keys after ninety days"}, Score: 0.80},    // beyond batch
		{Chunk: Chunk{ID: "e", Text: "scale the consumer group to twelve replicas"}, Score: 0.75}, // beyond batch
	}

	var gotPrompt string
	m := &fakeLLM{respond: func(req *model.LLMRequest) (*model.LLMResponse, error) {
		gotPrompt = req.Contents[0].Parts[0].Text
		return &model.LLMResponse{Content: genai.NewContentFromText("[2,1,0]", genai.RoleModel)}, nil
	}}
	rr := NewLLMReranker(m, 3)

	out, err := rr.Rerank(context.Background(), "query", in, 5)
	if err != nil {
		t.Fatalf("Rerank: %v", err)
	}

	if !strings.Contains(gotPrompt, "N=3") {
		t.Errorf("prompt sent to the model = %q, want it to mention N=3 (batch cap), not N=5", gotPrompt)
	}
	if strings.Contains(gotPrompt, in[3].Chunk.Text) || strings.Contains(gotPrompt, in[4].Chunk.Text) {
		t.Errorf("prompt sent to the model contained a candidate beyond batch=3: %q", gotPrompt)
	}

	wantIDs := []string{"c", "b", "a", "d", "e"} // head reversed, tail preserved in order
	if got := idsOf(out); !equalStrings(got, wantIDs) {
		t.Fatalf("Rerank order = %v, want %v", got, wantIDs)
	}
}

// --- RerankingRetriever ---

// recordingRetriever is a fake base Retriever that records the topK it was
// last asked for and returns up to that many of a fixed, descending-score
// result set — enough to prove RerankingRetriever's over-fetch behavior
// without any embedding or network call.
type recordingRetriever struct {
	results []Result
	gotTopK int
}

func (r *recordingRetriever) Retrieve(_ context.Context, query string, topK int) ([]Result, error) {
	if topK <= 0 {
		return nil, errors.New("topK must be > 0")
	}
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("query must not be empty")
	}
	r.gotTopK = topK
	n := topK
	if n > len(r.results) {
		n = len(r.results)
	}
	return r.results[:n], nil
}

func tenDescendingResults() []Result {
	results := make([]Result, 10)
	for i := range results {
		results[i] = Result{Chunk: Chunk{ID: string(rune('a' + i))}, Score: float32(10 - i)}
	}
	return results
}

// identityReranker returns its input unchanged, truncated to topK. It is
// the vehicle for RetrieverContract (Step 2 of the brief): a Reranker that
// never reorders lets the contract battery exercise RerankingRetriever's OWN
// behavior (over-fetch, trim, error propagation) without also depending on
// a real or fake LLM judging relevance correctly.
type identityReranker struct{}

func (identityReranker) Name() string { return "identity" }

func (identityReranker) Rerank(_ context.Context, _ string, in []Result, topK int) ([]Result, error) {
	if topK > len(in) {
		topK = len(in)
	}
	return in[:topK], nil
}

// errorReranker always fails, for exercising RerankingRetriever's
// degrade-to-base-ordering policy.
type errorReranker struct{ err error }

func (errorReranker) Name() string { return "error" }

func (r errorReranker) Rerank(context.Context, string, []Result, int) ([]Result, error) {
	return nil, r.err
}

func TestRerankingRetriever_OverFetchesFromBase(t *testing.T) {
	base := &recordingRetriever{results: tenDescendingResults()}
	r := NewRerankingRetriever(base, identityReranker{}, 7)

	out, err := r.Retrieve(context.Background(), "query", 3)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if base.gotTopK != 7 {
		t.Errorf("base.Retrieve was asked for topK=%d, want overFetch=7", base.gotTopK)
	}
	if len(out) != 3 {
		t.Errorf("Retrieve returned %d results, want topK=3", len(out))
	}
}

func TestRerankingRetriever_OverFetchClampsUpToTopK(t *testing.T) {
	// overFetch (1) is smaller than topK (3): asking the base for fewer
	// candidates than the caller wants returned would silently starve the
	// reranker, so overFetch must be clamped up to at least topK.
	base := &recordingRetriever{results: tenDescendingResults()}
	r := NewRerankingRetriever(base, identityReranker{}, 1)

	if _, err := r.Retrieve(context.Background(), "query", 3); err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if base.gotTopK != 3 {
		t.Errorf("base.Retrieve was asked for topK=%d, want max(overFetch,topK)=3", base.gotTopK)
	}
}

func TestRerankingRetriever_TopKRespectedAndOrdered(t *testing.T) {
	base := &recordingRetriever{results: tenDescendingResults()}
	r := NewRerankingRetriever(base, identityReranker{}, 10)

	out, err := r.Retrieve(context.Background(), "query", 4)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if len(out) != 4 {
		t.Fatalf("Retrieve returned %d results, want topK=4", len(out))
	}
	for i := 1; i < len(out); i++ {
		if out[i].Score > out[i-1].Score {
			t.Fatalf("results not sorted by descending score: out[%d].Score=%v > out[%d].Score=%v",
				i, out[i].Score, i-1, out[i-1].Score)
		}
	}
}

// TestRerankingRetriever_DegradesToBaseOrderingOnRerankerError is the test
// the NewRerankingRetriever doc comment promises: when rr fails, Retrieve
// must NOT propagate the error — it must return base's own topK results,
// unmodified.
func TestRerankingRetriever_DegradesToBaseOrderingOnRerankerError(t *testing.T) {
	base := &recordingRetriever{results: tenDescendingResults()}
	rr := errorReranker{err: errors.New("llm reranker: simulated outage")}
	r := NewRerankingRetriever(base, rr, 10)

	out, err := r.Retrieve(context.Background(), "query", 3)
	if err != nil {
		t.Fatalf("Retrieve returned an error, want a degrade to the base ordering: %v", err)
	}
	want := base.results[:3]
	if got := idsOf(out); !equalStrings(got, idsOf(want)) {
		t.Fatalf("Retrieve (degraded) = %v, want base's unmodified top 3 = %v", got, idsOf(want))
	}
	for i, r := range out {
		if r.Score != want[i].Score {
			t.Errorf("Retrieve (degraded) result %d Score = %v, want base's original Score %v",
				i, r.Score, want[i].Score)
		}
	}
}

func TestRerankingRetriever_TopKLessOrEqualZeroIsAnError(t *testing.T) {
	base := &recordingRetriever{results: tenDescendingResults()}
	r := NewRerankingRetriever(base, identityReranker{}, 5)

	for _, topK := range []int{0, -1} {
		if _, err := r.Retrieve(context.Background(), "query", topK); err == nil {
			t.Errorf("Retrieve(topK=%d) = nil error, want an error", topK)
		}
	}
}

// TestRerankingRetriever_Contract is Step 2's required run: if
// NewRerankingRetriever(sliceRetriever, identityReranker{}, 3) breaks
// RetrieverContract, it is not a valid Retriever.
func TestRerankingRetriever_Contract(t *testing.T) {
	RetrieverContract(t, func(chunks []Chunk) Retriever {
		base, err := NewSliceRetriever(context.Background(), newFakeEmbedder(16), chunks)
		if err != nil {
			t.Fatalf("NewSliceRetriever: %v", err)
		}
		return NewRerankingRetriever(base, identityReranker{}, 3)
	})
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
