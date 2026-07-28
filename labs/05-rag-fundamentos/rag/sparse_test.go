package rag

import (
	"reflect"
	"sort"
	"testing"
)

func TestBM25Encoder_Deterministic(t *testing.T) {
	corpus := []string{
		"restart the ingest pod when the queue backs up",
		"check disk pressure on the node before scaling out",
		"rotate the TLS certificate before it expires",
	}
	enc := NewBM25Encoder(2048, 1.2, 0.75, corpus)

	doc1 := enc.EncodeDocument("restart the ingest pod")
	doc2 := enc.EncodeDocument("restart the ingest pod")
	if !reflect.DeepEqual(doc1, doc2) {
		t.Fatalf("EncodeDocument not deterministic across calls on the same encoder: %+v vs %+v", doc1, doc2)
	}

	q1 := enc.EncodeQuery("restart the ingest pod")
	q2 := enc.EncodeQuery("restart the ingest pod")
	if !reflect.DeepEqual(q1, q2) {
		t.Fatalf("EncodeQuery not deterministic across calls on the same encoder: %+v vs %+v", q1, q2)
	}

	// Determinism must also hold across independent constructions, not just
	// repeated calls against one encoder instance: rebuilding the vocabulary
	// from the same corpus must produce the same weights every time, so map
	// iteration order during construction can't leak into the result.
	enc2 := NewBM25Encoder(2048, 1.2, 0.75, corpus)
	doc3 := enc2.EncodeDocument("restart the ingest pod")
	if !reflect.DeepEqual(doc1, doc3) {
		t.Fatalf("EncodeDocument differs across independently constructed encoders over the same corpus: %+v vs %+v", doc1, doc3)
	}
}

func TestBM25Encoder_IndicesAreSortedUniqueAndSameLengthAsValues(t *testing.T) {
	// A tiny dim forces hash collisions among the many distinct terms below
	// — that's exactly what exercises the merge-on-collision path. Qdrant
	// requires strictly ascending, unique sparse indices; a naive encoder
	// that appends one entry per term without merging collisions would emit
	// a duplicate index here, which is a server-side ingestion error far
	// from this test, so it's worth catching here instead.
	corpus := []string{"alpha beta gamma delta epsilon zeta eta theta"}
	enc := NewBM25Encoder(4, 1.2, 0.75, corpus)

	sv := enc.EncodeDocument("alpha beta gamma delta epsilon zeta eta theta")
	if len(sv.Indices) != len(sv.Values) {
		t.Fatalf("len(Indices)=%d != len(Values)=%d", len(sv.Indices), len(sv.Values))
	}
	if len(sv.Indices) == 0 {
		t.Fatalf("expected a non-empty vector for 8 distinct terms hashed into 4 buckets")
	}
	if len(sv.Indices) > 4 {
		t.Fatalf("got %d indices, want <= dim (4)", len(sv.Indices))
	}
	if !sort.SliceIsSorted(sv.Indices, func(i, j int) bool { return sv.Indices[i] < sv.Indices[j] }) {
		t.Fatalf("Indices not sorted ascending: %v", sv.Indices)
	}
	seen := make(map[uint32]bool, len(sv.Indices))
	for _, idx := range sv.Indices {
		if seen[idx] {
			t.Fatalf("duplicate index %d in %v — Qdrant requires unique sparse indices", idx, sv.Indices)
		}
		seen[idx] = true
	}
}

func TestBM25Encoder_EmptyTextProducesEmptyVectorNoPanic(t *testing.T) {
	enc := NewBM25Encoder(1024, 1.2, 0.75, []string{"restart the ingest pod"})
	for _, text := range []string{"", "   ", "!!! ,,, ---", "\t\n"} {
		doc := enc.EncodeDocument(text)
		if len(doc.Indices) != 0 || len(doc.Values) != 0 {
			t.Errorf("EncodeDocument(%q) = %+v, want an empty vector", text, doc)
		}
		q := enc.EncodeQuery(text)
		if len(q.Indices) != 0 || len(q.Values) != 0 {
			t.Errorf("EncodeQuery(%q) = %+v, want an empty vector", text, q)
		}
	}
}

