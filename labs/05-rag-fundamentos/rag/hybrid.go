package rag

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/qdrant/go-client/qdrant"
)

// hybridDenseVectorName and hybridSparseVectorName are the named vectors
// inside a HybridStore's collection. Qdrant requires every vector in a
// collection with more than one vector "slot" to be named — there is no
// implicit default once a second vector type is added — so both the dense
// embedding and the sparse (BM25) encoding live side by side under these
// names, in the SAME point, instead of two collections that would need to be
// kept in sync by hand.
const (
	hybridDenseVectorName  = "dense"
	hybridSparseVectorName = "sparse"
)

// hybridIngestBatchSize mirrors qdrantIngestBatchSize/embedBatchSize: one
// embedding batch becomes one upsert batch.
const hybridIngestBatchSize = embedBatchSize

// hybridPrefetchFactor oversamples each branch (dense, sparse) of a fused
// query relative to the caller's topK before RRF combines them. Fusion needs
// more raw candidates per branch than the final cutoff: a chunk that is, say,
// dense-rank 1 but sparse-rank 40 still deserves a decent fused rank, but
// only if the sparse branch's candidate list was large enough to include it
// at rank 40 in the first place. A prefetch limit equal to topK would let
// each branch see only the OTHER branch's near-misses, defeating the point of
// fusing two different rankings. 4x is a conservative starting point for a
// lab-sized corpus, not a measured optimum for a production index.
const hybridPrefetchFactor = 4

// HybridStore is a Retriever and Ingester backed by a single Qdrant
// collection holding both a dense (embedding) vector and a sparse (BM25-
// style) vector per point, fused server-side with Reciprocal Rank Fusion
// (RRF) via Qdrant's Query API. See NewHybridStore.
//
// Score convention, and where HybridStore breaks it: every other Retriever
// in this package returns a Result.Score that is a genuine similarity
// (cosine, in [-1, 1]) — higher is better, and comparable across calls to
// the SAME backend. HybridStore.Retrieve's Score is an RRF fusion score
// instead: a sum of 1/(rank+k) terms across the dense and sparse
// candidate lists. It still obeys "higher is better" (RetrieverContract
// depends on that), but its scale has no relationship to a cosine
// similarity and is not comparable to QdrantStore's Score, to another
// query's HybridStore Score, or to anything except the RELATIVE ordering it
// produced within one call. RRF fuses by POSITION (rank), not by score
// magnitude — that is precisely what makes it immune to the dense and
// sparse branches living on incomparable scales in the first place, and
// exactly why comparing raw scores ACROSS configurations is invalid.
// Lab 12 compares rankings and Evaluate's metrics (hit rate@k, MRR) across
// configurations, never Result.Score itself.
type HybridStore struct {
	client     *qdrant.Client
	collection string
	emb        Embedder
	enc        SparseEncoder
}

