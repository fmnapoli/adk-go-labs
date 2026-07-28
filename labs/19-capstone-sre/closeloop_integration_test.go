//go:build integration

// This file only builds with `-tags=integration`, so `go test ./...` and
// `make test` never need Qdrant or network access — same split every RAG
// lab in this module uses (see labs/05-rag-fundamentos/rag/doc.go). Run it
// against a real Qdrant + real Gemini embeddings with:
//
//	make infra-up
//	go run ./labs/19-capstone-sre ingest
//	env -u GOOGLE_API_KEY -u GEMINI_API_KEY go test -tags=integration ./labs/19-capstone-sre/ -run TestLoopCloses -v
//
// This is the course's strongest success criterion (the brief): the SAME
// search that finds NOTHING for a marker phrase before this postmortem is
// reingested finds it immediately after — proving the loop the whole
// pipeline exists to close actually closes, not asserted, measured.
package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

func TestLoopCloses_PostmortemBecomesSearchableAfterReingest(t *testing.T) {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		t.Fatalf("load .env: %v", err)
	}

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		t.Fatalf("build embedder: %v", err)
	}
	chunks, err := loadChunks()
	if err != nil {
		t.Fatalf("load chunks: %v", err)
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	enc := rag.NewBM25Encoder(rag.DefaultSparseDim, 1.5, 0.75, texts)

	store, err := rag.NewHybridStore(ctx, qdrantConfig(), embedder, enc)
	if err != nil {
		t.Fatalf("build hybrid store: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Logf("close qdrant client: %v", err)
		}
	}()
	if err := store.EnsureCollection(ctx); err != nil {
		t.Skipf("Qdrant not reachable (%v) — run `make infra-up` first", err)
	}

	// A marker unique to THIS test run — no prior ingest could possibly
	// contain it, and no other concurrent test run collides with it.
	marker := fmt.Sprintf("zqmarker%d", time.Now().UnixNano())
	invocationID := "loop-closing-test-" + marker
	p := Postmortem{
		Title:     "Loop closing proof " + marker,
		Severity:  "SEV3",
		Service:   "loop-closing-test-service",
		Summary:   fmt.Sprintf("Synthetic postmortem containing the unique marker %s, used only to prove reingestion closes the retrieval loop.", marker),
		RootCause: "synthetic test fixture, not a real incident",
		NextSteps: []string{"none — this is a test artifact"},
		Action:    actionNone,
	}

	// BEFORE: nothing in the corpus mentions this marker — it was invented
	// this instant.
	before, err := store.Retrieve(ctx, marker, 5)
	if err != nil {
		t.Fatalf("Retrieve (before): %v", err)
	}
	if hasMarker(before, marker) {
		t.Fatalf("marker %q was already retrievable BEFORE reingest — the marker was not actually unique, or a prior run's point was not cleaned up", marker)
	}

	// The close-the-loop step, exactly as closeLoopNode (main.go) calls it —
	// no graph, no LLM, direct.
	if err := reingestPostmortem(ctx, store, invocationID, p); err != nil {
		t.Fatalf("reingestPostmortem: %v", err)
	}

	// AFTER: the SAME search now finds it.
	after, err := store.Retrieve(ctx, marker, 5)
	if err != nil {
		t.Fatalf("Retrieve (after): %v", err)
	}
	if !hasMarker(after, marker) {
		t.Fatalf("marker %q was NOT retrievable after reingest — the loop did not close.\nresults: %+v", marker, after)
	}

	t.Logf("loop closed: %q unretrievable before reingest, retrievable after (top result: %q)", marker, after[0].Chunk.Title)
}

func hasMarker(results []rag.Result, marker string) bool {
	for _, r := range results {
		if strings.Contains(r.Chunk.Text, marker) {
			return true
		}
	}
	return false
}

// TestReingestPostmortem_SameInvocationDoesNotDuplicate is the FIXED
// counterpart to solucao/exercicio-4-duplicacao-sem-uuid: reingesting the
// EXACT SAME postmortem (same invocationID, same content) twice against a
// real Qdrant collection must count as ONE point, not two — the property
// UUIDv5-over-Chunk.ID (Lab 05's chunkPointID) buys for free, and the one
// property the broken exercise deliberately removes.
func TestReingestPostmortem_SameInvocationDoesNotDuplicate(t *testing.T) {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		t.Fatalf("load .env: %v", err)
	}

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		t.Fatalf("build embedder: %v", err)
	}
	chunks, err := loadChunks()
	if err != nil {
		t.Fatalf("load chunks: %v", err)
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	enc := rag.NewBM25Encoder(rag.DefaultSparseDim, 1.5, 0.75, texts)
	store, err := rag.NewHybridStore(ctx, qdrantConfig(), embedder, enc)
	if err != nil {
		t.Fatalf("build hybrid store: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Logf("close qdrant client: %v", err)
		}
	}()
	if err := store.EnsureCollection(ctx); err != nil {
		t.Skipf("Qdrant not reachable (%v) — run `make infra-up` first", err)
	}

	marker := fmt.Sprintf("dedupmarker%d", time.Now().UnixNano())
	invocationID := "dedup-test-" + marker
	p := Postmortem{
		Title: "Dedup proof " + marker, Severity: "SEV4", Service: "dedup-test",
		Summary: "marker " + marker, RootCause: "n/a", NextSteps: []string{"none"},
	}

	if err := reingestPostmortem(ctx, store, invocationID, p); err != nil {
		t.Fatalf("reingestPostmortem (1st): %v", err)
	}
	if err := reingestPostmortem(ctx, store, invocationID, p); err != nil {
		t.Fatalf("reingestPostmortem (2nd, same invocationID): %v", err)
	}

	results, err := store.Retrieve(ctx, marker, 10)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	count := 0
	for _, r := range results {
		if strings.Contains(r.Chunk.Text, marker) {
			count++
		}
	}
	if count != 1 {
		t.Errorf("found %d point(s) matching marker %q after reingesting the SAME incident twice, want exactly 1 (UUIDv5 over Chunk.ID should have updated, not duplicated)", count, marker)
	}
	t.Logf("reingested twice, same invocationID: %d matching point(s) (want 1)", count)
}
