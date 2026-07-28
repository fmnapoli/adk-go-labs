// Lab 05, Exercício 4 — RAG fundamentos sobre PostgreSQL + pgvector.
//
// Este main.go é o main.go do lab (../../main.go), copiado quase byte a
// byte. Compare os dois arquivos: a tool search_runbooks, a Instruction do
// agente, o wiring do launcher, os subcomandos "ingest"/"console" — tudo
// idêntico. A ÚNICA diferença é qual Retriever/Ingester main() constrói:
//
//	lab (Qdrant):     rag.NewQdrantStore(ctx, qdrantConfig(), embedder)
//	este arquivo:     New(ctx, pgvectorConfig(), embedder)
//
// New devolve um *Store (pgvector.go, mesmo diretório/pacote) que implementa
// rag.Retriever e rag.Ingester sobre PostgreSQL + a extensão pgvector, em vez
// de sobre Qdrant. Nada além dessa linha de construção muda — nem a tool, nem
// o agente, nem o launcher precisam saber qual backend está por trás da
// interface. Essa é a prova, de ponta a ponta, do Exercício 4: rodar
// rag.RetrieverContract (o mesmo teste que o QdrantStore passa) contra este
// Store em pgvector_test.go, e rodar este mesmo agente contra ele aqui.
//
// Dois modos, iguais ao lab:
//
//	go run ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector ingest
//	go run ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector console
//
// Requer PostgreSQL + pgvector de pé (`make infra-up-pgvector`) e
// PGVECTOR_DSN configurado — ver .env.example.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

const (
	// corpusDir é resolvido contra a raiz do repo por rag.LoadCorpus,
	// independente do cwd de onde `go run` foi chamado — idêntico ao lab.
	corpusDir = "labs/05-rag-fundamentos/corpus"

	// tableName é a tabela que Store cria e usa (ver EnsureCollection em
	// pgvector.go). Papel equivalente ao collectionName do lab (Qdrant),
	// mas escopando uma TABELA em vez de uma collection.
	tableName = "adk_labs_05_runbooks"

	// embeddingDims, sectionChunkerMaxRunes, fixedChunkerSize,
	// fixedChunkerOverlap, defaultTopK e maxTopK são os MESMOS valores do
	// lab (../../main.go) — o pipeline de chunking/embeddings é
	// backend-agnóstico, só o armazenamento vetorial muda.
	embeddingDims = 768

	sectionChunkerMaxRunes = 1500
	fixedChunkerSize       = 500
	fixedChunkerOverlap    = 80

	defaultTopK = 5
	maxTopK     = 25
)

