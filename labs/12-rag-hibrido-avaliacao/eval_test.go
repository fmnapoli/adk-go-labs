//go:build integration

// This file only builds with `-tags=integration`, so `go test ./...` and
// `make test` never need Qdrant, Gemini credentials, or network access.
// Run it against a real Qdrant AND a real Gemini backend (the reranker
// needs an actual LLM call, not just embeddings) with:
//
//	make infra-up
//	go run ./labs/12-rag-hibrido-avaliacao ingest
//	go test -tags=integration ./labs/12-rag-hibrido-avaliacao/ -v -run Eval
//	make infra-down
//
// TestEval_Configurations does NOT ingest anything itself — it reads from
// the two collections the "ingest" subcommand populates
// (denseCollectionName, hybridCollectionName). Running it before "ingest"
// fails with a Qdrant "collection doesn't exist" error, wrapped with a
// pointer back to the command above.
package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// TestEval_Configurations measures all three retriever configurations —
// dense-only, hybrid (RRF), hybrid+rerank — against goldenCases() and
// prints the hit@3/hit@5/MRR table.
//
// Deliberately absent: an assertion that any configuration beats another.
// The brief for this lab is explicit that the conclusion has to come from
// the numbers actually measured here, not from "everyone knows hybrid
// search wins" — on a 6-document, 36-chunk corpus, that is not a safe
// assumption, and asserting it before measuring would be exactly the
// mistake this lab exists to teach against. What IS asserted below is only
// what must be true of ANY correctly computed Metrics, independent of which
// configuration turns out to win on this corpus: hit rates and MRR are
// valid values in [0, 1].
func TestEval_Configurations(t *testing.T) {
	if os.Getenv("QDRANT_URL") == "" {
		t.Skip("QDRANT_URL not set; run `make infra-up`, `go run ./labs/12-rag-hibrido-avaliacao ingest`, " +
			"then set QDRANT_URL=localhost:6334 to run this test")
	}
	if err := labkit.LoadEnv(); err != nil {
		t.Fatalf("load .env: %v", err)
	}
	ctx := context.Background()

	m, err := labkit.Model(ctx)
	if err != nil {
		t.Fatalf("labkit.Model: %v (this test needs real Gemini credentials for the reranker, "+
			"not just Qdrant — see .env.example)", err)
	}

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		t.Fatalf("build embedder: %v", err)
	}

	dense, err := rag.NewQdrantStore(ctx, qdrantConfig(denseCollectionName), embedder)
	if err != nil {
		t.Fatalf("build dense store: %v", err)
	}
	t.Cleanup(func() {
		if err := dense.Close(); err != nil {
			t.Logf("close dense store: %v", err)
		}
	})

	chunks, err := loadChunks()
	if err != nil {
		t.Fatalf("loadChunks: %v", err)
	}
	enc := newSparseEncoder(chunks)

	hybrid, err := rag.NewHybridStore(ctx, qdrantConfig(hybridCollectionName), embedder, enc)
	if err != nil {
		t.Fatalf("build hybrid store: %v", err)
	}
	t.Cleanup(func() {
		if err := hybrid.Close(); err != nil {
			t.Logf("close hybrid store: %v", err)
		}
	})

	reranked := rag.NewRerankingRetriever(hybrid, rag.NewLLMReranker(m, rerankBatch), rerankOverFetch)

	var results []configResult
	for _, cfg := range []struct {
		name string
		r    rag.Retriever
	}{
		{"denso puro", dense},
		{"híbrido (RRF)", hybrid},
		{"híbrido + rerank", reranked},
	} {
		res, err := evaluateConfig(ctx, cfg.name, cfg.r)
		if err != nil {
			t.Fatalf("evaluate %s: %v (did you run `go run ./labs/12-rag-hibrido-avaliacao ingest` first?)",
				cfg.name, err)
		}
		results = append(results, res)
	}

	var table strings.Builder
	printResultsTable(&table, results)
	t.Logf("\n%s", table.String())

	for _, res := range results {
		for _, v := range []struct {
			metric string
			value  float64
		}{{"hit@3", res.Hit3}, {"hit@5", res.Hit5}, {"MRR", res.MRR}} {
			if v.value < 0 || v.value > 1 {
				t.Errorf("%s: %s = %v, want a value in [0, 1]", res.Name, v.metric, v.value)
			}
		}
	}
}
