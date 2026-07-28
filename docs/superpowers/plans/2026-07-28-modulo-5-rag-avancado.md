# Módulo 5 — RAG avançado (Labs 12–13) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implementar o Lab 12 (busca híbrida com fusão RRF, reranking por LLM e **avaliação medida**) e o Lab 13 (RAG agêntico montado como grafo, com grader e loop limitado).

**Architecture:** O Lab 12 estende o pacote `rag` do Lab 05 sem quebrá-lo: acrescenta um encoder esparso, um `HybridStore` e um reranker, todos por trás da mesma interface `Retriever` — de forma que a tool e o agente do Lab 05 continuam funcionando sem alteração. A avaliação é um **teste**, não um script: o golden set vive no repo e as métricas rodam no `go test`. O Lab 13 volta ao Módulo 4 e monta um pipeline corrective-RAG como grafo, usando roteamento (Lab 08) e limite de iterações.

**Tech Stack:** Go 1.26.5, `google.golang.org/adk/v2 v2.1.0`, `github.com/qdrant/go-client v1.18.3`, `google.golang.org/genai`. Nenhuma dependência nova.

---

## Global Constraints

- **Module path** `github.com/fmnapoli/adk-go-labs`; **ADK pinado em `v2.1.0`**; clone em `reference/adk-go` no tag `v2.1.0`.
- **Nunca inventar API.** Confirmar no clone ou via `go doc` antes de escrever. Citar **linha de declaração**.
- **Idioma por intenção:** pt-BR nos READMEs e nos blocos didáticos de `labs/NN-*/main.go`; inglês em identificadores Go, nomes de nós/agentes/tools, no pacote `rag` inteiro (é biblioteca) e em tudo que o LLM lê.
- **README de lab: exatamente oito seções, nesta ordem** — `Objetivo`, `Conceitos`, `Teoria`, `Passo a passo`, `Exercícios`, `Critérios de sucesso`, `Troubleshooting`, `Próximo lab`. Tabela de Conceitos em `| Símbolo | Onde |` com links relativos e âncora `#L`, marcando claramente o que **não** é do `reference/adk-go`.
- **Exercício quebrado de propósito obrigatório** em ambos os labs.
- **Critérios de sucesso observáveis e determinísticos.** Nunca "o LLM respondeu certo".
- **Soluções só em `labs/NN-nome/solucao/`**; duplicação lá é intencional e aprovada.
- **`make test` passa sem rede e sem infra.** Tudo que precisa de Qdrant fica atrás de `//go:build integration` e pula sem `QDRANT_URL`.
- **`golangci-lint run ./...` em 0 issues**, plain e `--build-tags=integration`.
- **Não commitar** `.env`, `reference/`, `*.db`, `/data/`, nem binários que `go build` deixa no cwd.
- **Nunca imprimir valor de variável que possa conter chave de API.** Testar por vazio sem ecoar.

## Estado herdado que estes labs consomem

Confirmado e em uso; **não redescobrir**.

```go
// labs/05-rag-fundamentos/rag — pacote já existente
type Chunk struct{ ID, DocID, Title, Section, Text, Source string }
type Result struct{ Chunk Chunk; Score float32 }
type Retriever interface{ Retrieve(ctx context.Context, query string, topK int) ([]Result, error) }
type Ingester  interface{ EnsureCollection(ctx context.Context) error; Ingest(ctx context.Context, chunks []Chunk) error }
type Embedder  interface{ Dimensions() int; EmbedDocuments(...) ([][]float32, error); EmbedQuery(...) ([]float32, error) }
func RetrieverContract(t *testing.T, newRetriever func([]Chunk) Retriever)  // rag/contract.go — arquivo NÃO-teste, de propósito
func NewQdrantStore(ctx, QdrantConfig, Embedder) (*QdrantStore, error)
func NewGeminiEmbedder(ctx, model string, dims int) (Embedder, error)
func LoadCorpus(dir string) ([]Document, error)
func NewFixedSizeChunker(size, overlap int) (Chunker, error)
func NewSectionChunker(maxRunes int) Chunker
```

