// Lab 12 — Hybrid search, reranking e avaliação.
//
// Este lab NÃO troca a tool do Lab 05 — troca só o que está atrás dela.
// search_runbooks (abaixo) é byte-a-byte a mesma tool, a mesma
// SearchRunbooksArgs, o mesmo RunbookHit, a mesma Instruction do agente;
// tudo continua dependendo só de rag.Retriever (labs/05-rag-fundamentos/rag),
// exatamente como o Lab 05 prometeu. O que muda é qual implementação de
// Retriever essa tool recebe, escolhida em runtime por ADK_LAB_RETRIEVER:
//
//	ADK_LAB_RETRIEVER=dense           rag.QdrantStore  (Lab 05, sem mudança)
//	ADK_LAB_RETRIEVER=hybrid          rag.HybridStore  (denso+esparso, RRF)
//	ADK_LAB_RETRIEVER=hybrid+rerank   rag.HybridStore envolvido em
//	                                  rag.NewRerankingRetriever (LLM reordena)
//
// Três subcomandos:
//
//	go run ./labs/12-rag-hibrido-avaliacao ingest
//	  Carrega o corpus do Lab 05, aplica o MESMO chunker/parâmetros que o
//	  golden set (golden.go) assume, e faz upsert em DUAS collections
//	  Qdrant: uma só-densa (denseCollectionName) e uma híbrida
//	  (hybridCollectionName, vetor denso + esparso no MESMO ponto). As três
//	  configurações medidas por "eval" leem dessas duas collections — rodar
//	  "eval" sem rodar "ingest" antes falha com "collection não existe".
//
//	go run ./labs/12-rag-hibrido-avaliacao eval
//	  Mede as três configurações contra goldenCases() (golden.go) e imprime
//	  a tabela hit@3/hit@5/MRR. Mesma lógica que eval_test.go's
//	  TestEval_Configurations roda sob `go test -tags=integration`; este
//	  subcomando existe para rodar a mesma medição sem `go test`.
//
//	go run ./labs/12-rag-hibrido-avaliacao console
//	  Sobe o agente com search_runbooks apontando para o Retriever
//	  escolhido por ADK_LAB_RETRIEVER. Requer "ingest" já rodado.
//
// Se o Qdrant não responder em nenhum modo, o processo falha alto e cedo —
// mesma decisão do Lab 05 (main.go de lá), pelo mesmo motivo: um agente
// respondendo com um Retriever diferente do que o operador pensa que está
// no ar é pior do que o processo simplesmente não subir.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

const (
	// corpusDir reaproveita o corpus do Lab 05 — este lab não tem um
	// corpus próprio, só uma forma diferente de buscar sobre o mesmo.
	corpusDir = "labs/05-rag-fundamentos/corpus"

	// denseCollectionName e hybridCollectionName são DUAS collections
	// distintas, de propósito: uma collection só-densa (vetor sem nome,
	// igual ao Lab 05) e uma collection híbrida (vetor denso NOMEADO +
	// vetor esparso NOMEADO no mesmo ponto) não são o mesmo shape de
	// dado — tentar reusar uma única collection para as duas faria a
	// segunda EnsureCollection falhar contra a config da primeira. Cada
	// nome escopa este lab dentro do Qdrant compartilhado com os Labs
	// 05/13/19 (mesmo container, docker-compose.yml).
	denseCollectionName  = "adk_labs_12_dense"
	hybridCollectionName = "adk_labs_12_hybrid"

	// embeddingDims casa com o Lab 05 (mesmo modelo, mesma verificação —
	// ver o Task 4 report daquele lab). Ingest e consulta têm que usar o
	// MESMO valor nas duas collections.
	embeddingDims = 768

	// sectionChunkerMaxRunes é FIXO neste lab, ao contrário do Lab 05
	// (que expõe ADK_LAB_CHUNKER). golden.go's RelevantIDs foram
	// derivados assumindo especificamente rag.NewSectionChunker(1500) —
	// ver o comentário de goldenCases() para o porquê disso importar.
	// Trocar o chunker aqui exigiria reescrever o golden set inteiro.
	sectionChunkerMaxRunes = 1500

	// bm25K1 e bm25B são os valores usuais (ver o godoc de
	// rag.NewBM25Encoder): k1 controla saturação de term-frequency,
	// b controla normalização por tamanho do documento.
	bm25K1 = 1.5
	bm25B  = 0.75

	// defaultTopK/maxTopK: mesmos valores do Lab 05, mesmo motivo (ver o
	// main.go de lá).
	defaultTopK = 5
	maxTopK     = 25

	// rerankOverFetch é quantos candidatos o Retriever base entrega ao
	// Reranker antes do corte para topK — ver o godoc de
	// rag.NewRerankingRetriever sobre por que over-fetch existe. rerankBatch
	// é quantos desses candidatos vão numa única chamada ao modelo — ver o
	// godoc de rag.NewLLMReranker. golden.go mede com k<=5, então 10
	// cobre folgadamente os dois cortes usados em "eval" sem tornar o
	// prompt do reranker desnecessariamente grande.
	rerankOverFetch = 10
	rerankBatch     = 10

	// retrieverDense, retrieverHybrid, retrieverHybridRerank são os
	// valores aceitos por ADK_LAB_RETRIEVER.
	retrieverDense        = "dense"
	retrieverHybrid       = "hybrid"
	retrieverHybridRerank = "hybrid+rerank"
)

