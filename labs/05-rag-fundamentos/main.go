// Lab 05 — RAG fundamentos (Qdrant).
//
// O ADK Go não abstrai vector store: não existe um pacote "rag" no SDK,
// nenhum Retriever embutido, nada parecido com o que outros frameworks
// chamam de "RAG integration". Isso não é uma lacuna — é escopo. RAG é
// pipeline de DADOS (chunking, embeddings, ingestão, busca por similaridade),
// não uma preocupação de orquestração de agente, e orquestração de agente é
// o que o ADK resolve. O que o ADK oferece de verdade para este problema é o
// mesmo ponto de entrada de qualquer outra capacidade externa: uma tool
// comum, como as dos Labs 01 e 03.
//
// O pacote rag/ (partes A e B deste lab) implementa tudo o resto à mão,
// atrás de uma interface Retriever que É DO LAB, não do ADK. Este arquivo faz
// a parte C: expõe esse Retriever ao modelo via functiontool.New.
//
// Dois modos:
//
//	go run ./labs/05-rag-fundamentos ingest
//	  Carrega o corpus (rag.LoadCorpus), aplica o chunker escolhido por
//	  ADK_LAB_CHUNKER (fixed|section, default section), embute cada chunk e
//	  faz upsert no Qdrant. Sai ANTES de subir qualquer agente — "ingest" não
//	  é um modo de conversa, é uma tarefa de dados offline que só precisa
//	  rodar de novo quando o corpus muda.
//
//	go run ./labs/05-rag-fundamentos console
//	  Sobe o agente com a tool search_runbooks, que expõe o rag.Retriever ao
//	  modelo. Requer que "ingest" já tenha rodado — ver Troubleshooting no
//	  README se a resposta vier genérica ou vazia.
//
// Se o Qdrant não responder em nenhum dos dois modos, o processo falha alto
// e cedo com uma mensagem mandando rodar `make infra-up` — não existe
// fallback silencioso para um retriever em memória. Um agente respondendo
// com um retriever diferente do que o operador pensa que está no ar é pior
// do que o processo simplesmente não subir.
//
// Pergunta para experimentar (a resposta deve citar o arquivo de origem e a
// seção — ver README, Critérios de sucesso):
//
//	como mitigo latência alta no checkout-api?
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
	// independente do cwd de onde `go run` foi chamado.
	corpusDir = "labs/05-rag-fundamentos/corpus"

	// collectionName escopa este lab dentro do Qdrant compartilhado com os
	// Labs 12/13/19 (mesmo container, docker-compose.yml) — cada um usa sua
	// própria collection, então reingerir aqui nunca colide com os outros.
	collectionName = "adk_labs_05_runbooks"

	// embeddingDims casa com o que a parte B deste lab já verificou contra
	// gemini-embedding-001, nos dois backends (Task 4 report). Tem que ser o
	// MESMO valor em ingest e em consulta — o Qdrant recusa um vetor de
	// tamanho diferente do que a collection foi criada com (ver
	// Troubleshooting no README).
	embeddingDims = 768

	// sectionChunkerMaxRunes e os dois parâmetros do fixedSizeChunker abaixo
	// são os mesmos usados para validar a ingestão de ponta a ponta na parte
	// B (Task 4 report): 6 documentos → 36 chunks com o section chunker.
	sectionChunkerMaxRunes = 1500
	fixedChunkerSize       = 500
	fixedChunkerOverlap    = 80

	// defaultTopK é o valor que search_runbooks usa quando o modelo omite
	// topK (a Instruction abaixo pede para ele omitir, de propósito — ver
	// Exercício 2 do README: mudar esta constante para 1 e depois para 20 é
	// o experimento). maxTopK é só um teto de sanidade contra um valor
	// absurdo vindo do modelo; o exercício 2 nunca precisa passar dele.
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

	model := labkit.MustModel(ctx) // .env + gemini.NewModel — ver Lab 00

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		log.Fatalf("failed to build embedder: %v", err)
	}

	store, err := rag.NewQdrantStore(ctx, qdrantConfig(), embedder)
	if err != nil {
		log.Fatalf("failed to build Qdrant store: %v", err)
	}

	// EnsureCollection é idempotente (rag/qdrant.go), então chamá-la aqui
	// também serve como health check: se o Qdrant não estiver de pé, isto
	// falha imediatamente com uma mensagem acionável, em vez de deixar o
	// agente subir e só descobrir o problema na primeira pergunta — ou,
	// pior, cair de volta para um retriever em memória sem avisar ninguém.
	if err := store.EnsureCollection(ctx); err != nil {
		log.Fatalf("Qdrant não respondeu em %q (%v). Rode `make infra-up` e tente de novo.",
			qdrantConfig().Addr, err)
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

// runIngest is the "ingest" subcommand: load the corpus, chunk it, embed
// every chunk, and upsert into Qdrant. It exits before any agent/launcher
// code runs — ingestion is a one-shot data task, not a conversation mode.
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

	store, err := rag.NewQdrantStore(ctx, qdrantConfig(), embedder)
	if err != nil {
		return fmt.Errorf("build qdrant store: %w", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close qdrant client: %v", err)
		}
	}()

	if err := store.EnsureCollection(ctx); err != nil {
		return fmt.Errorf("qdrant não respondeu (rode `make infra-up`): %w", err)
	}

	if err := store.Ingest(ctx, chunks); err != nil {
		return fmt.Errorf("ingest: %w", err)
	}

	fmt.Printf("ingest ok: %d documentos, %d chunks (chunker=%s), collection %q\n",
		len(docs), len(chunks), chunker.Name(), collectionName)
	return nil
}

