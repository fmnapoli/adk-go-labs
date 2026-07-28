package rag

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/qdrant/go-client/qdrant"
)

// qdrantIngestBatchSize caps how many points go into a single Upsert call,
// mirroring embedBatchSize so the embed-then-upsert loop stays in lockstep:
// each embedding batch becomes exactly one upsert batch, rather than the two
// being tuned independently for no reason.
const qdrantIngestBatchSize = embedBatchSize

// qdrantChunkIDKey is the payload field that carries the original Chunk.ID.
// It has to be stored explicitly: the derived point ID (see chunkPointID) is
// a one-way hash, so without this the original ID could not be recovered
// from a Qdrant response.
const qdrantChunkIDKey = "chunk_id"

// qdrantNamespace scopes the deterministic point IDs this package derives
// from Chunk.ID (see chunkPointID). It is an arbitrary, fixed UUID with no
// meaning beyond keeping this package's IDs out of the same hash space as
// any other producer that might write UUIDv5 points into the same
// collection. Changing it would change every derived point ID, which would
// turn the next ingest into a mass duplication instead of an update — so
// once set, this must not change.
var qdrantNamespace = uuid.MustParse("6f9c2b3a-1b1a-4b8e-9e2b-2f7a2c9b5a10")

// chunkPointID derives a Qdrant point ID deterministically from a Chunk.ID.
//
// Chunk.ID looks like "doc#3" — not a form Qdrant accepts, since Qdrant point
// IDs must be either a UUID or an unsigned 64-bit integer. Hashing it into a
// UUIDv5 (deterministic: same input, same output, always) means re-ingesting
// the same corpus produces the same point IDs every time, so Upsert *updates*
// the existing points instead of duplicating them. This is what makes
// re-ingestion idempotent.
func chunkPointID(chunkID string) string {
	return uuid.NewSHA1(qdrantNamespace, []byte(chunkID)).String()
}

// QdrantConfig configures a QdrantStore's connection.
type QdrantConfig struct {
	// Addr is "host:port" for Qdrant's gRPC endpoint (not the REST/dashboard
	// port). Defaults to "localhost:6334", matching docker-compose.yml.
	Addr       string
	APIKey     string
	Collection string
}

// QdrantStore is a Retriever and Ingester backed by a real Qdrant instance.
type QdrantStore struct {
	client     *qdrant.Client
	collection string
	emb        Embedder
}

// NewQdrantStore connects to Qdrant and returns a store that reads and writes
// cfg.Collection using emb for both document and query embeddings. It does
// not create the collection — call EnsureCollection before Ingest.
func NewQdrantStore(_ context.Context, cfg QdrantConfig, emb Embedder) (*QdrantStore, error) {
	if cfg.Collection == "" {
		return nil, fmt.Errorf("rag: QdrantConfig.Collection is required")
	}
	if emb == nil {
		return nil, fmt.Errorf("rag: QdrantStore requires a non-nil Embedder")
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

	return &QdrantStore{client: client, collection: cfg.Collection, emb: emb}, nil
}

// Close tears down the underlying gRPC connection.
func (s *QdrantStore) Close() error {
	return s.client.Close()
}

// EnsureCollection creates the collection sized for s.emb's dimensions if it
// doesn't already exist. It is idempotent: safe to call on every startup.
func (s *QdrantStore) EnsureCollection(ctx context.Context) error {
	exists, err := s.client.CollectionExists(ctx, s.collection)
	if err != nil {
		return fmt.Errorf("rag: check collection %q exists: %w", s.collection, err)
	}
	if exists {
		return nil
	}

	err = s.client.CreateCollection(ctx, &qdrant.CreateCollection{
		CollectionName: s.collection,
		VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
			Size:     uint64(s.emb.Dimensions()),
			Distance: qdrant.Distance_Cosine,
		}),
	})
	if err != nil {
		return fmt.Errorf("rag: create collection %q: %w", s.collection, err)
	}
	return nil
}

// Ingest embeds chunks in batches and upserts them into the collection. The
// point ID is derived deterministically from each Chunk.ID (see
// chunkPointID), so ingesting the same corpus again updates the existing
// points in place instead of duplicating them.
func (s *QdrantStore) Ingest(ctx context.Context, chunks []Chunk) error {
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
		points[i] = &qdrant.PointStruct{
			Id:      qdrant.NewID(chunkPointID(c.ID)),
			Vectors: qdrant.NewVectorsDense(vecs[i]),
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

	for start := 0; start < len(points); start += qdrantIngestBatchSize {
		end := min(start+qdrantIngestBatchSize, len(points))
		if _, err := s.client.Upsert(ctx, &qdrant.UpsertPoints{
			CollectionName: s.collection,
			Points:         points[start:end],
		}); err != nil {
			return fmt.Errorf("rag: upsert points [%d:%d): %w", start, end, err)
		}
	}
	return nil
}

// Retrieve embeds query and runs a nearest-neighbor search against the
// collection, reassembling each Chunk from the point's payload.
func (s *QdrantStore) Retrieve(ctx context.Context, query string, topK int) ([]Result, error) {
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

	limit := uint64(topK)
	scored, err := s.client.Query(ctx, &qdrant.QueryPoints{
		CollectionName: s.collection,
		Query:          qdrant.NewQueryDense(qvec),
		Limit:          &limit,
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil {
		return nil, fmt.Errorf("rag: query collection %q: %w", s.collection, err)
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

// chunkFromPayload rebuilds a Chunk from a Qdrant point payload written by
// Ingest. It requires qdrantChunkIDKey; the other fields default to "" if
// somehow absent rather than failing the whole read, since Chunk.ID alone is
// enough to identify the result.
func chunkFromPayload(payload map[string]*qdrant.Value) (Chunk, error) {
	id, ok := payload[qdrantChunkIDKey]
	if !ok {
		return Chunk{}, fmt.Errorf("payload missing %q", qdrantChunkIDKey)
	}
	return Chunk{
		ID:      id.GetStringValue(),
		DocID:   payload["doc_id"].GetStringValue(),
		Title:   payload["title"].GetStringValue(),
		Section: payload["section"].GetStringValue(),
		Text:    payload["text"].GetStringValue(),
		Source:  payload["source"].GetStringValue(),
	}, nil
}
