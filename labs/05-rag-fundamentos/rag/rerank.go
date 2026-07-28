package rag

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/model"
)

// defaultRerankBatch is used by NewLLMReranker when batch <= 0.
const defaultRerankBatch = 10

// Reranker reorders retrieval candidates by a finer-grained relevance signal
// than a base Retriever's own scoring — typically an LLM call over the
// actual candidate text, which a vector or keyword score can only
// approximate.
//
// Reranker is kept separate from Retriever, rather than folded into another
// HybridStore method, for two reasons: it composes with ANY Retriever
// backend (dense, hybrid, the pgvector exercise, ...) instead of being tied
// to one, and it lets a lab measure retrieval and reranking as two
// independent stages — Evaluate run once against the base Retriever, once
// against the same Retriever wrapped in a RerankingRetriever — instead of
// only ever seeing their combined effect.
type Reranker interface {
	Name() string
	// Rerank returns up to topK of in, reordered by relevance to query,
	// best first. Implementations only ever reorder/subset the exact Result
	// values already present in in — they never fabricate a Result for a
	// chunk that was not already a candidate. The returned Results' Score
	// is implementation-defined (see NewLLMReranker) and is NOT guaranteed
	// to be comparable to in's original scores; only the ORDER is the
	// contract.
	Rerank(ctx context.Context, query string, in []Result, topK int) ([]Result, error)
}

// llmReranker implements Reranker by asking model for a full permutation of
// candidate indices, best-first, as structured JSON output.
type llmReranker struct {
	model model.LLM
	batch int
}

// NewLLMReranker builds a Reranker backed by m. batch caps how many
// candidates are sent to the model in a single request: if Rerank is called
// with more than batch candidates, only the first batch — already the base
// Retriever's best-ranked, since RerankingRetriever always calls Rerank with
// a Retriever-ordered slice — are sent to the model for reordering; the
// remainder keep their original relative order and are appended after the
// reranked head. This bounds one request's prompt size and permutation
// length regardless of how large an upstream over-fetch is, at the cost of
// never letting the model promote a candidate ranked below batch ahead of
// one ranked above it. batch <= 0 is replaced with defaultRerankBatch rather
// than rejected: a caller-supplied zero is far more likely to be "I didn't
// think about this knob" than "rerank nothing", and refusing to construct a
// Reranker over it would be a worse failure mode than a sane default.
//
// Malformed model output policy: a model asked to return a permutation of
// N indices will, in practice, sometimes return an index outside [0, N), a
// repeated index, or a short/long list. Rerank treats every one of those as
// a request-level failure and returns a non-nil error describing which
// check failed (out-of-range index, duplicate index, or a
// wrong-length/"incomplete" permutation) — it does NOT silently substitute a
// partial or best-effort ordering. Silently accepting a partial permutation
// would hide exactly the failure mode this package's tests are supposed to
// catch (see rerank_test.go for all three malformed shapes, plus valid
// input). Callers that want reranking to degrade gracefully on that error
// instead of failing outright should use RerankingRetriever, whose OWN
// documented policy is to fall back to the base ordering when Rerank
// returns any error — including this one.
func NewLLMReranker(m model.LLM, batch int) Reranker {
	if batch <= 0 {
		batch = defaultRerankBatch
	}
	return &llmReranker{model: m, batch: batch}
}

func (r *llmReranker) Name() string { return "llm-rerank" }

// Rerank implements Reranker. See the NewLLMReranker doc comment for the
// batching and malformed-output policies.
//
// The returned Results carry a synthetic, strictly descending Score derived
// from final rank position (len(full)-i for the i-th result), not a
// calibrated relevance probability and not in.Score carried through — an
// LLM permutation has no numeric score to preserve, only an order, and
// RetrieverContract (via RerankingRetriever) requires every Retriever,
// including a reranked one, to return results in descending Score order.
// Like HybridStore's RRF score, this value is comparable within one
// Rerank call and nowhere else — see the package-level score-comparability
// note on HybridStore.
func (r *llmReranker) Rerank(ctx context.Context, query string, in []Result, topK int) ([]Result, error) {
	if topK <= 0 {
		return nil, fmt.Errorf("rag: topK must be > 0, got %d", topK)
	}
	if len(in) == 0 {
		return nil, nil
	}

	head := in
	var tail []Result
	if len(in) > r.batch {
		head = in[:r.batch]
		tail = in[r.batch:]
	}

	order, err := r.permute(ctx, query, head)
	if err != nil {
		return nil, fmt.Errorf("rag: llm reranker: %w", err)
	}

	full := make([]Result, 0, len(in))
	for _, idx := range order {
		full = append(full, head[idx])
	}
	full = append(full, tail...)

	if topK > len(full) {
		topK = len(full)
	}
	out := make([]Result, topK)
	for i := 0; i < topK; i++ {
		out[i] = full[i]
		out[i].Score = float32(len(full) - i)
	}
	return out, nil
}