// NewHybridStore connects to Qdrant and returns a store that reads and
// writes cfg.Collection using emb for dense vectors and enc for sparse
// vectors. Like NewQdrantStore, it does not create the collection — call
// EnsureCollection before Ingest.
func NewHybridStore(_ context.Context, cfg QdrantConfig, emb Embedder, enc SparseEncoder) (*HybridStore, error) {
	if cfg.Collection == "" {
		return nil, fmt.Errorf("rag: QdrantConfig.Collection is required")
	}
	if emb == nil {
		return nil, fmt.Errorf("rag: HybridStore requires a non-nil Embedder")
	}
	if enc == nil {
		return nil, fmt.Errorf("rag: HybridStore requires a non-nil SparseEncoder")
	}

	addr := cfg.Addr
	if addr == "" {
		addr = "localhost:6334"
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("rag: parse QdrantConfig.Addr %q: %w", addr, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, fmt.Errorf("rag: parse QdrantConfig.Addr port %q: %w", addr, err)
	}

	client, err := qdrant.NewClient(&qdrant.Config{
		Host:   host,
		Port:   port,
		APIKey: cfg.APIKey,
	})
	if err != nil {
		return nil, fmt.Errorf("rag: connect to qdrant at %q: %w", addr, err)
	}

	return &HybridStore{client: client, collection: cfg.Collection, emb: emb, enc: enc}, nil
}

// Close tears down the underlying gRPC connection.
func (s *HybridStore) Close() error {
	return s.client.Close()
}

// EnsureCollection creates the collection with a named dense vector (sized
// for s.emb's dimensions, cosine distance) and a named sparse vector, if the
// collection doesn't already exist. Idempotent: safe to call on every
// startup.
//
// The sparse vector's Modifier is left at its default (Modifier_None), not
// Modifier_Idf: Qdrant's IDF modifier reweights raw term-frequency sparse
// vectors AT QUERY TIME, but this package's SparseEncoder (see sparse.go)
// already bakes full BM25 — including its own IDF term — into every vector
// it produces, document and query alike. Turning on Qdrant's modifier too
// would apply IDF twice.
func (s *HybridStore) EnsureCollection(ctx context.Context) error {
	exists, err := s.client.CollectionExists(ctx, s.collection)
	if err != nil {
		return fmt.Errorf("rag: check collection %q exists: %w", s.collection, err)
	}
	if exists {
		return nil
	}

	err = s.client.CreateCollection(ctx, &qdrant.CreateCollection{
		CollectionName: s.collection,
		VectorsConfig: qdrant.NewVectorsConfigMap(map[string]*qdrant.VectorParams{
			hybridDenseVectorName: {
				Size:     uint64(s.emb.Dimensions()),
				Distance: qdrant.Distance_Cosine,
			},
		}),
		SparseVectorsConfig: qdrant.NewSparseVectorsConfig(map[string]*qdrant.SparseVectorParams{
			hybridSparseVectorName: {},
		}),
	})
	if err != nil {
		return fmt.Errorf("rag: create hybrid collection %q: %w", s.collection, err)
	}
	return nil
}

// Ingest embeds and sparse-encodes chunks in batches and upserts them into
// the collection, one point per chunk carrying BOTH named vectors. Like
// QdrantStore.Ingest, the point ID is derived deterministically from each
// Chunk.ID (chunkPointID, qdrant.go), so re-ingesting the same corpus
// updates existing points instead of duplicating them.
func (s *HybridStore) Ingest(ctx context.Context, chunks []Chunk) error {
	if len(chunks) == 0 {
		return nil
	}

	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	vecs, err := s.emb.EmbedDocuments(ctx, texts)
	if err != nil {
		return fmt.Errorf("rag: embed %d chunks: %w", len(chunks), err)
	}
	if len(vecs) != len(chunks) {
		return fmt.Errorf("rag: embed %d chunks: got %d vectors back", len(chunks), len(vecs))
	}

	points := make([]*qdrant.PointStruct, len(chunks))
	for i, c := range chunks {
		sparse := s.enc.EncodeDocument(c.Text)
		points[i] = &qdrant.PointStruct{
			Id: qdrant.NewID(chunkPointID(c.ID)),
			Vectors: qdrant.NewVectorsMap(map[string]*qdrant.Vector{
				hybridDenseVectorName:  qdrant.NewVectorDense(vecs[i]),
				hybridSparseVectorName: qdrant.NewVectorSparse(sparse.Indices, sparse.Values),
			}),
			Payload: map[string]*qdrant.Value{
				qdrantChunkIDKey: qdrant.NewValueString(c.ID),
				"doc_id":         qdrant.NewValueString(c.DocID),
				"title":          qdrant.NewValueString(c.Title),
				"section":        qdrant.NewValueString(c.Section),
				"text":           qdrant.NewValueString(c.Text),
				"source":         qdrant.NewValueString(c.Source),
			},
		}
	}

	for start := 0; start < len(points); start += hybridIngestBatchSize {
		end := min(start+hybridIngestBatchSize, len(points))
		if _, err := s.client.Upsert(ctx, &qdrant.UpsertPoints{
			CollectionName: s.collection,
			Points:         points[start:end],
		}); err != nil {
			return fmt.Errorf("rag: upsert points [%d:%d): %w", start, end, err)
		}
	}
	return nil
}

// Retrieve issues ONE Qdrant Query with two Prefetch branches — dense
// (NewQueryDense over the embedded query, Using hybridDenseVectorName) and
// sparse (NewQuerySparse over the BM25-encoded query, Using
// hybridSparseVectorName) — fused server-side by NewQueryFusion(Fusion_RRF).
// The fusion itself happens inside Qdrant, not in this package: there is no
// Go-side RRF implementation to maintain or keep in sync with Qdrant's own.
//
// See the HybridStore doc comment for why the returned Result.Score is an
// RRF fusion score, not a similarity, and must not be compared across
// configurations.
func (s *HybridStore) Retrieve(ctx context.Context, query string, topK int) ([]Result, error) {
	if topK <= 0 {
		return nil, fmt.Errorf("rag: topK must be > 0, got %d", topK)
	}
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("rag: query must not be empty")
	}

	qvec, err := s.emb.EmbedQuery(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("rag: embed query: %w", err)
	}
	sparse := s.enc.EncodeQuery(query)

	limit := uint64(topK)
	prefetchLimit := limit * hybridPrefetchFactor
	denseUsing := hybridDenseVectorName
	sparseUsing := hybridSparseVectorName

	scored, err := s.client.Query(ctx, &qdrant.QueryPoints{
		CollectionName: s.collection,
		Prefetch: []*qdrant.PrefetchQuery{
			{
				Query: qdrant.NewQueryDense(qvec),
				Using: &denseUsing,
				Limit: &prefetchLimit,
			},
			{
				Query: qdrant.NewQuerySparse(sparse.Indices, sparse.Values),
				Using: &sparseUsing,
				Limit: &prefetchLimit,
			},
		},
		Query:       qdrant.NewQueryFusion(qdrant.Fusion_RRF),
		Limit:       &limit,
		WithPayload: qdrant.NewWithPayload(true),
	})
	if err != nil {
		return nil, fmt.Errorf("rag: hybrid query collection %q: %w", s.collection, err)
	}

	results := make([]Result, 0, len(scored))
	for _, sp := range scored {
		c, err := chunkFromPayload(sp.Payload)
		if err != nil {
			return nil, fmt.Errorf("rag: decode point %s: %w", sp.GetId().String(), err)
		}
		results = append(results, Result{Chunk: c, Score: sp.Score})
	}
	return results, nil
}
