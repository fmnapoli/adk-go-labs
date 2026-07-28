package rag

import (
	"context"
	"fmt"
)

// GoldenCase is one entry in an evaluation set: a query paired with the
// chunk IDs a good retriever should return for it. RelevantIDs is ordered
// best-first for callers that want to build richer metrics (e.g. graded
// relevance) later; HitRateAtK and MRR below only care about set membership
// and about which RelevantIDs entry a Retriever finds first, not the order
// RelevantIDs itself is declared in.
type GoldenCase struct {
	Query       string   // the question a user would actually ask
	RelevantIDs []string // Chunk.IDs that SHOULD be retrieved, best first
}

// Metrics summarizes an Evaluate run over a golden set.
type Metrics struct {
	HitRateAtK float64 // fraction of cases with >=1 relevant chunk in top K
	MRR        float64 // mean reciprocal rank of the first relevant chunk
	N          int     // number of cases the metrics were computed over
}

// Evaluate runs every case in cases against r at cutoff k and aggregates two
// metrics across them:
//
//   - HitRateAtK is the fraction of cases where at least one of the top-k
//     results' Chunk.ID is in that case's RelevantIDs. It is a per-case
//     binary outcome (hit or miss), not a count of how many relevant chunks
//     landed in the top k.
//   - MRR (mean reciprocal rank) is the mean, across cases, of 1/rank where
//     rank is the 1-based position of the first top-k result whose Chunk.ID
//     is relevant. A case whose top-k results contain no relevant chunk at
//     all contributes exactly 0 to the mean — it is not skipped, which would
//     shrink the denominator and inflate every other case's contribution.
//
// A Retriever that returns fewer than k results (because the corpus itself
// has fewer than k chunks, say) is handled the same way: Evaluate only looks
// at whatever Retrieve actually returned, so a short result list neither
// panics nor gets padded with phantom misses.
//
// Every case must declare at least one RelevantIDs entry. A golden case with
// none is far more likely to be an authoring mistake — a forgotten answer
// key — than a genuine "nothing is relevant here" case, and letting it
// through would silently deflate both metrics for every run that includes
// it. So Evaluate rejects it up front as a validation error instead of
// scoring it as an automatic miss.
//
// An empty cases slice returns Metrics{N: 0} and a nil error: there is
// nothing to average, so this sidesteps the division by zero rather than
// masking it with a NaN or an arbitrary default.
func Evaluate(ctx context.Context, r Retriever, cases []GoldenCase, k int) (Metrics, error) {
	if len(cases) == 0 {
		return Metrics{}, nil
	}
	if k <= 0 {
		return Metrics{}, fmt.Errorf("rag: Evaluate: k must be > 0, got %d", k)
	}
	for i, c := range cases {
		if len(c.RelevantIDs) == 0 {
			return Metrics{}, fmt.Errorf("rag: Evaluate: case %d (query %q) has no RelevantIDs", i, c.Query)
		}
	}

	var hits, reciprocalSum float64
	for i, c := range cases {
		relevant := make(map[string]bool, len(c.RelevantIDs))
		for _, id := range c.RelevantIDs {
			relevant[id] = true
		}

		results, err := r.Retrieve(ctx, c.Query, k)
		if err != nil {
			return Metrics{}, fmt.Errorf("rag: Evaluate: case %d (query %q): retrieve: %w", i, c.Query, err)
		}

		// rank is the 1-based position of the first relevant result, or 0 if
		// none of the (at most k) results returned is relevant.
		rank := 0
		for pos, res := range results {
			if relevant[res.Chunk.ID] {
				rank = pos + 1
				break
			}
		}
		if rank > 0 {
			hits++
			reciprocalSum += 1 / float64(rank)
		}
	}

	n := len(cases)
	return Metrics{
		HitRateAtK: hits / float64(n),
		MRR:        reciprocalSum / float64(n),
		N:          n,
	}, nil
}