// newChunker selects the Chunker by ADK_LAB_CHUNKER — "fixed" or "section",
// defaulting to "section". This is the knob Exercício 1 asks the reader to
// flip and reingest with, to compare retrieval quality between the two
// strategies on the same three questions.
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

// embedModel returns ADK_LAB_EMBED_MODEL if set, else rag.DefaultEmbeddingModel.
// Ingest and query MUST use the same model and the same embeddingDims — a
// mismatch either fails outright (different dimensionality than the
// collection) or silently returns nonsense scores (same dimensionality,
// different model, different vector space).
func embedModel() string {
	if m := os.Getenv("ADK_LAB_EMBED_MODEL"); m != "" {
		return m
	}
	return rag.DefaultEmbeddingModel
}

// qdrantConfig reads QDRANT_URL/QDRANT_API_KEY (same variables .env.example
// declares), defaulting Addr to Qdrant's docker-compose gRPC port.
func qdrantConfig() rag.QdrantConfig {
	addr := os.Getenv("QDRANT_URL")
	if addr == "" {
		addr = "localhost:6334"
	}
	return rag.QdrantConfig{
		Addr:       addr,
		APIKey:     os.Getenv("QDRANT_API_KEY"),
		Collection: collectionName,
	}
}

// SearchRunbooksArgs are the parameters of the search_runbooks tool.
//
// The `json` tags become the field names in the schema the model fills in;
// the `jsonschema` tags become the descriptions — the only documentation the
// model sees, so they're written for it, not for us.
type SearchRunbooksArgs struct {
	Query string `json:"query" jsonschema:"Natural-language search query — the user's question or the symptom being investigated, e.g. 'high latency in checkout-api'"`
	TopK  int    `json:"topK,omitempty" jsonschema:"How many results to return. Leave unset (0) to use the tool's default; only set this if you have a specific reason to want more or fewer results."`
}

// RunbookHit is one retrieved chunk, with everything needed to cite it: no
// Source/Section, no citation, and an uncited RAG answer is indistinguishable
// from an invented one.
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

// newSearchRunbooksTool wraps retriever behind functiontool.New. This is the
// entire ADK surface of this lab: everything upstream of Retrieve (chunking,
// embeddings, Qdrant) is application code the lab owns, not a framework
// feature — the tool is the one place that code meets the agent.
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
