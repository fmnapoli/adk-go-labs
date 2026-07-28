package rag

import (
	"fmt"
	"regexp"
	"strings"
)

// Document is one markdown file from the corpus.
type Document struct {
	ID     string // stable slug, derived from the filename
	Title  string // first H1 in the file, or the slug when absent
	Source string // path relative to the corpus root
	Body   string
}

// Chunk is a retrievable unit of text plus the metadata needed to cite it.
type Chunk struct {
	ID      string // "<DocID>#<index>", stable across runs
	DocID   string
	Title   string
	Section string // nearest enclosing markdown heading, "" at the top
	Text    string
	Source  string
}

// Chunker splits a document. Implementations must be deterministic: the same
// document must always produce the same chunks, in the same order, with the
// same IDs — otherwise re-ingesting duplicates the collection.
type Chunker interface {
	Name() string
	Chunk(doc Document) []Chunk
}

// fixedSizeChunker splits a document's Body into overlapping windows of a
// fixed number of runes, ignoring markdown structure entirely.
type fixedSizeChunker struct {
	size    int
	overlap int
}

// NewFixedSizeChunker builds a Chunker that slices a document into windows of
// size runes, advancing size-overlap runes between windows so that
// consecutive chunks share `overlap` runes of context. size and overlap are
// rune counts, not byte counts: a document containing multibyte UTF-8
// characters (accents, CJK, emoji) is sliced on rune boundaries so no chunk
// ever contains half of a multibyte character.
//
// overlap must be strictly less than size — an overlap equal to or greater
// than size would mean the window never advances, looping forever — so that
// case is rejected here as a construction error instead of hanging or
// silently producing an infinite (or truncated) chunk list at call time.
func NewFixedSizeChunker(size, overlap int) (Chunker, error) {
	if size <= 0 {
		return nil, fmt.Errorf("rag: fixed-size chunker size must be > 0, got %d", size)
	}
	if overlap < 0 {
		return nil, fmt.Errorf("rag: fixed-size chunker overlap must be >= 0, got %d", overlap)
	}
	if overlap >= size {
		return nil, fmt.Errorf("rag: fixed-size chunker overlap (%d) must be less than size (%d)", overlap, size)
	}
	return &fixedSizeChunker{size: size, overlap: overlap}, nil
}

func (c *fixedSizeChunker) Name() string { return "fixed-size" }

func (c *fixedSizeChunker) Chunk(doc Document) []Chunk {
	if strings.TrimSpace(doc.Body) == "" {
		return nil
	}

	runes := []rune(doc.Body)
	step := c.size - c.overlap // > 0, guaranteed by NewFixedSizeChunker

	var chunks []Chunk
	for start := 0; start < len(runes); start += step {
		end := min(start+c.size, len(runes))

		text := string(runes[start:end])
		// Skipping whitespace-only windows keeps degenerate embeddings out of
		// the index, but it trades one invariant for another: when a window is
		// dropped, the two chunks that end up adjacent in the output are no
		// longer `overlap` runes apart — they are separated by a gap. Reaching
		// that state needs a contiguous blank run of at least `size` runes, so
		// prose never triggers it; heavily padded or generated input can. If
		// you ever point this chunker at such input, prefer normalizing the
		// whitespace before chunking over widening `size`.
		if strings.TrimSpace(text) != "" {
			chunks = append(chunks, Chunk{
				ID:     fmt.Sprintf("%s#%d", doc.ID, len(chunks)),
				DocID:  doc.ID,
				Title:  doc.Title,
				Text:   text,
				Source: doc.Source,
			})
		}

		if end == len(runes) {
			break
		}
	}
	return chunks
}

// sectionChunker splits a document at its markdown headings, filling each
// chunk's Section with the nearest enclosing heading. Sections longer than
// maxRunes are further subdivided so no chunk exceeds the limit.
type sectionChunker struct {
	maxRunes int
}

// NewSectionChunker builds a Chunker that splits on markdown headings
// (any level, "#" through "######"), one chunk per section. A section whose
// text exceeds maxRunes runes is subdivided into multiple same-heading
// chunks so no chunk ever exceeds the limit. maxRunes <= 0 disables
// subdivision (a section is never split, however large).
func NewSectionChunker(maxRunes int) Chunker {
	return &sectionChunker{maxRunes: maxRunes}
}

func (c *sectionChunker) Name() string { return "section" }

// headingRE matches a markdown ATX heading line: 1-6 leading '#' characters,
// then required whitespace, then the heading text, with any trailing
// whitespace stripped by the non-greedy body plus optional trailing
// whitespace group. (?m) makes ^ and $ match at line boundaries.
var headingRE = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+?)[ \t]*$`)

func (c *sectionChunker) Chunk(doc Document) []Chunk {
	type section struct {
		heading string // "" for text before the first heading
		text    string
	}

	body := doc.Body
	matches := headingRE.FindAllStringSubmatchIndex(body, -1)

	var sections []section
	if len(matches) == 0 {
		sections = append(sections, section{heading: "", text: body})
	} else {
		if first := matches[0][0]; first > 0 {
			sections = append(sections, section{heading: "", text: body[:first]})
		}
		for i, m := range matches {
			heading := body[m[2]:m[3]] // capture group 1: heading text, for the Section field
			sectionStart := m[0]       // start of the heading line itself, so Text keeps
			// the heading — losing it here would mean the word "Diagnosis" (etc.)
			// disappears from the chunked corpus entirely, since it would live
			// only in Section metadata that a naive concatenation never sees.
			contentEnd := len(body)
			if i+1 < len(matches) {
				contentEnd = matches[i+1][0]
			}
			sections = append(sections, section{heading: heading, text: body[sectionStart:contentEnd]})
		}
	}

	var chunks []Chunk
	for _, s := range sections {
		text := strings.TrimSpace(s.text)
		if text == "" {
			continue
		}
		for _, piece := range splitRunes(text, c.maxRunes) {
			piece = strings.TrimSpace(piece)
			if piece == "" {
				continue
			}
			chunks = append(chunks, Chunk{
				ID:      fmt.Sprintf("%s#%d", doc.ID, len(chunks)),
				DocID:   doc.ID,
				Title:   doc.Title,
				Section: s.heading,
				Text:    piece,
				Source:  doc.Source,
			})
		}
	}
	return chunks
}

// splitRunes splits text into pieces of at most maxRunes runes each,
// preserving order and content. maxRunes <= 0 means "no limit": the whole
// text comes back as a single piece.
func splitRunes(text string, maxRunes int) []string {
	if maxRunes <= 0 {
		return []string{text}
	}
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return []string{text}
	}
	var pieces []string
	for start := 0; start < len(runes); start += maxRunes {
		end := min(start+maxRunes, len(runes))
		pieces = append(pieces, string(runes[start:end]))
	}
	return pieces
}
