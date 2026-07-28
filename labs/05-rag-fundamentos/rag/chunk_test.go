package rag

import (
	"strings"
	"testing"
)

func TestNewFixedSizeChunker_ConstructionErrors(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		overlap int
		wantErr bool
	}{
		{name: "valid", size: 100, overlap: 20, wantErr: false},
		{name: "zero overlap is valid", size: 100, overlap: 0, wantErr: false},
		{name: "overlap equal to size is an error", size: 100, overlap: 100, wantErr: true},
		{name: "overlap greater than size is an error", size: 100, overlap: 150, wantErr: true},
		{name: "zero size is an error", size: 0, overlap: 0, wantErr: true},
		{name: "negative size is an error", size: -10, overlap: 0, wantErr: true},
		{name: "negative overlap is an error", size: 100, overlap: -1, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewFixedSizeChunker(tc.size, tc.overlap)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NewFixedSizeChunker(%d, %d) error = %v, wantErr %v", tc.size, tc.overlap, err, tc.wantErr)
			}
		})
	}
}

func TestFixedSizeChunker_RespectsRuneBoundaries(t *testing.T) {
	// "café" ends in a two-byte rune (é = U+00E9, 2 bytes in UTF-8). A
	// byte-slicing implementation cutting at byte offset 4 would slice the
	// 'é' in half and produce invalid UTF-8; a rune-slicing implementation
	// must not.
	doc := Document{ID: "utf8-doc", Title: "UTF8", Source: "utf8-doc.md", Body: "café naïve façade 日本語 emoji 🎉 party"}

	chunker, err := NewFixedSizeChunker(6, 2)
	if err != nil {
		t.Fatalf("NewFixedSizeChunker: %v", err)
	}

	chunks := chunker.Chunk(doc)
	if len(chunks) == 0 {
		t.Fatal("Chunk() returned no chunks for non-empty document")
	}

	for i, c := range chunks {
		if !isValidUTF8(c.Text) {
			t.Errorf("chunk %d: Text %q is not valid UTF-8 — a rune got cut in half", i, c.Text)
		}
		if got := len([]rune(c.Text)); got > 6 {
			t.Errorf("chunk %d: Text has %d runes, want <= 6", i, got)
		}
	}
}

// isValidUTF8 reports whether s round-trips through []rune without
// introducing U+FFFD, the replacement character Go substitutes for invalid
// UTF-8 byte sequences. A byte-slicing chunker that cuts a multibyte rune in
// half produces exactly this symptom.
func isValidUTF8(s string) bool {
	for _, r := range s {
		if r == '�' {
			return false
		}
	}
	return true
}

func TestFixedSizeChunker_RealOverlap(t *testing.T) {
	doc := Document{
		ID:     "overlap-doc",
		Title:  "Overlap",
		Source: "overlap-doc.md",
		Body:   "0123456789abcdefghijklmnopqrstuvwxyz", // 36 runes, all ASCII
	}

	chunker, err := NewFixedSizeChunker(10, 4)
	if err != nil {
		t.Fatalf("NewFixedSizeChunker: %v", err)
	}

	chunks := chunker.Chunk(doc)
	if len(chunks) < 2 {
		t.Fatalf("expected at least 2 chunks, got %d", len(chunks))
	}

	bodyRunes := []rune(doc.Body)
	for i := 0; i < len(chunks)-1; i++ {
		cur := []rune(chunks[i].Text)
		next := []rune(chunks[i+1].Text)

		// The overlap is the last 4 runes of chunk i, which must equal the
		// first 4 runes of chunk i+1 (assuming neither chunk was clipped
		// short by hitting the end of the document).
		if len(cur) < 4 || len(next) < 4 {
			continue
		}
		wantOverlap := string(cur[len(cur)-4:])
		gotOverlap := string(next[:4])
		if wantOverlap != gotOverlap {
			t.Errorf("chunk %d/%d: overlap mismatch: end of chunk %d = %q, start of chunk %d = %q", i, i+1, i, wantOverlap, i+1, gotOverlap)
		}
	}

	// Sanity: first chunk must start at the beginning of the document.
	if !strings.HasPrefix(string(bodyRunes), chunks[0].Text) {
		t.Errorf("first chunk %q is not a prefix of the document body", chunks[0].Text)
	}
}

