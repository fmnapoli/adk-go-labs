package main

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/session"

	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

// fakeMemoryService is a spy — it records whether AddSessionToMemory was
// called and with which session, so writeToMemory's wiring is testable
// without a real memory.Service.
type fakeMemoryService struct {
	added   session.Session
	callErr error
}

func (f *fakeMemoryService) AddSessionToMemory(_ context.Context, s session.Session) error {
	if f.callErr != nil {
		return f.callErr
	}
	f.added = s
	return nil
}

func (f *fakeMemoryService) SearchMemory(_ context.Context, _ *memory.SearchRequest) (*memory.SearchResponse, error) {
	return &memory.SearchResponse{}, nil
}

func TestWriteToMemory_CallsAddSessionToMemory(t *testing.T) {
	ctx := context.Background()
	sessSvc := session.InMemoryService()
	resp, err := sessSvc.Create(ctx, &session.CreateRequest{AppName: "a", UserID: "u"})
	if err != nil {
		t.Fatalf("session create: %v", err)
	}

	f := &fakeMemoryService{}
	if err := writeToMemory(ctx, f, resp.Session); err != nil {
		t.Fatalf("writeToMemory: %v", err)
	}
	if f.added == nil {
		t.Error("writeToMemory did not call AddSessionToMemory")
	}
}

func TestWriteToMemory_NilServiceIsNoOp(t *testing.T) {
	if err := writeToMemory(context.Background(), nil, nil); err != nil {
		t.Errorf("writeToMemory(nil memSvc) = %v, want nil (no-op)", err)
	}
}

func TestWriteToMemory_PropagatesError(t *testing.T) {
	f := &fakeMemoryService{callErr: errors.New("boom")}
	if err := writeToMemory(context.Background(), f, nil); err == nil {
		t.Error("writeToMemory: want error propagated from AddSessionToMemory, got nil")
	}
}

// fakeIngester is a spy for rag.Ingester — it records every Ingest call's
// chunks, keyed by point ID the SAME way rag.QdrantStore/HybridStore would
// (Chunk.ID), so the test can assert on the "same ID -> overwrite, not
// duplicate" property without needing a real Qdrant.
type fakeIngester struct {
	ingestCalls [][]rag.Chunk
}

func (f *fakeIngester) EnsureCollection(_ context.Context) error { return nil }

func (f *fakeIngester) Ingest(_ context.Context, chunks []rag.Chunk) error {
	f.ingestCalls = append(f.ingestCalls, chunks)
	return nil
}

func TestPostmortemChunks_DeterministicIDAcrossCalls(t *testing.T) {
	p := Postmortem{Title: "t", Severity: "SEV2", Service: "checkout-api", Summary: "s", RootCause: "r"}
	c1 := postmortemChunks("inv-123", p)
	c2 := postmortemChunks("inv-123", p)
	if len(c1) != 1 || len(c2) != 1 {
		t.Fatalf("postmortemChunks: want exactly 1 chunk, got %d and %d", len(c1), len(c2))
	}
	if c1[0].ID != c2[0].ID {
		t.Errorf("postmortemChunks(%q, ...) produced different IDs across calls: %q vs %q — reingesting the SAME incident would duplicate, not update", "inv-123", c1[0].ID, c2[0].ID)
	}
}

func TestPostmortemChunks_DifferentInvocationsGetDifferentIDs(t *testing.T) {
	p := Postmortem{Title: "t", Severity: "SEV2", Service: "checkout-api", Summary: "s", RootCause: "r"}
	c1 := postmortemChunks("inv-1", p)
	c2 := postmortemChunks("inv-2", p)
	if c1[0].ID == c2[0].ID {
		t.Errorf("postmortemChunks for two different invocations produced the SAME ID %q — two different incidents would collide into one point", c1[0].ID)
	}
}

func TestReingestPostmortem_CallsIngestWithDeterministicChunks(t *testing.T) {
	f := &fakeIngester{}
	p := Postmortem{Title: "t", Severity: "SEV1", Service: "auth-gateway", Summary: "s", RootCause: "r"}

	if err := reingestPostmortem(context.Background(), f, "inv-abc", p); err != nil {
		t.Fatalf("reingestPostmortem: %v", err)
	}
	if err := reingestPostmortem(context.Background(), f, "inv-abc", p); err != nil {
		t.Fatalf("reingestPostmortem (second call): %v", err)
	}

	if len(f.ingestCalls) != 2 {
		t.Fatalf("Ingest called %d times, want 2 (this test asserts the CALLS, not deduplication — that happens inside rag.QdrantStore/HybridStore.Ingest itself, via UUIDv5 over Chunk.ID)", len(f.ingestCalls))
	}
	if f.ingestCalls[0][0].ID != f.ingestCalls[1][0].ID {
		t.Errorf("the two calls used different Chunk.IDs (%q vs %q) for the SAME invocation — a real store would then see them as two different UUIDv5 points and duplicate", f.ingestCalls[0][0].ID, f.ingestCalls[1][0].ID)
	}
}

func TestReingestPostmortem_NilStoreIsNoOp(t *testing.T) {
	if err := reingestPostmortem(context.Background(), nil, "inv-x", Postmortem{}); err != nil {
		t.Errorf("reingestPostmortem(nil store) = %v, want nil (no-op)", err)
	}
}