func main() {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "ingest":
			if err := runIngest(ctx); err != nil {
				log.Fatalf("ingest failed: %v", err)
			}
			return
		case "eval":
			if err := runEval(ctx); err != nil {
				log.Fatalf("eval failed: %v", err)
			}
			return
		}
	}

	m := labkit.MustModel(ctx) // .env + gemini.NewModel — ver Lab 00

	retriever, closer, err := buildRetriever(ctx, retrieverKind(), m)
	if err != nil {
		log.Fatalf("failed to build retriever: %v", err)
	}
	defer closeLogged(closer)

	searchTool, err := newSearchRunbooksTool(retriever)
	if err != nil {
		log.Fatalf("failed to create search_runbooks tool: %v", err)
	}

	a, err := llmagent.New(llmagent.Config{
		Name:  "runbook_assistant",
		Model: m,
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

// retrieverKind lê ADK_LAB_RETRIEVER, default "dense".
func retrieverKind() string {
	switch v := os.Getenv("ADK_LAB_RETRIEVER"); v {
	case "":
		return retrieverDense
	case retrieverDense, retrieverHybrid, retrieverHybridRerank:
		return v
	default:
		log.Fatalf("unknown ADK_LAB_RETRIEVER %q, want %q, %q or %q",
			v, retrieverDense, retrieverHybrid, retrieverHybridRerank)
		return ""
	}
}

// buildRetriever monta o rag.Retriever para kind, e um io.Closer para
// liberar a conexão gRPC subjacente quando o chamador terminar (nil se não
// houver nada para fechar). embedder e o encoder esparso são reconstruídos
// aqui a partir do MESMO corpus/chunker que "ingest" usou — ver o
// comentário de loadChunks sobre por que isso reproduz DETERMINISTICAMENTE
// o mesmo encoder BM25 (mesmo df, mesmo avgdl) sem precisar persistir nada
// além dos próprios pontos no Qdrant.
func buildRetriever(ctx context.Context, kind string, m model.LLM) (rag.Retriever, io.Closer, error) {
	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		return nil, nil, fmt.Errorf("build embedder: %w", err)
	}

	if kind == retrieverDense {
		store, err := rag.NewQdrantStore(ctx, qdrantConfig(denseCollectionName), embedder)
		if err != nil {
			return nil, nil, fmt.Errorf("build dense store: %w", err)
		}
		if err := store.EnsureCollection(ctx); err != nil {
			return nil, nil, fmt.Errorf("qdrant não respondeu (rode `make infra-up`): %w", err)
		}
		return store, store, nil
	}

	chunks, err := loadChunks()
	if err != nil {
		return nil, nil, err
	}
	enc := newSparseEncoder(chunks)

	hybrid, err := rag.NewHybridStore(ctx, qdrantConfig(hybridCollectionName), embedder, enc)
	if err != nil {
		return nil, nil, fmt.Errorf("build hybrid store: %w", err)
	}
	if err := hybrid.EnsureCollection(ctx); err != nil {
		return nil, nil, fmt.Errorf("qdrant não respondeu (rode `make infra-up`): %w", err)
	}

	if kind == retrieverHybrid {
		return hybrid, hybrid, nil
	}

	reranker := rag.NewLLMReranker(m, rerankBatch)
	return rag.NewRerankingRetriever(hybrid, reranker, rerankOverFetch), hybrid, nil
}

// closeLogged fecha c, logando (sem falhar) um erro de close — o mesmo
// tratamento que qdrant.go's defer usa no Lab 05: nada mais pode ser feito
// com o erro de fechar uma conexão no fim do processo. c pode ser nil (ver
// buildRetriever): closeLogged trata isso como no-op.
func closeLogged(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("close: %v", err)
	}
}

