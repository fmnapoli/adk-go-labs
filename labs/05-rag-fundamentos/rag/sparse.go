package rag

import (
	"hash/fnv"
	"math"
	"regexp"
	"sort"
	"strings"
)

// DefaultSparseDim is the recommended dim for NewBM25Encoder: the number of
// hash buckets terms are folded into.
//
// Sparse indices come from hashing terms (see hashTerm below), not from
// assigning each distinct term its own slot, so two unrelated terms can
// collide into the same bucket — the classic hashing-trick trade-off. A
// small dim makes collisions likely (deliberately exercised by
// sparse_test.go's collision-merging test with dim=4); too large wastes
// memory for no benefit on a small corpus. 2^18 (262144) buckets keeps
// collisions rare for a corpus in the thousands-of-unique-terms range —
// comfortably above the few hundred terms Lab 05's six-document corpus
// produces, with headroom for a lab learner's larger corpus — while staying
// small enough that Qdrant's sparse index for it is cheap. Callers with a
// much larger corpus should pass a larger dim explicitly.
const DefaultSparseDim = 1 << 18

// SparseVector is a term-frequency style sparse representation: parallel
// slices of dimension indices and weights, which is what Qdrant's sparse
// vector API consumes.
//
// Indices is always strictly ascending with no repeats — Qdrant rejects a
// sparse vector that violates either property, so encoders in this package
// merge (sum) any weights that hash into the same index rather than ever
// emitting a duplicate.
type SparseVector struct {
	Indices []uint32
	Values  []float32
}

// SparseEncoder turns text into a sparse vector. Kept as an interface so the
// lab can swap a naive TF encoder for BM25 without touching the store.
type SparseEncoder interface {
	Name() string
	EncodeDocument(text string) SparseVector
	EncodeQuery(text string) SparseVector
}

// tokenRE splits text into terms: maximal runs of Unicode letters and
// digits, discarding everything else (punctuation, markdown syntax,
// whitespace). Matching is done against an already-lowercased copy of the
// text (see tokenize), so tokenRE itself never needs a case-insensitive
// flag, and the same word in different casing always produces the same
// term.
var tokenRE = regexp.MustCompile(`[\p{L}\p{N}]+`)

// tokenize splits text into lowercased terms, in the order they occur, with
// repeats kept (a term used twice appears twice). Empty or punctuation-only
// text produces a nil slice, never a panic.
func tokenize(text string) []string {
	return tokenRE.FindAllString(strings.ToLower(text), -1)
}

// hashTerm folds term into one of dim buckets with FNV-1a, the same
// hash/fnv package this repository's other deterministic-vector test fixture
// (fakeEmbedder in retriever_test.go) already relies on for "same input,
// same output, always". dim must be > 0 — NewBM25Encoder guarantees that.
func hashTerm(term string, dim uint32) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(term)) // hash.Hash.Write never returns an error
	return h.Sum32() % dim
}

// bm25IDF is the smoothed inverse document frequency BM25 uses:
// ln(1 + (n-df+0.5)/(df+0.5)). Unlike the classic Robertson/Sparck-Jones
// formula (ln((n-df+0.5)/(df+0.5)), no "+1"), this variant never goes
// negative: as df approaches n (a term in every document), the ratio
// approaches 0 from above and ln(1+0) = 0, so the term's weight decays
// toward zero instead of going negative and actively penalizing documents
// that contain it. That is what lets IDF alone act as a stopword filter —
// terms in the whole corpus contribute ~nothing to any score — without
// ever flipping the "higher score is better" convention this package's
// scores all share.
func bm25IDF(n, df int) float64 {
	return math.Log1p((float64(n-df) + 0.5) / (float64(df) + 0.5))
}

// bm25Encoder is a BM25 sparse encoder over a fixed, hashed vocabulary. It
// implements SparseEncoder.
type bm25Encoder struct {
	dim   uint32
	k1    float64
	b     float64
	n     int            // number of documents the vocabulary was built from
	df    map[string]int // document frequency per raw term, before hashing
	avgdl float64        // average document length (tokens, with repeats) across the corpus
}

