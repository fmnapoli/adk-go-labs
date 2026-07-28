// closeloop.go — the two actions that close the loop the brief asks for:
// the just-generated postmortem becomes 1) a memory.Service entry (Lab 04)
// and 2) a freshly re-ingested chunk in the SAME Qdrant collection the
// runbooks investigator searches (Lab 05/12) — so the NEXT triage's hybrid
// search can retrieve THIS incident as precedent. Both are plain functions,
// independent of the graph, so they are testable (and — for the Qdrant half
// — provable end to end with a real search before/after) without running
// the whole pipeline through an LLM.
package main

import (
	"context"
	"fmt"

	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/session"

	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// writeToMemory ingests sess into memSvc — Lab 04's
// memory.Service.AddSessionToMemory, called on the REAL session the graph
// just ran in (not a synthetic one, unlike Lab 04's seed data): by the time
// closeLoopNode runs, ctx.Session() already carries every real event this
// incident's turn produced. memSvc == nil is accepted as a no-op — the
// offline graph test (main_test.go) wires no memory.Service at all, since
// proving routing/topology never needed one.
func writeToMemory(ctx context.Context, memSvc memory.Service, sess session.Session) error {
	if memSvc == nil {
		return nil
	}
	if err := memSvc.AddSessionToMemory(ctx, sess); err != nil {
		return fmt.Errorf("writeToMemory: %w", err)
	}
	return nil
}

// postmortemDocID derives a stable document ID for one incident's
// postmortem from invocationID — stable ACROSS retries/re-entries of the
// SAME incident (ctx.InvocationID() does not change across a HITL
// pause/resume, per Lab 11), distinct ACROSS different incidents (a fresh
// invocation ID every run). This is what postmortemChunks' Chunk.ID is
// built from, and Chunk.ID is exactly what rag.QdrantStore/HybridStore.Ingest
// hashes into a deterministic UUIDv5 point ID (Lab 05's qdrant.go) — the
// property that makes reingestPostmortem idempotent. The broken exercise
// (solucao/exercicio-4-duplicacao-sem-uuid) demonstrates what re-ingesting
// WITHOUT this discipline looks like: a fresh, random point ID every run,
// duplicating the same postmortem text on every close.
func postmortemDocID(invocationID string) string {
	return "postmortem-" + invocationID
}

// postmortemChunks turns a rendered postmortem into the single rag.Chunk
// reingestPostmortem upserts. One chunk is enough at this size (a
// postmortem is a few paragraphs, well under the section chunker's
// maxRunes used elsewhere in this module) — chunking it further would only
// fragment a single coherent incident narrative for no retrieval benefit.
func postmortemChunks(invocationID string, p Postmortem) []rag.Chunk {
	docID := postmortemDocID(invocationID)
	return []rag.Chunk{
		{
			ID:      docID + "#0",
			DocID:   docID,
			Title:   p.Title,
			Section: "",
			Text:    renderPostmortem(p),
			Source:  docID + ".md",
		},
	}
}

// reingestPostmortem upserts postmortemChunks(invocationID, p) into store —
// the "reingere o postmortem no Qdrant, fechando o ciclo" step. Calling
// store.Ingest is what makes this idempotent: Ingest derives each point's ID
// deterministically from Chunk.ID (UUIDv5, Lab 05's chunkPointID) — running
// this twice for the SAME invocationID updates the same point instead of
// duplicating it. store == nil is accepted as a no-op, same reasoning as
// writeToMemory.
func reingestPostmortem(ctx context.Context, store rag.Ingester, invocationID string, p Postmortem) error {
	if store == nil {
		return nil
	}
	if err := store.Ingest(ctx, postmortemChunks(invocationID, p)); err != nil {
		return fmt.Errorf("reingestPostmortem: %w", err)
	}
	return nil
}