- **Score é sempre similaridade, maior é melhor**, nos três backends (slice, Qdrant, pgvector). pgvector chega lá com `1 - (e <=> q)`. **O híbrido tem de manter essa convenção** ou as comparações do Lab 12 ficam sem sentido.
- **Point ID no Qdrant é UUIDv5 (`uuid.NewSHA1`) derivado de `Chunk.ID`** — é o que torna reingestão idempotente.
- **Corpus:** 6 documentos em `labs/05-rag-fundamentos/corpus/`. **Par-armadilha deliberado:** `runbook-checkout-latency.md` e `runbook-postgres-connection-pool.md` compartilham vocabulário (`PgBouncer`, `pg_stat_activity`, "connection pool") mas têm mitigações **opostas** (subir o teto do pool 50→200 vs. **não** subir e corrigir um vazamento de `tx.Rollback()`). É a matéria-prima da avaliação do Lab 12.
- Do Módulo 4: rodar grafo em teste sem LLM com `runner.NewInMemory(appName, agent)` + `(*Runner).Run(ctx, userID, sessionID, *genai.Content, agent.RunConfig{})`. **`runner.New(runner.Config{...})` é o construtor que o console launcher usa** quando precisa injetar um `SessionService` — `NewInMemory` só serve ao caso de teste sem persistência.
- `AgentNode` com `OutputSchema` entrega `ev.Output` como `map[string]any`, não string JSON.
- Validação de construção do grafo cobre **forma** apenas; tipo e cobertura de rota falham só na execução (a de rota, em silêncio).

## API do Qdrant confirmada para híbrido

```go
func NewVectorsSparse(indices []uint32, values []float32) *Vectors
func NewQuerySparse(indices []uint32, values []float32) *Query
func NewQueryFusion(fusion Fusion) *Query          // Fusion_RRF == 0
type PrefetchQuery struct { Prefetch []*PrefetchQuery; Query *Query; Using *string; Filter *Filter; Limit *uint64 }
type QueryPoints    struct { CollectionName string; Prefetch []*PrefetchQuery; Query *Query; Using *string; Limit *uint64; WithPayload *WithPayloadSelector; /* ... */ }
type SparseVectorParams struct { Index *SparseIndexConfig; Modifier *Modifier }
```

**A confirmar antes de escrever** (o plano não fixa isto): a forma exata de criar uma collection com **vetor denso nomeado + vetor esparso nomeado** ao mesmo tempo — procurar `NewVectorsConfigMap`, `SparseVectorConfig`, `VectorsConfig` com `go doc` e ler o teste do cliente. Registrar no relatório.

---

### Task 1: Lab 12, parte A — encoder esparso e métricas (tudo puro, sem rede)

A metade determinística. É o que torna a avaliação um teste em vez de uma anedota.

**Files:**
- Create: `labs/05-rag-fundamentos/rag/sparse.go`
- Create: `labs/05-rag-fundamentos/rag/sparse_test.go`
- Create: `labs/05-rag-fundamentos/rag/eval.go`
- Create: `labs/05-rag-fundamentos/rag/eval_test.go`

> Estes arquivos vão no pacote `rag` do Lab 05, não num pacote novo: o Lab 12 **estende** o Lab 05, e a interface `Retriever` tem de continuar a mesma. Diga isso no README do Lab 12.

**Interfaces produzidas:**

```go
// SparseVector is a term-frequency style sparse representation: parallel
// slices of dimension indices and weights, which is what Qdrant's sparse
// vector API consumes.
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

// NewBM25Encoder builds a BM25 encoder over a fixed vocabulary hashed into
// dim buckets. k1 and b are the usual BM25 knobs.
func NewBM25Encoder(dim uint32, k1, b float64, corpus []string) SparseEncoder

// --- avaliação ---
type GoldenCase struct {
    Query       string   // the question a user would actually ask
    RelevantIDs []string // Chunk.IDs that SHOULD be retrieved, best first
}
type Metrics struct {
    HitRateAtK float64 // fraction of cases with >=1 relevant chunk in top K
    MRR        float64 // mean reciprocal rank of the first relevant chunk
    N          int
}
func Evaluate(ctx context.Context, r Retriever, cases []GoldenCase, k int) (Metrics, error)
```

- [ ] **Step 1: Escrever os testes primeiro**

`sparse_test.go`:
- vocabulário e hashing determinísticos: mesmo texto → mesmo `SparseVector`, sempre;
- `Indices` estritamente crescente e sem repetição (o Qdrant exige índices únicos; um encoder que emite duplicata produz erro no servidor, e é melhor pegar aqui);
- `len(Indices) == len(Values)`;
- texto vazio → vetor vazio, não pânico;
- termo que aparece em **todos** os documentos recebe peso ~0 (é o que o IDF do BM25 faz, e é o que faz a busca esparsa ignorar stopwords sem lista de stopwords);
- termo raro pesa mais que termo comum, comparando dois termos do corpus real;
- `EncodeQuery` e `EncodeDocument` podem diferir (BM25 não normaliza a query por comprimento) — asseverar a diferença que você implementou, seja qual for.

