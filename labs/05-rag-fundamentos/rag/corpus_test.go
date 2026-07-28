package rag

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// corpusDir is the path Task 4/5 code passes to LoadCorpus in the lab's
// main.go: relative to the repo root, resolved via labkit.RepoRoot() so the
// lab works from any cwd. Tests exercise that same relative-path path.
const corpusDir = "labs/05-rag-fundamentos/corpus"

func TestLoadCorpus_FindsAllSixDocuments(t *testing.T) {
	docs, err := LoadCorpus(corpusDir)
	if err != nil {
		t.Fatalf("LoadCorpus(%q) error = %v", corpusDir, err)
	}
	if len(docs) != 6 {
		t.Fatalf("got %d documents, want 6", len(docs))
	}

	wantIDs := []string{
		"postmortem-2026-03-auth-outage",
		"postmortem-2026-05-checkout-deploy",
		"runbook-certificate-rotation",
		"runbook-checkout-latency",
		"runbook-kafka-consumer-lag",
		"runbook-postgres-connection-pool",
	}
	var gotIDs []string
	for _, d := range docs {
		gotIDs = append(gotIDs, d.ID)
	}
	sort.Strings(gotIDs)
	sort.Strings(wantIDs)
	if len(gotIDs) != len(wantIDs) {
		t.Fatalf("got IDs %v, want %v", gotIDs, wantIDs)
	}
	for i := range gotIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Errorf("got IDs %v, want %v", gotIDs, wantIDs)
			break
		}
	}
}

func TestLoadCorpus_ExtractsTitleFromH1(t *testing.T) {
	docs, err := LoadCorpus(corpusDir)
	if err != nil {
		t.Fatalf("LoadCorpus(%q) error = %v", corpusDir, err)
	}

	for _, d := range docs {
		if d.Title == "" {
			t.Errorf("document %q has empty Title", d.ID)
		}
		if !strings.HasPrefix(strings.TrimSpace(d.Body), "# "+d.Title) {
			t.Errorf("document %q: Title %q does not match the document's first H1 (body starts %q)",
				d.ID, d.Title, firstLine(d.Body))
		}
		if d.Source == "" {
			t.Errorf("document %q has empty Source", d.ID)
		}
		if d.Body == "" {
			t.Errorf("document %q has empty Body", d.ID)
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func TestLoadCorpus_TitleFallsBackToSlugWithoutH1(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "no-heading.md", "just a paragraph, no H1 anywhere in this file.\n")

	docs, err := LoadCorpus(dir)
	if err != nil {
		t.Fatalf("LoadCorpus(%q) error = %v", dir, err)
	}
	if len(docs) != 1 {
		t.Fatalf("got %d documents, want 1", len(docs))
	}
	if docs[0].ID != "no-heading" {
		t.Errorf("ID = %q, want %q", docs[0].ID, "no-heading")
	}
	if docs[0].Title != "no-heading" {
		t.Errorf("Title = %q, want fallback to slug %q", docs[0].Title, "no-heading")
	}
}

func TestLoadCorpus_StableOrder(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "c-third.md", "# Third\n")
	writeFile(t, dir, "a-first.md", "# First\n")
	writeFile(t, dir, "b-second.md", "# Second\n")

	docs, err := LoadCorpus(dir)
	if err != nil {
		t.Fatalf("LoadCorpus(%q) error = %v", dir, err)
	}
	if len(docs) != 3 {
		t.Fatalf("got %d documents, want 3", len(docs))
	}

	wantOrder := []string{"a-first", "b-second", "c-third"}
	for i, want := range wantOrder {
		if docs[i].ID != want {
			t.Errorf("docs[%d].ID = %q, want %q (order must be lexicographic by filename)", i, docs[i].ID, want)
		}
	}

	// Determinism: a second call must produce the exact same order.
	docs2, err := LoadCorpus(dir)
	if err != nil {
		t.Fatalf("second LoadCorpus(%q) error = %v", dir, err)
	}
	for i := range docs {
		if docs[i].ID != docs2[i].ID {
			t.Errorf("order differs across calls at index %d: %q vs %q", i, docs[i].ID, docs2[i].ID)
		}
	}
}

func TestLoadCorpus_IgnoresNonMarkdownFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "real-doc.md", "# Real Doc\n")
	writeFile(t, dir, "notes.txt", "not markdown\n")
	writeFile(t, dir, "README", "no extension\n")

	docs, err := LoadCorpus(dir)
	if err != nil {
		t.Fatalf("LoadCorpus(%q) error = %v", dir, err)
	}
	if len(docs) != 1 {
		t.Fatalf("got %d documents, want 1 (only the .md file)", len(docs))
	}
	if docs[0].ID != "real-doc" {
		t.Errorf("ID = %q, want %q", docs[0].ID, "real-doc")
	}
}

func TestLoadCorpus_MissingDirectoryIsError(t *testing.T) {
	_, err := LoadCorpus("this/directory/definitely/does/not/exist")
	if err == nil {
		t.Fatal("LoadCorpus on a nonexistent directory returned nil error, want an error")
	}
}

// TestRealCorpus_NoChunkerProducesEmptyOrWhitespaceChunks is the invariant
// the brief calls out for a test of its own: run over the real 6-document
// corpus, not just synthetic input, since that is what actually ships.
func TestRealCorpus_NoChunkerProducesEmptyOrWhitespaceChunks(t *testing.T) {
	docs, err := LoadCorpus(corpusDir)
	if err != nil {
		t.Fatalf("LoadCorpus(%q) error = %v", corpusDir, err)
	}

	fixed, err := NewFixedSizeChunker(400, 50)
	if err != nil {
		t.Fatalf("NewFixedSizeChunker: %v", err)
	}
	section := NewSectionChunker(600)

	for _, doc := range docs {
		for _, chunker := range []Chunker{fixed, section} {
			chunks := chunker.Chunk(doc)
			if len(chunks) == 0 {
				t.Errorf("chunker %q produced 0 chunks for non-empty document %q", chunker.Name(), doc.ID)
			}
			for i, c := range chunks {
				if strings.TrimSpace(c.Text) == "" {
					t.Errorf("chunker %q, doc %q: chunk %d is empty or whitespace-only", chunker.Name(), doc.ID, i)
				}
				if c.DocID != doc.ID {
					t.Errorf("chunker %q, doc %q: chunk %d has DocID %q, want %q", chunker.Name(), doc.ID, i, c.DocID, doc.ID)
				}
			}
		}
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
}