func main() {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "ingest" {
		if err := runIngest(ctx); err != nil {
			log.Fatalf("ingest failed: %v", err)
		}
		return
	}

	model := labkit.MustModel(ctx)

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		log.Fatalf("failed to build embedder: %v", err)
	}

	// A única linha diferente do lab: New (pgvector.go) em vez de
	// rag.NewQdrantStore. store satisfaz rag.Retriever e rag.Ingester do
	// mesmo jeito — newSearchRunbooksTool abaixo, copiada do lab, nem sabe
	// que o backend trocou.
	store, err := New(ctx, pgvectorConfig(), embedder)
	if err != nil {
		log.Fatalf("failed to build pgvector store: %v", err)
	}

	// EnsureCollection é idempotente (pgvector.go), então chamá-la aqui
	// também serve como health check: se o PostgreSQL não estiver de pé,
	// isto falha imediatamente com uma mensagem acionável — mesmo raciocínio
	// do lab, mensagem apontando para make infra-up-pgvector em vez de
	// infra-up.
	if err := store.EnsureCollection(ctx); err != nil {
		log.Fatalf("PostgreSQL/pgvector não respondeu (%v). Rode `make infra-up-pgvector` e tente de novo.", err)
	}

	searchTool, err := newSearchRunbooksTool(store)
	if err != nil {
		log.Fatalf("failed to create search_runbooks tool: %v", err)
	}

	a, err := llmagent.New(llmagent.Config{
		Name:  "runbook_assistant",
		Model: model,
		Description: "SRE assistant that answers questions about incidents and mitigations using " +
			"retrieval-augmented generation over the team's runbooks and postmortems.",
		Instruction: "You are an SRE assistant. You have NO built-in knowledge of this team's runbooks, " +
			"incidents or infrastructure — never answer from general knowledge about how PgBouncer, " +
			"Kafka, cert-manager, JWKS caching, etc. usually behave in general. " +
			"ALWAYS call search_runbooks before answering any question about an incident, a service, " +
			"a metric, or a mitigation, even if you think you already know the answer. " +
			"Leave the topK argument unset unless you have a specific reason to request more or fewer " +
			"results than the tool's default. " +
			"Every fact you state MUST be attributed to the chunk it came from: name the source file " +
			"and the section, e.g. \"segundo runbook-checkout-latency.md, seção Mitigation, ...\". " +
			"If search_runbooks returns nothing relevant to the question, say explicitly that you did " +
			"not find it in the corpus instead of guessing or filling gaps with plausible-sounding detail. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{searchTool},
	})
	if err != nil {
		log.Fatalf("failed to create agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(a)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// runIngest mirrors the lab's runIngest (../../main.go) exactly, down to the
// chunker selection and batching — only the store construction differs.
func runIngest(ctx context.Context) error {
	docs, err := rag.LoadCorpus(corpusDir)
	if err != nil {
		return fmt.Errorf("load corpus: %w", err)
	}

	chunker, err := newChunker()
	if err != nil {
		return err
	}

	var chunks []rag.Chunk
	for _, doc := range docs {
		chunks = append(chunks, chunker.Chunk(doc)...)
	}

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		return fmt.Errorf("build embedder: %w", err)
	}

	store, err := New(ctx, pgvectorConfig(), embedder)
	if err != nil {
		return fmt.Errorf("build pgvector store: %w", err)
	}
	defer store.Close()

	if err := store.EnsureCollection(ctx); err != nil {
		return fmt.Errorf("postgresql/pgvector não respondeu (rode `make infra-up-pgvector`): %w", err)
	}

	if err := store.Ingest(ctx, chunks); err != nil {
		return fmt.Errorf("ingest: %w", err)
	}

	fmt.Printf("ingest ok: %d documentos, %d chunks (chunker=%s), tabela %q\n",
		len(docs), len(chunks), chunker.Name(), tableName)
	return nil
}

// newChunker is identical to the lab's (../../main.go) — same env var, same
// defaults, same chunkers from the rag package.
func newChunker() (rag.Chunker, error) {
	switch v := os.Getenv("ADK_LAB_CHUNKER"); v {
	case "", "section":
		return rag.NewSectionChunker(sectionChunkerMaxRunes), nil
	case "fixed":
		return rag.NewFixedSizeChunker(fixedChunkerSize, fixedChunkerOverlap)
	default:
		return nil, fmt.Errorf("unknown ADK_LAB_CHUNKER %q, want \"fixed\" or \"section\"", v)
	}
}

// embedModel is identical to the lab's (../../main.go).
func embedModel() string {
	if m := os.Getenv("ADK_LAB_EMBED_MODEL"); m != "" {
		return m
	}
	return rag.DefaultEmbeddingModel
}

// pgvectorConfig reads PGVECTOR_DSN (the same variable .env.example
// declares) — the pgvector twin of the lab's qdrantConfig (../../main.go),
// which reads QDRANT_URL instead.
func pgvectorConfig() Config {
	return Config{
		DSN:   os.Getenv("PGVECTOR_DSN"),
		Table: tableName,
	}
}

// SearchRunbooksArgs, RunbookHit, SearchRunbooksResult and
// newSearchRunbooksTool below are byte-for-byte the lab's (../../main.go).
// They are copied here, not imported, because the lab's main package isn't
// importable (it's package main) — the duplication is the point: it's what
// proves the tool layer needs no changes at all when the Retriever
// implementation underneath it changes.

// SearchRunbooksArgs are the parameters of the search_runbooks tool.
type SearchRunbooksArgs struct {
	Query string `json:"query" jsonschema:"Natural-language search query — the user's question or the symptom being investigated, e.g. 'high latency in checkout-api'"`
	TopK  int    `json:"topK,omitempty" jsonschema:"How many results to return. Leave unset (0) to use the tool's default; only set this if you have a specific reason to want more or fewer results."`
}

// RunbookHit is one retrieved chunk, with everything needed to cite it.
type RunbookHit struct {
	Title   string  `json:"title"`
	Section string  `json:"section"`
	Source  string  `json:"source"`
	Text    string  `json:"text"`
	Score   float32 `json:"score"`
}

// SearchRunbooksResult is what the tool returns to the model.
type SearchRunbooksResult struct {
	Results []RunbookHit `json:"results"`
}

// newSearchRunbooksTool wraps retriever behind functiontool.New. retriever
// is typed as rag.Retriever, not *Store — this function has no idea it is
// being handed a pgvector-backed implementation instead of the lab's
// Qdrant-backed one, which is exactly the point of Exercício 4.
func newSearchRunbooksTool(retriever rag.Retriever) (tool.Tool, error) {
	return functiontool.New(functiontool.Config{
		Name: "search_runbooks",
		Description: "Searches the SRE runbook and postmortem corpus for text relevant to a query, " +
			"using embedding similarity — not keyword matching. Returns the matching chunks with the " +
			"source file, section heading and relevance score of each; use those to cite exactly " +
			"where every fact in your answer came from.",
	}, func(ctx agent.Context, args SearchRunbooksArgs) (SearchRunbooksResult, error) {
		topK := args.TopK
		if topK <= 0 {
			topK = defaultTopK
		}
		if topK > maxTopK {
			topK = maxTopK
		}

		results, err := retriever.Retrieve(ctx, args.Query, topK)
		if err != nil {
			return SearchRunbooksResult{}, fmt.Errorf("retrieve: %w", err)
		}

		hits := make([]RunbookHit, len(results))
		for i, r := range results {
			hits[i] = RunbookHit{
				Title:   r.Chunk.Title,
				Section: r.Chunk.Section,
				Source:  r.Chunk.Source,
				Text:    r.Chunk.Text,
				Score:   r.Score,
			}
		}
		return SearchRunbooksResult{Results: hits}, nil
	})
}