// permute sends candidates to r.model and returns the validated permutation
// of [0, len(candidates)) it responded with, best-first. Every failure mode
// — a transport/API error, an empty response, JSON that doesn't parse as
// []int, or JSON that parses but isn't a valid permutation — is returned as
// a distinct, descriptive error; see NewLLMReranker's malformed-output
// policy for why none of them are papered over here.
func (r *llmReranker) permute(ctx context.Context, query string, candidates []Result) ([]int, error) {
	req := &model.LLMRequest{
		Contents: []*genai.Content{
			genai.NewContentFromText(rerankPrompt(query, candidates), genai.RoleUser),
		},
		Config: &genai.GenerateContentConfig{
			ResponseMIMEType: "application/json",
			ResponseSchema: &genai.Schema{
				Type:  genai.TypeArray,
				Items: &genai.Schema{Type: genai.TypeInteger},
			},
		},
	}

	var resp *model.LLMResponse
	for out, err := range r.model.GenerateContent(ctx, req, false) {
		if err != nil {
			return nil, fmt.Errorf("generate content: %w", err)
		}
		resp = out
		break
	}
	if resp == nil || resp.Content == nil {
		return nil, fmt.Errorf("model returned no content")
	}

	var text string
	for _, p := range resp.Content.Parts {
		if p.Text != "" {
			text = p.Text
			break
		}
	}
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("model returned no text content")
	}

	var order []int
	if err := json.Unmarshal([]byte(text), &order); err != nil {
		return nil, fmt.Errorf("parse permutation JSON %q: %w", text, err)
	}
	return validatePermutation(order, len(candidates))
}

// validatePermutation checks that order is exactly a permutation of
// [0, n): every index present, none out of range, none repeated. It returns
// a descriptive error naming which property failed, since NewLLMReranker's
// policy depends on the three malformed shapes being distinguishable in
// tests and logs.
func validatePermutation(order []int, n int) ([]int, error) {
	if len(order) != n {
		return nil, fmt.Errorf("incomplete permutation: model returned %d indices, want %d", len(order), n)
	}
	seen := make([]bool, n)
	for _, idx := range order {
		if idx < 0 || idx >= n {
			return nil, fmt.Errorf("out-of-range index %d in permutation (want [0,%d))", idx, n)
		}
		if seen[idx] {
			return nil, fmt.Errorf("duplicate index %d in permutation", idx)
		}
		seen[idx] = true
	}
	return order, nil
}

// rerankPrompt renders candidates as a numbered list for the model to judge
// against query. English throughout, like the rest of this package — see
// doc.go's language convention: this is a prompt an LLM reads, not lab UI
// text.
func rerankPrompt(query string, candidates []Result) string {
	var b strings.Builder
	b.WriteString("You are a search relevance judge. Given a user query and a numbered list of " +
		"candidate passages, return a JSON array containing EVERY index from 0 to N-1 exactly once, " +
		"ordered from MOST to LEAST relevant to the query. Do not omit, repeat, or invent an index " +
		"outside that range.\n\n")
	fmt.Fprintf(&b, "Query: %s\n\n", query)
	fmt.Fprintf(&b, "Candidates (N=%d):\n", len(candidates))
	for i, c := range candidates {
		fmt.Fprintf(&b, "[%d] %s\n", i, c.Chunk.Text)
	}
	return b.String()
}

// reranking implements Retriever by over-fetching from base and delegating
// the final ordering to rr. See NewRerankingRetriever.
type reranking struct {
	base      Retriever
	rr        Reranker
	overFetch int
}

// NewRerankingRetriever wraps base: Retrieve asks base for overFetch
// candidates (clamped up to at least the caller's topK, so overFetch < topK
// never silently starves the reranker of candidates it was asked to
// return), then asks rr to reorder them down to topK.
//
// Policy on rr failure: RerankingRetriever DEGRADES TO THE BASE ORDERING
// rather than propagating rr's error. base's own topK-truncated, unreranked
// results are returned exactly as base produced them. This is the
// deliberate choice, for the same reason a search index doesn't go down
// because a spell-checker crashed: reranking is a quality layer on top of a
// Retriever that is already useful on its own, and a transient LLM outage
// or a malformed permutation (see NewLLMReranker) is not a reason to make
// retrieval itself unavailable. rerank_test.go tests this explicitly with a
// Reranker that always errors.
func NewRerankingRetriever(base Retriever, rr Reranker, overFetch int) Retriever {
	return &reranking{base: base, rr: rr, overFetch: overFetch}
}

func (r *reranking) Retrieve(ctx context.Context, query string, topK int) ([]Result, error) {
	if topK <= 0 {
		return nil, fmt.Errorf("rag: topK must be > 0, got %d", topK)
	}

	fetchK := r.overFetch
	if fetchK < topK {
		fetchK = topK
	}

	candidates, err := r.base.Retrieve(ctx, query, fetchK)
	if err != nil {
		return nil, fmt.Errorf("rag: reranking retriever: base retrieve: %w", err)
	}

	reranked, err := r.rr.Rerank(ctx, query, candidates, topK)
	if err != nil {
		// Degrade to the base ordering — see the NewRerankingRetriever doc
		// comment for why this does not propagate err.
		if topK > len(candidates) {
			topK = len(candidates)
		}
		return candidates[:topK], nil
	}
	return reranked, nil
}