// realCorpusBodies loads the real Lab 05 corpus (six markdown runbooks and
// postmortems) as the encoder's training corpus. The IDF and length-norm
// tests below use this rather than synthetic strings on purpose, per the
// task brief: it's the corpus the metrics will actually run against, so a
// degenerate vocabulary or a flattened IDF spread would show up here and
// nowhere in a two-sentence synthetic fixture.
func realCorpusBodies(t *testing.T) []string {
	t.Helper()
	docs, err := LoadCorpus(corpusDir)
	if err != nil {
		t.Fatalf("LoadCorpus(%q): %v", corpusDir, err)
	}
	bodies := make([]string, len(docs))
	for i, d := range docs {
		bodies[i] = d.Body
	}
	return bodies
}

func TestBM25Encoder_TermInEveryDocumentGetsNearZeroWeight(t *testing.T) {
	enc := NewBM25Encoder(DefaultSparseDim, 1.2, 0.75, realCorpusBodies(t))

	// "service" appears in all six real corpus documents (runbooks and
	// postmortems alike name a "Service:" up top) — BM25's IDF should treat
	// it as a de facto stopword without any stopword list at all.
	sv := enc.EncodeDocument("service")
	if len(sv.Values) != 1 {
		t.Fatalf("EncodeDocument(%q) = %+v, want exactly 1 entry", "service", sv)
	}
	if sv.Values[0] >= 0.2 {
		t.Errorf("weight for %q (present in every document) = %v, want close to 0", "service", sv.Values[0])
	}
}

func TestBM25Encoder_RareTermOutweighsCommonTerm(t *testing.T) {
	enc := NewBM25Encoder(DefaultSparseDim, 1.2, 0.75, realCorpusBodies(t))

	// "kafka" appears in exactly one of the six real documents
	// (runbook-kafka-consumer-lag.md); "service" appears in all six (see the
	// previous test). A rare term has to weigh more than a common one, or
	// sparse search couldn't distinguish a document that's actually about
	// Kafka from one that merely mentions "service" like every other doc.
	rare := enc.EncodeDocument("kafka")
	common := enc.EncodeDocument("service")
	if len(rare.Values) != 1 || len(common.Values) != 1 {
		t.Fatalf("expected single-term vectors, got rare=%+v common=%+v", rare, common)
	}
	if rare.Values[0] <= common.Values[0] {
		t.Errorf("rare term weight %v <= common term weight %v, want rare > common", rare.Values[0], common.Values[0])
	}
}

// TestBM25Encoder_QueryAndDocumentDiffer asserts the specific difference this
// implementation makes between the two encode paths: EncodeDocument applies
// BM25's document-length normalization (the k1*(1-b+b*dl/avgdl) term) and
// EncodeQuery does not (see EncodeQuery's doc comment). Repeating a term
// exercises that: EncodeDocument's saturation curve and EncodeQuery's plain
// idf*termFrequency give different numbers for the same repeated term, even
// though both land in the same hashed bucket.
func TestBM25Encoder_QueryAndDocumentDiffer(t *testing.T) {
	corpus := []string{
		"restart the ingest pod when the queue backs up",
		"a short doc",
		"check disk pressure on the node before scaling out and rotate the TLS certificate before it expires",
	}
	enc := NewBM25Encoder(2048, 1.2, 0.75, corpus)

	text := "restart restart restart"
	doc := enc.EncodeDocument(text)
	query := enc.EncodeQuery(text)

	if len(doc.Indices) != 1 || len(query.Indices) != 1 {
		t.Fatalf("expected single-term vectors, got doc=%+v query=%+v", doc, query)
	}
	if doc.Indices[0] != query.Indices[0] {
		t.Fatalf("EncodeDocument and EncodeQuery hashed %q to different buckets: %d vs %d",
			text, doc.Indices[0], query.Indices[0])
	}
	if doc.Values[0] == query.Values[0] {
		t.Errorf("EncodeDocument and EncodeQuery produced the same weight (%v) for %q, want them to differ",
			doc.Values[0], text)
	}
}

func TestNewBM25Encoder_ZeroDimPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewBM25Encoder(dim=0, ...) did not panic, want a panic (a zero-bucket vocabulary can't hash anything)")
		}
	}()
	NewBM25Encoder(0, 1.2, 0.75, []string{"x"})
}

func TestBM25Encoder_Name(t *testing.T) {
	enc := NewBM25Encoder(1024, 1.2, 0.75, []string{"x"})
	if enc.Name() == "" {
		t.Error("Name() is empty")
	}
}