func TestFixedSizeChunker_ShortDocumentIsOneChunk(t *testing.T) {
	doc := Document{ID: "short-doc", Title: "Short", Source: "short-doc.md", Body: "short text"}

	chunker, err := NewFixedSizeChunker(1000, 100)
	if err != nil {
		t.Fatalf("NewFixedSizeChunker: %v", err)
	}

	chunks := chunker.Chunk(doc)
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want exactly 1", len(chunks))
	}
	if chunks[0].Text != doc.Body {
		t.Errorf("chunk text = %q, want the full document body %q", chunks[0].Text, doc.Body)
	}
	if chunks[0].ID != "short-doc#0" {
		t.Errorf("chunk ID = %q, want %q", chunks[0].ID, "short-doc#0")
	}
}

func TestFixedSizeChunker_EmptyDocumentIsZeroChunks(t *testing.T) {
	chunker, err := NewFixedSizeChunker(100, 10)
	if err != nil {
		t.Fatalf("NewFixedSizeChunker: %v", err)
	}

	tests := []struct {
		name string
		body string
	}{
		{name: "empty string", body: ""},
		{name: "whitespace only", body: "   \n\t  \n  "},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := Document{ID: "empty-doc", Title: "Empty", Source: "empty-doc.md", Body: tc.body}
			chunks := chunker.Chunk(doc)
			if len(chunks) != 0 {
				t.Errorf("got %d chunks for %q, want 0", len(chunks), tc.body)
			}
		})
	}
}

func TestFixedSizeChunker_Deterministic(t *testing.T) {
	doc := Document{
		ID:     "det-doc",
		Title:  "Determinism",
		Source: "det-doc.md",
		Body:   strings.Repeat("the quick brown fox jumps over the lazy dog. ", 20),
	}

	chunker, err := NewFixedSizeChunker(50, 10)
	if err != nil {
		t.Fatalf("NewFixedSizeChunker: %v", err)
	}

	first := chunker.Chunk(doc)
	second := chunker.Chunk(doc)

	if len(first) != len(second) {
		t.Fatalf("chunk count differs across runs: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Errorf("chunk %d: ID differs across runs: %q vs %q", i, first[i].ID, second[i].ID)
		}
		if first[i].Text != second[i].Text {
			t.Errorf("chunk %d: Text differs across runs", i)
		}
	}
}

func TestSectionChunker_SplitsOnHeadingsAndFillsSection(t *testing.T) {
	doc := Document{
		ID:     "sec-doc",
		Title:  "Sectioned Document",
		Source: "sec-doc.md",
		Body: "# Sectioned Document\n\n" +
			"Intro paragraph before any second-level heading.\n\n" +
			"## Symptoms\n\n" +
			"Something is on fire.\n\n" +
			"## Diagnosis\n\n" +
			"Check the logs.\n",
	}

	chunker := NewSectionChunker(1000)
	chunks := chunker.Chunk(doc)

	var gotSections []string
	for _, c := range chunks {
		gotSections = append(gotSections, c.Section)
	}

	wantContains := map[string]bool{"Symptoms": false, "Diagnosis": false}
	for _, s := range gotSections {
		if _, ok := wantContains[s]; ok {
			wantContains[s] = true
		}
	}
	for heading, found := range wantContains {
		if !found {
			t.Errorf("no chunk has Section %q; got sections %v", heading, gotSections)
		}
	}

	for _, c := range chunks {
		if strings.Contains(c.Text, "Check the logs") && c.Section != "Diagnosis" {
			t.Errorf("chunk with Diagnosis content has Section = %q, want %q", c.Section, "Diagnosis")
		}
	}
}

func TestSectionChunker_TextBeforeFirstHeadingHasEmptySection(t *testing.T) {
	doc := Document{
		ID:     "preamble-doc",
		Title:  "Preamble",
		Source: "preamble-doc.md",
		Body:   "This is preamble text with no heading above it.\n\n## First Heading\n\nBody text.\n",
	}

	chunker := NewSectionChunker(1000)
	chunks := chunker.Chunk(doc)

	found := false
	for _, c := range chunks {
		if strings.Contains(c.Text, "preamble text") {
			found = true
			if c.Section != "" {
				t.Errorf("preamble chunk Section = %q, want empty", c.Section)
			}
		}
	}
	if !found {
		t.Fatal("no chunk contains the preamble text")
	}
}