`eval_test.go` — as métricas são pequenas e é fácil errar a definição:
- `HitRateAtK` com um retriever falso que sempre acerta → 1.0; que nunca acerta → 0.0; que acerta metade → 0.5;
- `MRR`: relevante na 1ª posição → 1.0; na 2ª → 0.5; na 3ª → 1/3; ausente → 0 para aquele caso;
- `k` maior que o número de resultados não quebra;
- caso sem nenhum `RelevantIDs` é erro de validação, não silêncio (um golden case vazio infla a métrica);
- `Evaluate` sobre lista vazia devolve `N == 0` sem dividir por zero.

- [ ] **Step 2: rodar → FAIL** — [ ] **Step 3: implementar** — [ ] **Step 4: rodar → PASS**

- [ ] **Step 5: cobertura**

`go test ./labs/05-rag-fundamentos/rag/ -cover` — código puro; manter acima de 80%. Relatar o número real.

- [ ] **Step 6: commit**

---

### Task 2: Lab 12, parte B — HybridStore, reranker e o golden set medido

**Files:**
- Create: `labs/05-rag-fundamentos/rag/hybrid.go`
- Create: `labs/05-rag-fundamentos/rag/rerank.go`
- Create: `labs/05-rag-fundamentos/rag/rerank_test.go`
- Create: `labs/12-rag-hibrido-avaliacao/main.go`
- Create: `labs/12-rag-hibrido-avaliacao/golden.go`
- Create: `labs/12-rag-hibrido-avaliacao/eval_test.go`
- Create: `labs/12-rag-hibrido-avaliacao/README.md`
- Create: `labs/12-rag-hibrido-avaliacao/solucao/…`

**Interfaces produzidas:**

```go
func NewHybridStore(ctx context.Context, cfg QdrantConfig, emb Embedder, enc SparseEncoder) (*HybridStore, error)
// *HybridStore implements Retriever and Ingester. Retrieve issues one Query
// with two Prefetch branches (dense + sparse) fused by Fusion_RRF server-side.

// Reranker reorders candidates. Separate from Retriever so it composes with
// any backend, and so the lab can measure retrieval and reranking apart.
type Reranker interface {
    Name() string
    Rerank(ctx context.Context, query string, in []Result, topK int) ([]Result, error)
}
func NewLLMReranker(model model.LLM, batch int) Reranker

// RerankingRetriever wraps a Retriever: over-fetch, then rerank down to topK.
func NewRerankingRetriever(base Retriever, rr Reranker, overFetch int) Retriever
```

- [ ] **Step 1: confirmar a API de collection híbrida**

```bash
for s in NewVectorsConfigMap SparseVectorConfig VectorsConfig CreateCollection VectorParamsMap NewSparseVectorsConfig Modifier SparseIndexConfig; do
  echo "### $s"; go doc github.com/qdrant/go-client/qdrant.$s 2>&1 | head -20
done
```
Registrar as formas reais. **A fonte vence o plano.**

- [ ] **Step 2: testes que não precisam de rede**

`rerank_test.go` com um `Reranker` falso determinístico:
- `NewRerankingRetriever` respeita `topK` e devolve ordenado;
- ele **over-fetch**: pede `overFetch` ao base e devolve `topK` — asseverar que o base recebeu o número maior (base falso que registra o `topK` pedido);
- se o reranker falhar, o wrapper **degrada para a ordem do base** em vez de devolver erro — ou propaga o erro; escolha uma política, documente-a no godoc, e teste-a. Não deixe indefinido;
- rodar `RetrieverContract` contra `NewRerankingRetriever(sliceRetriever, fakeReranker, 3)` — se o wrapper quebra o contrato, ele não é um `Retriever` válido.

- [ ] **Step 3: implementar `hybrid.go` e `rerank.go`**

`HybridStore.Retrieve` monta **um** `QueryPoints` com dois `Prefetch` (denso via `NewQueryDense`, esparso via `NewQuerySparse`, cada um com seu `Using`) e `Query: NewQueryFusion(Fusion_RRF)`. A fusão acontece no servidor — não reimplementar RRF em Go a menos que a API não permita, e se não permitir, dizer isso no relatório.

**Atenção ao score:** RRF devolve um score de fusão que **não** é cosseno e cuja escala não se compara com a do denso puro. Documentar isso no godoc e no README: comparar scores entre configurações é inválido; comparar **ranking** e as métricas é o que vale.

`NewLLMReranker` manda os candidatos ao modelo com `OutputSchema` pedindo uma permutação de índices, e reordena. Tratar o caso de o modelo devolver índices fora de faixa, repetidos ou incompletos — **isso vai acontecer**; a política tem de ser explícita e testada com um modelo falso.

- [ ] **Step 4: o golden set e a medição**

`golden.go` — de 12 a 20 `GoldenCase` sobre o corpus do Lab 05, escritos à mão, com os `RelevantIDs` derivados do corpus real (não inventados). **Incluir deliberadamente:**
- casos que a busca densa acerta e a esparsa erra (paráfrase, vocabulário diferente);
- casos que a esparsa acerta e a densa erra (identificador exato, nome de flag, número);
- ao menos dois casos que caem no par-armadilha `checkout-latency` × `postgres-connection-pool`, onde o documento errado é lexicalmente parecido.