// NewBM25Encoder builds a BM25 encoder over a fixed vocabulary hashed into
// dim buckets. k1 and b are the usual BM25 knobs (k1 controls term-frequency
// saturation, typically 1.2-2.0; b controls document-length normalization
// strength, in [0, 1], typically 0.75). corpus is the set of documents used
// to compute each term's document frequency (and hence its IDF) and the
// corpus's average document length; it is typically every chunk's Text, but
// nothing here requires that — any representative sample of the documents
// EncodeDocument will later be called on works.
//
// dim must be > 0; NewBM25Encoder panics otherwise, since a zero-bucket
// vocabulary can't hash anything (this mirrors NewFixedSizeChunker's
// programmer-error checks elsewhere in this package, except those return an
// error because their callers can act on a bad size/overlap combination at
// runtime — a dim of 0 is always a caller bug, not a runtime condition).
// See DefaultSparseDim for a reasonable choice, and its doc comment for why.
//
// k1 and b are NOT validated. Values outside their usual ranges are not
// rejected, and one of them degrades quietly: a negative k1 makes the BM25
// numerator idf*(tf*(k1+1)) evaluate to zero for every term, so
// EncodeDocument returns an empty vector rather than an error. An empty
// document vector is not a crash, but it is invisible in the index — the
// chunk is ingested and never matches anything. If you make k1 or b
// configurable from outside this package, validate them at that boundary.
func NewBM25Encoder(dim uint32, k1, b float64, corpus []string) SparseEncoder {
	if dim == 0 {
		panic("rag: NewBM25Encoder: dim must be > 0")
	}

	df := make(map[string]int)
	var totalTokens int
	for _, doc := range corpus {
		tokens := tokenize(doc)
		totalTokens += len(tokens)

		seen := make(map[string]bool, len(tokens))
		for _, term := range tokens {
			if !seen[term] {
				seen[term] = true
				df[term]++
			}
		}
	}

	var avgdl float64
	if n := len(corpus); n > 0 {
		avgdl = float64(totalTokens) / float64(n)
	}

	return &bm25Encoder{
		dim:   dim,
		k1:    k1,
		b:     b,
		n:     len(corpus),
		df:    df,
		avgdl: avgdl,
	}
}

func (e *bm25Encoder) Name() string { return "bm25" }

// idf returns the term's IDF against the corpus this encoder was built
// from. A term never seen in that corpus is treated as df=0 (the most
// informative case: as rare as a term can be), which also means a query
// term absent from the corpus still gets a well-defined, maximal weight
// instead of silently vanishing from the query's sparse vector.
func (e *bm25Encoder) idf(term string) float64 {
	return bm25IDF(e.n, e.df[term]) // e.df[term] is 0 for an unseen term
}

// EncodeDocument scores each term with full BM25: IDF times a
// term-frequency-saturation curve that also normalizes for this document's
// length relative to the corpus average (the k1*(1-b+b*dl/avgdl)
// denominator term). Long documents don't win purely by repeating terms
// more often than a short, focused one — that normalization is why.
func (e *bm25Encoder) EncodeDocument(text string) SparseVector {
	return e.encode(text, func(tf, dl int, idf float64) float64 {
		lengthNorm := 1.0
		if e.avgdl > 0 {
			lengthNorm = 1 - e.b + e.b*(float64(dl)/e.avgdl)
		}
		return idf * (float64(tf) * (e.k1 + 1)) / (float64(tf) + e.k1*lengthNorm)
	})
}

// EncodeQuery scores each term by its IDF times its raw frequency within the
// query text. It deliberately skips the document-length normalization
// EncodeDocument applies: a query is not a member of the corpus the encoder
// was built from, it has no meaningful position relative to avgdl, and
// queries are short enough that saturating repeated terms buys nothing. This
// is the one place EncodeQuery and EncodeDocument are documented to diverge;
// TestBM25Encoder_QueryAndDocumentDiffer in sparse_test.go asserts exactly
// this difference.
func (e *bm25Encoder) EncodeQuery(text string) SparseVector {
	return e.encode(text, func(tf, _ int, idf float64) float64 {
		return idf * float64(tf)
	})
}

// encode is the shared tokenize-weigh-hash-merge-sort pipeline behind both
// EncodeDocument and EncodeQuery; weight computes one term's score from its
// frequency in text (tf), the text's total token count (dl), and the term's
// corpus IDF.
//
// Two things here are what make the result deterministic and Qdrant-safe:
//
//   - terms are visited in sorted order (not map iteration order) while
//     accumulating into the per-bucket weight map, so summing collided
//     terms' weights happens in the same order on every call regardless of
//     Go's randomized map iteration — floating-point addition is not
//     perfectly associative, so a different visiting order could otherwise
//     produce a different last-bit result for the same input;
//   - the final Indices come from sorting the accumulated buckets, not from
//     the order terms were visited in, which is what guarantees strictly
//     ascending, duplicate-free indices even when several terms hash into
//     the same bucket.
func (e *bm25Encoder) encode(text string, weight func(tf, dl int, idf float64) float64) SparseVector {
	tokens := tokenize(text)
	if len(tokens) == 0 {
		return SparseVector{}
	}

	tf := make(map[string]int, len(tokens))
	for _, tok := range tokens {
		tf[tok]++
	}
	terms := make([]string, 0, len(tf))
	for term := range tf {
		terms = append(terms, term)
	}
	sort.Strings(terms)

	dl := len(tokens)
	weights := make(map[uint32]float64, len(terms))
	for _, term := range terms {
		w := weight(tf[term], dl, e.idf(term))
		if w == 0 {
			continue
		}
		weights[hashTerm(term, e.dim)] += w
	}
	if len(weights) == 0 {
		return SparseVector{}
	}

	indices := make([]uint32, 0, len(weights))
	for idx := range weights {
		indices = append(indices, idx)
	}
	sort.Slice(indices, func(i, j int) bool { return indices[i] < indices[j] })

	values := make([]float32, len(indices))
	for i, idx := range indices {
		values[i] = float32(weights[idx])
	}
	return SparseVector{Indices: indices, Values: values}
}