func TestSectionChunker_SubdividesOversizedSection(t *testing.T) {
	longSection := strings.Repeat("word ", 500) // 2500 runes, well over maxRunes below
	doc := Document{
		ID:     "big-section-doc",
		Title:  "Big Section",
		Source: "big-section-doc.md",
		Body:   "## Symptoms\n\n" + longSection,
	}

	const maxRunes = 200
	chunker := NewSectionChunker(maxRunes)
	chunks := chunker.Chunk(doc)

	if len(chunks) < 2 {
		t.Fatalf("expected the oversized section to be split into multiple chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if got := len([]rune(c.Text)); got > maxRunes {
			t.Errorf("chunk %d has %d runes, want <= %d (maxRunes)", i, got, maxRunes)
		}
		if c.Section != "Symptoms" {
			t.Errorf("chunk %d Section = %q, want %q", i, c.Section, "Symptoms")
		}
	}
}

func TestSectionChunker_LosesNoContent(t *testing.T) {
	doc := Document{
		ID:     "lossless-doc",
		Title:  "Lossless",
		Source: "lossless-doc.md",
		Body: "# Lossless\n\n" +
			"preamble words here\n\n" +
			"## Symptoms\n\n" +
			"alpha bravo charlie\n\n" +
			"## Diagnosis\n\n" +
			"delta echo foxtrot\n\n" +
			"## Mitigation\n\n" +
			"golf hotel india\n",
	}

	chunker := NewSectionChunker(1000)
	chunks := chunker.Chunk(doc)

	var rebuilt strings.Builder
	for _, c := range chunks {
		rebuilt.WriteString(c.Text)
		rebuilt.WriteString(" ")
	}

	normalize := func(s string) string {
		return strings.Join(strings.Fields(s), " ")
	}

	wantWords := []string{"Lossless", "preamble", "words", "here", "Symptoms", "alpha", "bravo",
		"charlie", "Diagnosis", "delta", "echo", "foxtrot", "Mitigation", "golf", "hotel", "india"}
	got := normalize(rebuilt.String())
	for _, w := range wantWords {
		if !strings.Contains(got, w) {
			t.Errorf("rebuilt chunk text %q is missing word %q from the original document", got, w)
		}
	}
}

func TestSectionChunker_Deterministic(t *testing.T) {
	doc := Document{
		ID:     "det-sec-doc",
		Title:  "Determinism",
		Source: "det-sec-doc.md",
		Body:   "# Determinism\n\nintro\n\n## A\n\ntext a\n\n## B\n\ntext b\n",
	}

	chunker := NewSectionChunker(50)
	first := chunker.Chunk(doc)
	second := chunker.Chunk(doc)

	if len(first) != len(second) {
		t.Fatalf("chunk count differs across runs: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Errorf("chunk %d: ID differs across runs: %q vs %q", i, first[i].ID, second[i].ID)
		}
	}
}

// TestChunkers_NeverProduceEmptyOrWhitespaceChunks is the invariant the brief
// calls out explicitly: an empty or whitespace-only chunk becomes a
// degenerate embedding that silently pollutes the index. It must hold for
// synthetic edge cases here, and separately (in corpus_test.go) over the real
// corpus.
func TestChunkers_NeverProduceEmptyOrWhitespaceChunks(t *testing.T) {
	docs := []Document{
		{ID: "d1", Title: "D1", Source: "d1.md", Body: "   \n\n  leading and trailing whitespace   \n\n   "},
		{ID: "d2", Title: "D2", Source: "d2.md", Body: "# Title\n\n## Empty Section\n\n## Next Section\n\ncontent\n"},
		{ID: "d3", Title: "D3", Source: "d3.md", Body: "\n\n\n## Only Heading\n\n\n\n"},
		{ID: "d4", Title: "D4", Source: "d4.md", Body: "no headings at all, just plain text repeated. " + strings.Repeat("x", 500)},
	}

	fixed, err := NewFixedSizeChunker(30, 5)
	if err != nil {
		t.Fatalf("NewFixedSizeChunker: %v", err)
	}
	section := NewSectionChunker(30)

	for _, doc := range docs {
		for _, chunker := range []Chunker{fixed, section} {
			for i, c := range chunker.Chunk(doc) {
				if strings.TrimSpace(c.Text) == "" {
					t.Errorf("chunker %q, doc %q: chunk %d is empty or whitespace-only", chunker.Name(), doc.ID, i)
				}
			}
		}
	}
}