`eval_test.go` — atrás de `//go:build integration`, pulando sem `QDRANT_URL`. Ingere o corpus, mede as **três** configurações e imprime uma tabela:

| configuração | hit@3 | hit@5 | MRR |
|---|---|---|---|
| denso puro | | | |
| híbrido (RRF) | | | |
| híbrido + rerank | | | |

O teste **asseve** o que for verdade nos números que você medir — não escreva uma asserção de que o híbrido vence antes de medir. Se o híbrido perder no seu corpus, isso é o resultado, e o README diz isso e discute por quê. **A conclusão sai dos números.**

- [ ] **Step 5: `main.go`**

O agente do Lab 05 com o retriever trocável por env `ADK_LAB_RETRIEVER` (`dense` default, `hybrid`, `hybrid+rerank`), mais um subcomando `ingest` e um `eval` que imprime a tabela. Provar a promessa do Lab 05: **a tool não muda**.

- [ ] **Step 6: rodar de verdade**

```bash
make infra-up
go run ./labs/12-rag-hibrido-avaliacao ingest
go test -tags=integration ./labs/12-rag-hibrido-avaliacao/ -v -run Eval
make infra-down
```
Colar a tabela real.

- [ ] **Step 7: README**

- **Teoria** — por que denso e esparso erram de formas diferentes; o que RRF faz (fusão por posição, não por score, o que a torna imune a escalas incomparáveis); por que reranking é caro e quando paga; e o que hit rate@k e MRR medem e **não** medem (nenhum dos dois vê a qualidade da resposta final, só do retrieval). Mermaid do pipeline híbrido.
- **Exercícios** (4), incluindo o **quebrado de propósito**: um golden set em que os `RelevantIDs` foram escritos olhando a saída do retriever atual em vez do corpus — o clássico "golden set que mede o que você já faz". Fazer o aluno detectar que a métrica está inflada e explicar o vício.
- **Teoria complementar sem implementação**, com custo/benefício: GraphRAG, contextual retrieval, multi-query/RAG-fusion — quando cada um vale o custo operacional.
- **Critérios de sucesso** — as métricas rodam como teste; você sabe dizer, dos seus números, qual configuração escolheria e por quê; e sabe apontar um caso do golden set em que a intuição errou.

---

### Task 3: Lab 13 — RAG agêntico como grafo

**Files:** `labs/13-rag-agentico-grafo/{main.go,grade.go,grade_test.go,README.md}`, `solucao/…`

Pipeline corrective-RAG montado com o Módulo 4:

```
Start → rewrite → retrieve → grade ─┬─(sufficient)→ answer
                     ↑              ├─(retry)──────→ retrieve   (com limite)
                     └──────────────┴─(rewrite)────→ rewrite    (com limite)
                                    └─(Default)────→ answer_degraded
```

- [ ] **Step 1–4: TDD** sobre as funções puras: `decideRoute(g Grade, iter int, maxIter int) string` — a política de roteamento, incluindo **o corte por iteração**, que é o que impede o loop infinito. Tabela cobrindo: grade suficiente → `answer`; insuficiente e `iter < max` → `retry`; insuficiente e `iter >= max` → `answer_degraded`; grade inválida → `answer_degraded` (nunca travar).

- [ ] **Step 5: `main.go`** com `NewEmittingFunctionNode` para o grader emitir a rota (Lab 08), contador de iterações no estado do nó, e **aresta `Default`** — sem ela o grafo morre em silêncio (Lab 08 provou).

O grader é um `llmagent` com `OutputSchema`; lembrar que `ev.Output` chega como `map[string]any`.

- [ ] **Step 6: rodar** três perguntas: uma que acerta de primeira, uma que exige rebusca, e uma sem resposta no corpus (que deve terminar em `answer_degraded`, não em loop). Colar as três.

- [ ] **Step 7: README** com o **exercício quebrado de propósito**: o grader em loop sem limite de iterações — mostrar que ele roda até estourar custo, e por que o limite não é opcional.

---

### Task 4: Fechamento do módulo

- [ ] `README.md`, `CLAUDE.md` (perguntas de verificação dos Labs 12–13), `PROGRESS.md`.
- [ ] Validação: build, vet, test, lint (plain e integration), links, higiene do git.
- [ ] commit.

---

## Notas de verificação

_(vazio até a Task 1 rodar)_

## Fora do escopo

- Guardrails, callbacks e plugins — Lab 15.
- Telemetria — Lab 18.
- O capstone que amarra tudo — Lab 19.