// loadChunks carrega o corpus do Lab 05 e aplica o MESMO chunker que
// golden.go assume (rag.NewSectionChunker(sectionChunkerMaxRunes),
// determinístico — ver o doc comment de rag.Chunker). Toda chamada, em
// qualquer subcomando, produz a mesma lista de Chunk na mesma ordem: é
// isso que permite reconstruir o encoder BM25 (newSparseEncoder) de forma
// idêntica em "ingest" e em "console"/"eval" sem persistir nada além dos
// próprios pontos.
func loadChunks() ([]rag.Chunk, error) {
	docs, err := rag.LoadCorpus(corpusDir)
	if err != nil {
		return nil, fmt.Errorf("load corpus: %w", err)
	}
	chunker := rag.NewSectionChunker(sectionChunkerMaxRunes)
	var chunks []rag.Chunk
	for _, doc := range docs {
		chunks = append(chunks, chunker.Chunk(doc)...)
	}
	return chunks, nil
}

// newSparseEncoder builds a BM25 SparseEncoder over chunks' own text — the
// same vocabulary source used at ingest time, so a fresh call at query time
// (buildRetriever) reproduces byte-for-byte the same encoder without
// needing to persist df/avgdl anywhere.
func newSparseEncoder(chunks []rag.Chunk) rag.SparseEncoder {
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	return rag.NewBM25Encoder(rag.DefaultSparseDim, bm25K1, bm25B, texts)
}

// embedModel returns ADK_LAB_EMBED_MODEL if set, else rag.DefaultEmbeddingModel.
func embedModel() string {
	if m := os.Getenv("ADK_LAB_EMBED_MODEL"); m != "" {
		return m
	}
	return rag.DefaultEmbeddingModel
}

// qdrantConfig reads QDRANT_URL/QDRANT_API_KEY, defaulting Addr to Qdrant's
// docker-compose gRPC port — same variables .env.example declares.
func qdrantConfig(collection string) rag.QdrantConfig {
	addr := os.Getenv("QDRANT_URL")
	if addr == "" {
		addr = "localhost:6334"
	}
	return rag.QdrantConfig{
		Addr:       addr,
		APIKey:     os.Getenv("QDRANT_API_KEY"),
		Collection: collection,
	}
}

// runIngest is the "ingest" subcommand: chunk the corpus once and upsert it
// into BOTH collections (dense-only and hybrid) so all three configurations
// "eval" measures are ready to query.
func runIngest(ctx context.Context) error {
	chunks, err := loadChunks()
	if err != nil {
		return err
	}

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		return fmt.Errorf("build embedder: %w", err)
	}
	enc := newSparseEncoder(chunks)

	dense, err := rag.NewQdrantStore(ctx, qdrantConfig(denseCollectionName), embedder)
	if err != nil {
		return fmt.Errorf("build dense store: %w", err)
	}
	defer closeLogged(dense)
	if err := dense.EnsureCollection(ctx); err != nil {
		return fmt.Errorf("qdrant não respondeu (rode `make infra-up`): %w", err)
	}
	if err := dense.Ingest(ctx, chunks); err != nil {
		return fmt.Errorf("dense ingest: %w", err)
	}

	hybrid, err := rag.NewHybridStore(ctx, qdrantConfig(hybridCollectionName), embedder, enc)
	if err != nil {
		return fmt.Errorf("build hybrid store: %w", err)
	}
	defer closeLogged(hybrid)
	if err := hybrid.EnsureCollection(ctx); err != nil {
		return fmt.Errorf("qdrant não respondeu (rode `make infra-up`): %w", err)
	}
	if err := hybrid.Ingest(ctx, chunks); err != nil {
		return fmt.Errorf("hybrid ingest: %w", err)
	}

	fmt.Printf("ingest ok: %d documentos, %d chunks (chunker=section, maxRunes=%d) -> %q (dense) e %q (hybrid)\n",
		countDocs(chunks), len(chunks), sectionChunkerMaxRunes, denseCollectionName, hybridCollectionName)
	return nil
}

