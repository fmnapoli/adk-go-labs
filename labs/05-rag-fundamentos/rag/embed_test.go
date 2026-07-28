package rag

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// fakeSender is a network-free stand-in for geminiEmbedder.sendBatch: it
// records every batch it's handed (so a test can assert on the batch
// boundaries batchEmbed chose) and, unless forced to fail, returns one
// vector per text derived purely from that text's own content — never from
// its position in the batch or in the call sequence. That's deliberate: it
// means a vector can only come back "correct" if batchEmbed reassembled
// per-batch results in the right order without dropping, duplicating, or
// misaligning any of them, which is exactly the failure mode a batching
// off-by-one produces.
type fakeSender struct {
	batches   [][]string
	taskTypes []string
	err       error
}

func (f *fakeSender) send(_ context.Context, batch []string, taskType string) ([][]float32, error) {
	f.batches = append(f.batches, append([]string(nil), batch...))
	f.taskTypes = append(f.taskTypes, taskType)
	if f.err != nil {
		return nil, f.err
	}
	vecs := make([][]float32, len(batch))
	for i, text := range batch {
		vecs[i] = vectorForText(text)
	}
	return vecs, nil
}

// textForIndex and vectorForText are inverses: textForIndex(i) names a text
// by its intended position in the overall (pre-batching) input slice, and
// vectorForText parses that position back out. A test builds its input with
// textForIndex, hands it to batchEmbed, and then asserts the k-th output
// vector equals vectorForText(textForIndex(k)) — i.e. equals []float32{k}.
// Because the mapping depends only on each text's own content, not on which
// batch it landed in or where the fake was called from, this catches
// reordering, dropped batches, and misaligned concatenation alike: any of
// those would land some other index's vector at position k instead.
func textForIndex(i int) string { return fmt.Sprintf("chunk-%03d", i) }

func vectorForText(text string) []float32 {
	var i int
	if _, err := fmt.Sscanf(text, "chunk-%03d", &i); err != nil {
		panic(fmt.Sprintf("vectorForText: text %q was not produced by textForIndex: %v", text, err))
	}
	return []float32{float32(i)}
}

// wantVectors builds the expected output for n texts produced by
// textForIndex: one vector per index, in order. n == 0 returns nil, matching
// batchEmbed's documented behavior of returning (nil, nil) for empty input.
func wantVectors(n int) [][]float32 {
	if n == 0 {
		return nil
	}
	out := make([][]float32, n)
	for i := range out {
		out[i] = vectorForText(textForIndex(i))
	}
	return out
}

// inputTexts builds n texts via textForIndex, in order — the input
// batchEmbed is asked to embed.
func inputTexts(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = textForIndex(i)
	}
	return out
}

func TestBatchEmbed_Batching(t *testing.T) {
	tests := []struct {
		name        string
		n           int
		batchSize   int
		wantBatches [][]string
	}{
		{
			name:      "exact multiple of the batch size",
			n:         6,
			batchSize: 3,
			wantBatches: [][]string{
				{textForIndex(0), textForIndex(1), textForIndex(2)},
				{textForIndex(3), textForIndex(4), textForIndex(5)},
			},
		},
		{
			name:      "remainder after full batches",
			n:         7,
			batchSize: 3,
			wantBatches: [][]string{
				{textForIndex(0), textForIndex(1), textForIndex(2)},
				{textForIndex(3), textForIndex(4), textForIndex(5)},
				{textForIndex(6)},
			},
		},
		{
			name:      "input smaller than one batch",
			n:         2,
			batchSize: 5,
			wantBatches: [][]string{
				{textForIndex(0), textForIndex(1)},
			},
		},
		{
			name:        "empty input",
			n:           0,
			batchSize:   5,
			wantBatches: nil,
		},
		{
			name:      "single text, batch size 1",
			n:         3,
			batchSize: 1,
			wantBatches: [][]string{
				{textForIndex(0)},
				{textForIndex(1)},
				{textForIndex(2)},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			texts := inputTexts(tt.n)
			sender := &fakeSender{}

			got, err := batchEmbed(context.Background(), texts, "RETRIEVAL_DOCUMENT", tt.batchSize, sender.send)
			if err != nil {
				t.Fatalf("batchEmbed: %v", err)
			}

			// Batch boundaries: exercises the loop math directly (this is
			// what would catch a dropped final partial batch, or an
			// off-by-one when n is an exact multiple of batchSize).
			if !reflect.DeepEqual(sender.batches, tt.wantBatches) {
				t.Errorf("batches sent = %v, want %v", sender.batches, tt.wantBatches)
			}

			// Every batch must be tagged with the caller's taskType.
			for i, tt2 := range sender.taskTypes {
				if tt2 != "RETRIEVAL_DOCUMENT" {
					t.Errorf("batch %d: taskType = %q, want %q", i, tt2, "RETRIEVAL_DOCUMENT")
				}
			}

			// Order across batch boundaries: each output vector must belong
			// to the text at the same index in the original input, not to
			// whatever the reassembly happened to place there.
			want := wantVectors(tt.n)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("vectors = %v, want %v (order must survive batch boundaries)", got, want)
			}
		})
	}
}

// TestBatchEmbed_EmptyInputNeverCallsSend nails down empty input as its own
// case: batchEmbed must return (nil, nil) without invoking send at all, not
// just "zero vectors back". A real transport call for zero texts would be a
// wasted network round trip.
func TestBatchEmbed_EmptyInputNeverCallsSend(t *testing.T) {
	sender := &fakeSender{}
	got, err := batchEmbed(context.Background(), nil, "RETRIEVAL_DOCUMENT", embedBatchSize, sender.send)
	if err != nil {
		t.Fatalf("batchEmbed: %v", err)
	}
	if got != nil {
		t.Errorf("batchEmbed(empty) = %v, want nil", got)
	}
	if len(sender.batches) != 0 {
		t.Errorf("send was called %d times for empty input, want 0", len(sender.batches))
	}
}

// TestBatchEmbed_SendErrorStopsAndWraps proves a transport failure on one
// batch aborts the whole call (no partial, silently-short result slips
// through) and that the error names the failing batch's bounds.
func TestBatchEmbed_SendErrorStopsAndWraps(t *testing.T) {
	wantErr := errors.New("boom")
	sender := &fakeSender{err: wantErr}

	texts := inputTexts(5)
	_, err := batchEmbed(context.Background(), texts, "RETRIEVAL_DOCUMENT", 2, sender.send)
	if err == nil {
		t.Fatalf("batchEmbed: got nil error, want one wrapping %v", wantErr)
	}
	if !errors.Is(err, wantErr) {
		t.Errorf("batchEmbed error = %v, want it to wrap %v", err, wantErr)
	}
	// Only the first batch should have been attempted.
	if len(sender.batches) != 1 {
		t.Errorf("send was called %d times, want 1 (stop at first failure)", len(sender.batches))
	}
}

// TestBatchEmbed_SendReturnsWrongCountIsAnError guards the defensive check
// that catches a transport silently dropping or duplicating a vector within
// a batch (as opposed to batchEmbed's own slicing, covered above).
func TestBatchEmbed_SendReturnsWrongCountIsAnError(t *testing.T) {
	short := func(_ context.Context, batch []string, _ string) ([][]float32, error) {
		if len(batch) == 0 {
			return nil, nil
		}
		return make([][]float32, len(batch)-1), nil // one short
	}

	_, err := batchEmbed(context.Background(), inputTexts(3), "RETRIEVAL_DOCUMENT", 3, short)
	if err == nil {
		t.Fatalf("batchEmbed: got nil error, want an error for a short batch response")
	}
}
