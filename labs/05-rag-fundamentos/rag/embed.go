package rag

import (
	"context"
	"fmt"

	"google.golang.org/genai"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// DefaultEmbeddingModel is used when a lab doesn't need to pin a specific
// embedding model.
//
// Unlike labkit.DefaultModel / labkit.DefaultVertexModel, a single name
// works on both backends here: "gemini-embedding-001" is already a fully
// versioned resource name, not a "-latest" alias, so the reason Vertex AI
// needs its own chat-model default (see labkit.DefaultVertexModel) doesn't
// apply to embeddings. Verified directly against both the Gemini API
// (GEMINI_API_KEY) and Vertex AI (ADC) while building this lab — see the
// Task 4 report for the raw output.
const DefaultEmbeddingModel = "gemini-embedding-001"

// embedBatchSize caps how many texts go into a single EmbedContent call.
// EmbedContent accepts a []*genai.Content, so batching amortizes one network
// round trip across many chunks instead of paying per-chunk latency — a real
// corpus has thousands of chunks, and issuing one call each would be both
// slow and, on a metered API, needlessly expensive. 32 is a conservative
// starting point, not a measured optimum; raise it if profiling shows this
// isn't the bottleneck.
const embedBatchSize = 32

// Embedder turns text into vectors. Separate from Retriever so the Lab 12
// hybrid retriever can reuse it, and so tests can fake it.
type Embedder interface {
	// Dimensions reports the vector width, needed to create the collection.
	Dimensions() int
	// EmbedDocuments embeds text destined for the index.
	EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error)
	// EmbedQuery embeds a search query. Gemini uses a different task type for
	// queries than for documents, and mixing them measurably degrades recall.
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
}

// geminiEmbedder implements Embedder over genai.Client.Models.EmbedContent.
type geminiEmbedder struct {
	client *genai.Client
	model  string
	dims   int
}

// NewGeminiEmbedder builds an Embedder backed by the Gemini embeddings API.
// model is typically DefaultEmbeddingModel. dims is passed as
// EmbedContentConfig.OutputDimensionality on every call, so every vector
// this Embedder produces — documents and queries alike — has the same
// width; Qdrant collections require a fixed vector size.
//
// Credentials follow the same precedence as labkit.Model: GOOGLE_API_KEY in
// the environment (AI Studio), or GOOGLE_GENAI_USE_VERTEXAI=1/true for
// Vertex AI via Application Default Credentials.
func NewGeminiEmbedder(ctx context.Context, model string, dims int) (Embedder, error) {
	if model == "" {
		return nil, fmt.Errorf("rag: embedding model name is required")
	}
	if dims <= 0 {
		return nil, fmt.Errorf("rag: embedding dims must be > 0, got %d", dims)
	}
	client, err := labkit.GenaiClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("rag: build genai client: %w", err)
	}
	return &geminiEmbedder{client: client, model: model, dims: dims}, nil
}

func (e *geminiEmbedder) Dimensions() int { return e.dims }

func (e *geminiEmbedder) EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error) {
	return e.embed(ctx, texts, "RETRIEVAL_DOCUMENT")
}

func (e *geminiEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vecs, err := e.embed(ctx, []string{text}, "RETRIEVAL_QUERY")
	if err != nil {
		return nil, err
	}
	return vecs[0], nil
}

// embed sends texts to the Gemini embeddings API in batches of embedBatchSize,
// tagging every request with taskType. It returns one vector per input text,
// in the same order.
//
// The batching itself (splitting texts into groups, reassembling results in
// order, catching a partial/dropped batch) is factored out into batchEmbed
// below, which takes the transport as a plain function value instead of
// reaching for e.client directly. That split exists so the batching loop's
// boundary math — the part most likely to hide an off-by-one — can be unit
// tested against a fake transport, with no genai.Client and no network; see
// embed_test.go.
func (e *geminiEmbedder) embed(ctx context.Context, texts []string, taskType string) ([][]float32, error) {
	return batchEmbed(ctx, texts, taskType, embedBatchSize, e.sendBatch)
}

// sendBatch is the transport half of embed: it embeds a single batch (already
// sized to at most embedBatchSize by batchEmbed) via one EmbedContent call and
// returns one vector per text in batch, in the same order the API returned
// them.
func (e *geminiEmbedder) sendBatch(ctx context.Context, batch []string, taskType string) ([][]float32, error) {
	dims := int32(e.dims)
	contents := make([]*genai.Content, len(batch))
	for i, text := range batch {
		contents[i] = genai.NewContentFromText(text, "")
	}

	resp, err := e.client.Models.EmbedContent(ctx, e.model, contents, &genai.EmbedContentConfig{
		TaskType:             taskType,
		OutputDimensionality: &dims,
	})
	if err != nil {
		return nil, err
	}

	out := make([][]float32, len(resp.Embeddings))
	for i, emb := range resp.Embeddings {
		out[i] = emb.Values
	}
	return out, nil
}

// batchEmbed splits texts into consecutive groups of at most batchSize and
// calls send once per group, concatenating the results back into a single
// slice whose order matches texts. It has no dependency on genai.Client or
// the network — send is a plain function value — which is what lets
// embed_test.go exercise the batch-boundary math (exact multiples of
// batchSize, remainders, inputs smaller than one batch, empty input, and
// that ordering survives batch boundaries) with a fake send instead of a
// live embeddings API.
func batchEmbed(
	ctx context.Context,
	texts []string,
	taskType string,
	batchSize int,
	send func(ctx context.Context, batch []string, taskType string) ([][]float32, error),
) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += batchSize {
		end := min(start+batchSize, len(texts))
		batch := texts[start:end]

		vecs, err := send(ctx, batch, taskType)
		if err != nil {
			return nil, fmt.Errorf("rag: embed batch [%d:%d): %w", start, end, err)
		}
		if len(vecs) != len(batch) {
			return nil, fmt.Errorf("rag: embed batch [%d:%d): got %d embeddings for %d texts",
				start, end, len(vecs), len(batch))
		}
		out = append(out, vecs...)
	}
	return out, nil
}