// countDocs is a display-only convenience: the number of distinct DocIDs
// among chunks, for the ingest summary line.
func countDocs(chunks []rag.Chunk) int {
	seen := make(map[string]bool)
	for _, c := range chunks {
		seen[c.DocID] = true
	}
	return len(seen)
}

// configResult is one row of the table runEval prints — see the README's
// Teoria section for what hit@k and MRR measure (and don't measure).
type configResult struct {
	Name string
	Hit3 float64
	Hit5 float64
	MRR  float64
}

// evaluateConfig runs rag.Evaluate against r at both k=3 and k=5. MRR is
// reported from the k=5 run, alongside hit@5, rather than from a third,
// separate cutoff — Evaluate computes both metrics in one pass over the
// same top-k results, so reusing the k=5 pass's MRR costs nothing extra and
// keeps hit@5/MRR describing the exact same retrieved set.
func evaluateConfig(ctx context.Context, name string, r rag.Retriever) (configResult, error) {
	m3, err := rag.Evaluate(ctx, r, goldenCases(), 3)
	if err != nil {
		return configResult{}, fmt.Errorf("evaluate %s at k=3: %w", name, err)
	}
	m5, err := rag.Evaluate(ctx, r, goldenCases(), 5)
	if err != nil {
		return configResult{}, fmt.Errorf("evaluate %s at k=5: %w", name, err)
	}
	return configResult{Name: name, Hit3: m3.HitRateAtK, Hit5: m5.HitRateAtK, MRR: m5.MRR}, nil
}

// printResultsTable writes results as the Markdown table the README and the
// brief both ask for. Write errors are deliberately ignored: both call
// sites pass os.Stdout or a strings.Builder, neither of which fails in any
// way this lab can act on.
func printResultsTable(w io.Writer, results []configResult) {
	_, _ = fmt.Fprintln(w, "| configuração | hit@3 | hit@5 | MRR |")
	_, _ = fmt.Fprintln(w, "|---|---|---|---|")
	for _, r := range results {
		_, _ = fmt.Fprintf(w, "| %s | %.3f | %.3f | %.3f |\n", r.Name, r.Hit3, r.Hit5, r.MRR)
	}
}

// runEval is the "eval" subcommand: measure all three configurations
// against goldenCases() and print the table. It reads from the collections
// "ingest" already populated — it does not ingest anything itself.
func runEval(ctx context.Context) error {
	m := labkit.MustModel(ctx)

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		return fmt.Errorf("build embedder: %w", err)
	}

	dense, err := rag.NewQdrantStore(ctx, qdrantConfig(denseCollectionName), embedder)
	if err != nil {
		return fmt.Errorf("build dense store: %w", err)
	}
	defer closeLogged(dense)

	chunks, err := loadChunks()
	if err != nil {
		return err
	}
	enc := newSparseEncoder(chunks)

	hybrid, err := rag.NewHybridStore(ctx, qdrantConfig(hybridCollectionName), embedder, enc)
	if err != nil {
		return fmt.Errorf("build hybrid store: %w", err)
	}
	defer closeLogged(hybrid)

	reranked := rag.NewRerankingRetriever(hybrid, rag.NewLLMReranker(m, rerankBatch), rerankOverFetch)

	var results []configResult
	for _, cfg := range []struct {
		name string
		r    rag.Retriever
	}{
		{"denso puro", dense},
		{"híbrido (RRF)", hybrid},
		{"híbrido + rerank", reranked},
	} {
		res, err := evaluateConfig(ctx, cfg.name, cfg.r)
		if err != nil {
			return fmt.Errorf("rodou `ingest`? %w", err)
		}
		results = append(results, res)
	}

	printResultsTable(os.Stdout, results)
	return nil
}

// SearchRunbooksArgs, RunbookHit, SearchRunbooksResult e
// newSearchRunbooksTool são IDÊNTICOS ao Lab 05 (mesmo pacote rag, mesma
// interface Retriever) — ver o comentário no topo deste arquivo. Nenhuma
// linha aqui sabe se está recebendo um rag.QdrantStore, um rag.HybridStore
// ou um rag.HybridStore envolvido em rag.NewRerankingRetriever.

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

// newSearchRunbooksTool wraps retriever behind functiontool.New — the
// entire ADK surface of this lab, same as the Lab 05 version it is copied
// from.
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
