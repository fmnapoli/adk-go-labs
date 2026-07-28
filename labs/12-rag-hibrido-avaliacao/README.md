# Lab 12 — Hybrid search, reranking e avaliação

## Objetivo

Evoluir o retrieval do Lab 05 (denso puro) para hybrid search: fundir busca
densa (embeddings) e esparsa (BM25, `rag.NewBM25Encoder`, Lab 12 parte A) via
RRF (Reciprocal Rank Fusion) **no servidor**, através da Query API do
Qdrant, e acrescentar uma etapa de reranking por LLM sobre os candidatos
fundidos. A parte que faz este lab valer a pena não é a implementação — é a
**medição**: montar um golden set de 18 perguntas com respostas conhecidas,
derivadas de LER o corpus (nunca de rodar um retriever), e medir hit
rate@k e MRR em três configurações — denso puro, híbrido, híbrido+rerank —
para que a conclusão sobre qual vale o custo extra venha dos números
medidos, não de achismo. `labs/05-rag-fundamentos/rag`'s `Retriever` é a
mesma interface o tempo todo: a tool `search_runbooks` do Lab 05 não muda
uma linha — só a implementação por trás dela troca, escolhida por
`ADK_LAB_RETRIEVER`.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `functiontool.New[TArgs,TResults](cfg, handler) (tool.Tool, error)` | `tool/functiontool` | [`reference/adk-go/tool/functiontool/function.go:79`](../../reference/adk-go/tool/functiontool/function.go#L79) |
| `functiontool.Config` | `tool/functiontool` | [`reference/adk-go/tool/functiontool/function.go:37`](../../reference/adk-go/tool/functiontool/function.go#L37) |
| `tool.Tool` (interface) | `tool` | [`reference/adk-go/tool/tool.go:38`](../../reference/adk-go/tool/tool.go#L38) |
| `llmagent.New(cfg) (agent.Agent, error)` | `agent/llmagent` | [`reference/adk-go/agent/llmagent/llmagent.go:35`](../../reference/adk-go/agent/llmagent/llmagent.go#L35) |
| `agent.NewSingleLoader(a) Loader` | `agent` | [`reference/adk-go/agent/loader.go:43`](../../reference/adk-go/agent/loader.go#L43) |
| `launcher.Config` | `cmd/launcher` | [`reference/adk-go/cmd/launcher/launcher.go:58`](../../reference/adk-go/cmd/launcher/launcher.go#L58) |
| `full.NewLauncher() launcher.Launcher` | `cmd/launcher/full` | [`reference/adk-go/cmd/launcher/full/full.go:31`](../../reference/adk-go/cmd/launcher/full/full.go#L31) |
| `model.LLM` (interface — usada pelo Reranker, Lab 12 parte B) | `model` | [`reference/adk-go/model/llm.go:26`](../../reference/adk-go/model/llm.go#L26) |
| `model.LLMRequest` / `model.LLMResponse` | `model` | [`reference/adk-go/model/llm.go:32`](../../reference/adk-go/model/llm.go#L32) / [`:42`](../../reference/adk-go/model/llm.go#L42) |
| `rag.Retriever`, `rag.HybridStore`, `rag.Reranker`, `rag.NewLLMReranker`, `rag.NewRerankingRetriever` — **NÃO fazem parte do ADK** | `labs/05-rag-fundamentos/rag` (deste repo) | [`hybrid.go`](../05-rag-fundamentos/rag/hybrid.go), [`rerank.go`](../05-rag-fundamentos/rag/rerank.go) |
| Qdrant Query API (`QueryPoints`, `PrefetchQuery`, `NewQueryFusion`, `Fusion_RRF`, vetores nomeados) — **biblioteca externa, não é ADK** | `github.com/qdrant/go-client/qdrant` | não faz parte do `reference/adk-go`; ver a seção "Divergências" abaixo para o shape real confirmado via `go doc` |
| `genai.Schema` / `GenerateContentConfig.ResponseSchema` (saída estruturada do reranker) — **biblioteca externa (`google.golang.org/genai`), não é ADK** | `google.golang.org/genai` | usada diretamente por `rag.NewLLMReranker`, do mesmo jeito que `rag.NewGeminiEmbedder` (Lab 05) já ia direto a `genai` para embeddings |

- O ADK continua sem opinião sobre RAG: nada na tabela acima que é ADK de
  verdade é novo em relação ao Lab 05/11 — `functiontool`, `llmagent`,
  `model.LLM` já apareceram antes. O único símbolo ADK genuinamente NOVO
  neste lab é `model.LLM`/`LLMRequest`/`LLMResponse`, e só porque
  `rag.NewLLMReranker` (deste repo, não do ADK) precisa chamar um modelo
  diretamente, do mesmo jeito que `rag.NewGeminiEmbedder` no Lab 05 já ia
  direto ao `genai.Client` para embeddings — a ADK não tem (e não deveria
  ter) uma abstração de reranking.
- Hit rate@k mede se pelo menos um chunk relevante apareceu entre os top-k;
  MRR pesa *em que posição* o primeiro relevante apareceu. As duas juntas
  evitam otimizar só para "o top-1 está perfeito" às custas de recall, ou só
  para "está lá em algum lugar do top-k" às custas de qualidade de
  ranking — ver Teoria para o que elas explicitamente NÃO medem.
- RRF funde por **posição** (rank), não por score — é isso que a torna
  imune ao fato de que um score denso (cosseno) e um score esparso (BM25)
  vivem em escalas completamente diferentes e incomparáveis. Ver Teoria.
- Reranking por LLM tem custo real (uma chamada a mais, latência, tokens) —
  a tabela medida na seção Passo a passo diz se compensou NESTE corpus, e a
  seção Teoria discute por que isso pode não generalizar para um corpus
  6 milhões de vezes maior.

## Teoria

### Por que denso e esparso erram de formas diferentes

Um embedding denso (Lab 05) captura **significado**: duas frases sem uma
palavra em comum, mas com a mesma ideia, ficam próximas no espaço vetorial.
Isso é exatamente o que faz uma paráfrase funcionar ("checkout travando
numa promoção" encontra `runbook-checkout-latency.md` mesmo sem usar
"latência" ou "p99") — e exatamente o que faz um identificador exato
diluir: `DB_POOL_MAX_CONNS` não tem "significado" separado de qualquer
outra sequência de letras maiúsculas com underscore, então o embedding não
tem como saber que essa string específica é rara e decisiva.

Um vetor esparso (BM25, `rag.NewBM25Encoder`, parte A deste lab) é o
oposto: pontua por **correspondência exata de token**, ponderada por
quão raro o token é no corpus (IDF) e quão saturada é sua repetição no
documento (TF com normalização por tamanho). `DB_POOL_MAX_CONNS` aparecendo
literalmente no texto é um sinal forte e direto — mas "checkout travando"
não compartilha nenhum token com "p99 latency exceeds 4000ms", então BM25
não tem como saber que os dois falam da mesma coisa.

Nenhum dos dois é "melhor" de forma geral — são sensíveis a formas
diferentes de pergunta, o que só fica visível medindo as duas em cima do
MESMO golden set (ver Passo a passo e o par de casos "dense wins"/"sparse
wins" em [`golden.go`](golden.go)).

### RRF: fusão por posição, não por score

A alternativa ingênua a RRF seria normalizar os dois scores (cosseno e
BM25) para uma escala comum e somar. O problema: não existe uma
normalização canônica entre as duas — a distribuição de scores BM25 depende
do corpus e do encoder (`k1`, `b`, `dim`), a distribuição de scores de
cosseno depende do modelo de embedding; qualquer fator de escala escolhido
é arbitrário e muda o resultado.

RRF ignora esse problema inteiro ao nunca olhar para o VALOR do score —
só para a **posição** de cada documento em cada ranking:

```
RRFScore(doc) = Σ (sobre cada ranking em que doc aparece)  1 / (k + rank(doc))
```

(`k` é uma constante de suavização; a formulação clássica usa `k=60`.) Um
documento que é rank 1 no ranking denso e rank 40 no esparso ainda ganha um
score de fusão alto — a magnitude exata do score original de cada lado
nunca entra na conta. É por isso que a fusão funciona mesmo com um score de
cosseno em `[-1, 1]` de um lado e um score BM25 sem limite superior do
outro: RRF é literalmente imune à incomparabilidade de escala, porque
nunca soma as duas escalas.

**Consequência para este pacote:** o `Result.Score` que
`HybridStore.Retrieve` devolve É esse score de fusão — não é um cosseno, e
sua escala não quer dizer nada fora daquela chamada específica (ver o
godoc de `HybridStore` em [`hybrid.go`](../05-rag-fundamentos/rag/hybrid.go)).
Comparar `Result.Score` entre `QdrantStore` (Lab 05) e `HybridStore`, ou
entre duas chamadas de `HybridStore.Retrieve`, não tem significado. O que
se compara entre configurações é **ranking** e as **métricas do golden
set** — nunca o score bruto.

```mermaid
flowchart TB
    Q[query do usuário] --> EQ[EmbedQuery — denso]
    Q --> SQ[EncodeQuery BM25 — esparso]

    subgraph Qdrant["Qdrant — UMA chamada QueryPoints"]
        EQ --> PD["Prefetch denso\nNewQueryDense · Using=dense"]
        SQ --> PS["Prefetch esparso\nNewQuerySparse · Using=sparse"]
        PD --> RRF["Query: NewQueryFusion Fusion_RRF\n(fusão por posição, no servidor)"]
        PS --> RRF
    end

    RRF --> C[candidatos fundidos, ordenados]
    C -->|"hybrid"| Out[Result]
    C -->|"hybrid+rerank"| RR["rag.NewLLMReranker\nLLM julga relevância de verdade,\nnão só posição"]
    RR --> Out
    Out --> Tool[search_runbooks — Lab 05, sem mudança]
    Tool --> Agent[llmagent]
```

### Por que reranking é caro, e quando paga

Um reranker LLM custa uma chamada de modelo inteira por consulta — não um
lookup vetorial, uma geração de texto (ou, aqui, uma saída estruturada
JSON) sobre até `rerankBatch` candidatos inteiros, incluindo o texto de
cada um no prompt. Isso é ordens de magnitude mais lento e mais caro que
uma busca vetorial. Vale a pena quando:

- a fusão RRF (ou a busca densa/esparsa sozinha) já traz o candidato certo
  para dentro do conjunto considerado, mas não necessariamente para o
  **topo** — e o consumidor downstream (um agente que só lê o primeiro
  resultado, um sistema que corta em top-1) se importa com POSIÇÃO exata,
  não só com "está lá dentro";
- existem pares de documentos lexicalmente parecidos mas com respostas
  opostas (exatamente o par-armadilha `runbook-checkout-latency.md` ×
  `runbook-postgres-connection-pool.md` — ver Passo a passo 6 para o caso
  medido de verdade) — um LLM lendo o texto completo distingue "aumentar o
  pool" de "não aumentar o pool"; um score de similaridade lexical/semântica
  não tem esse tipo de raciocínio disponível.

Não vale a pena quando hit@k já está saturado nas configurações mais
baratas E o consumidor downstream não é sensível à posição exata dentro do
top-k (um agente que lê os 5 resultados e sintetiza, em vez de confiar cegamente
no primeiro).

### O que hit rate@k e MRR medem — e o que NÃO medem

`rag.Evaluate` (Lab 12 parte A, [`../05-rag-fundamentos/rag/eval.go`](../05-rag-fundamentos/rag/eval.go))
mede duas coisas, e só duas:

- **hit rate@k**: fração de perguntas em que pelo menos um chunk relevante
  apareceu entre os top-k resultados.
- **MRR**: média de `1/rank` do primeiro chunk relevante encontrado (0 se
  nenhum apareceu no top-k considerado).

O que isso **não** mede:

- **a qualidade da resposta final do agente.** `Evaluate` roda direto contra
  um `rag.Retriever` — nunca chama o LLM que gera a resposta. Um retriever
  com hit@5=1.0 ainda permite um agente citar a seção errada, sintetizar mal,
  ou (se a `Instruction` falhar) alucinar apesar do contexto certo estar lá.
  Retrieval perfeito é necessário, não suficiente.
- **se o RESTANTE do top-k é lixo.** hit@k é binário por caso — um chunk
  relevante em qualquer posição dentro do top-k conta como acerto total,
  mesmo que os outros k-1 sejam irrelevantes.
- **latência ou custo.** Nenhuma das duas métricas sabe que o reranker fez
  uma chamada de LLM a mais; ver Passo a passo 6 para os números reais desse
  lab, que precisam ser lidos ao lado do tempo de execução do teste, não só
  da tabela.
- **quão errado é um "quase certo".** Um caso do par-armadilha em que o
  retriever devolve a seção ERRADA do documento CERTO (ver Passo a passo 6 —
  isso aconteceu de verdade neste corpus) conta como "miss" exatamente como
  um retriever que devolveu um documento completamente aleatório — a
  métrica não distingue "quase lá" de "nada a ver".

### Teoria complementar, sem implementação — quando cada técnica vale o custo

Nenhuma das três abaixo tem código neste lab. Estão aqui porque aparecem em
toda conversa séria sobre RAG em produção, e "quando isso vale a pena" é
uma pergunta de custo/benefício, não de "é mais sofisticado, logo é melhor".

| Técnica | O que é | Quando vale o custo operacional |
|---|---|---|
| **GraphRAG** | Extrai entidades e relações do corpus para um grafo de conhecimento antes de indexar; a consulta pode então navegar relações (`A depende de B depende de C`) em vez de só similaridade textual. | Corpus onde a resposta certa exige juntar fatos de VÁRIOS documentos por uma relação estrutural (ex.: "quais serviços são afetados transitivamente por uma mudança no auth-gateway?") — algo que nem denso nem esparso respondem, porque nenhum dos dois "entende" dependência. Custo: um pipeline de extração de entidades/relações (ele mesmo passível de erro), reprocessado a cada atualização do corpus, e uma infraestrutura de grafo a mais para operar. Não compensa para corpus pequenos ou perguntas que já são respondidas por "qual chunk fala sobre X" — que é o caso deste lab inteiro.
| **Contextual retrieval** (Anthropic, 2024) | Antes de indexar cada chunk, um LLM gera uma frase de contexto ("este chunk é da seção Mitigation do runbook de latência do checkout-api...") e prefixa o chunk com ela antes de embeddar/indexar. | Corpora com chunks que perdem contexto crítico ao serem isolados — uma tabela sem cabeçalho, um "isso" que refere a um parágrafo anterior cortado pelo chunker. Custo: uma chamada de LLM POR CHUNK no momento da ingestão (não da consulta — mais barato que reranking, mas ainda não-trivial em um corpus de milhões de chunks) e a necessidade de reingestão completa sempre que o prompt de contextualização muda. Este lab evita o problema de outra forma: `NewSectionChunker` (Lab 05) já preserva a heading como `Chunk.Section`, então "de que seção isto veio" nunca se perde no chunking em primeiro lugar — o problema que contextual retrieval resolve não se manifesta do mesmo jeito aqui.
| **Multi-query / RAG-fusion** | Em vez de uma consulta, o LLM gera N variações da pergunta do usuário (paráfrases, sub-perguntas), cada uma é buscada separadamente, e os resultados são fundidos (frequentemente com RRF — a mesma técnica deste lab, um nível acima). | Perguntas ambíguas ou compostas, onde uma única formulação de query erra o vocabulário do corpus por azar de frase. Custo: N buscas em vez de 1 (multiplicando o custo de QUALQUER configuração deste lab — denso, híbrido, ou híbrido+rerank — por N), mais uma chamada de LLM para gerar as variações. Convergir com a fusão híbrida deste lab é possível (RRF sobre RRF), mas empilha latência sobre latência — vale a pena quando o golden set mostrar que consultas mal-formuladas são uma fração significativa das falhas, não como default.

## Passo a passo

1. **Confirmar a API de collection híbrida — a fonte venceu o plano.**

   ```bash
   for s in NewVectorsConfigMap SparseVectorConfig VectorsConfig VectorParamsMap \
            CreateCollection QueryPoints PrefetchQuery NewQuerySparse NewQueryDense \
            NewQueryFusion NewVectorsSparse Modifier SparseIndexConfig; do
     echo "### $s"; go doc github.com/qdrant/go-client/qdrant.$s | head -20
   done
   ```

   Toda forma que o plano original supôs bateu com o `go doc` real — com
   **uma** divergência real: `NewVectorsSparse(indices, values) *Vectors`
   constrói o vetor de um ponto SEM nome (o formato que
   `QdrantStore`/Lab 05 usa). Para uma collection híbrida — vetor denso
   NOMEADO + vetor esparso NOMEADO no MESMO ponto — o formato certo é outro
   par de funções, no singular: `NewVectorDense(vec) *Vector` e
   `NewVectorSparse(indices, values) *Vector`, combinados em
   `NewVectorsMap(map[string]*Vector{...}) *Vectors`. `hybrid.go` usa esse
   segundo par; ver `HybridStore.Ingest`.

   Confirmado também, sem surpresa: `CreateCollection.SparseVectorsConfig`
   é um campo de primeira classe do struct (não uma opção escondida), e
   `Query API`'s `QueryPoints` aceita `Prefetch []*PrefetchQuery` mais um
   `Query` de topo — exatamente o shape de "um `Prefetch` denso, um
   `Prefetch` esparso, `Query: NewQueryFusion(Fusion_RRF)` no topo" que o
   plano pedia. A fusão roda inteiramente do lado do Qdrant: não há RRF
   reimplementado em Go neste pacote.

2. **Testes que não precisam de rede — `rerank_test.go`.**

   `NewLLMReranker`/`NewRerankingRetriever` foram escritos com um
   `fakeLLM` e um `recordingRetriever` determinísticos, sem nenhuma chamada
   de rede. Todo o desenvolvimento ficou verde de primeira, exceto um bug
   real no PRÓPRIO teste, pego pela suíte:

   ```bash
   go test ./labs/05-rag-fundamentos/rag/ -run TestLLMReranker_BatchCapsPromptSizeAndPreservesTail -v
   ```
   ```
   --- FAIL: TestLLMReranker_BatchCapsPromptSizeAndPreservesTail (0.00s)
       rerank_test.go:185: prompt sent to the model contained a candidate beyond batch=3: "You are a search relevance judge. [...] Candidates (N=3):\n[0] \n[1] \n[2] \n"
   FAIL
   ```

   Causa: o fixture original usava `Chunk.ID` de uma letra só (`"d"`,
   `"e"`) e o teste checava `strings.Contains(prompt, "d")` — mas o prompt
   em INGLÊS contém a letra `"d"` em dezenas de palavras comuns
   ("candidate", "index" não, mas "do not omit"... etc.), então a asserção
   sempre batia, mesmo com o comportamento CORRETO (o candidato `d` de fato
   não estava no prompt). Corrigido trocando o critério de "contém o ID de
   uma letra" para "contém o `Chunk.Text` completo e único de cada
   candidato" — texto longo o bastante para nunca colidir por acidente:

   ```bash
   go test ./labs/05-rag-fundamentos/rag/ -run TestLLMReranker_BatchCapsPromptSizeAndPreservesTail -v
   ```
   ```
   --- PASS: TestLLMReranker_BatchCapsPromptSizeAndPreservesTail (0.00s)
   PASS
   ```

   Suíte completa (sem rede, sem infra):

   ```bash
   go test ./labs/05-rag-fundamentos/rag/ -v
   ```
   ```
   ...
   --- PASS: TestLLMReranker_ValidPermutation_ReordersAndAssignsDescendingScore (0.00s)
   --- PASS: TestLLMReranker_TopKTruncatesAfterReordering (0.00s)
   --- PASS: TestLLMReranker_MalformedOutput (0.00s)
       --- PASS: TestLLMReranker_MalformedOutput/out-of-range_index (0.00s)
       --- PASS: TestLLMReranker_MalformedOutput/duplicate_index (0.00s)
       --- PASS: TestLLMReranker_MalformedOutput/incomplete:_too_short (0.00s)
       --- PASS: TestLLMReranker_MalformedOutput/incomplete:_too_long (0.00s)
       --- PASS: TestLLMReranker_MalformedOutput/not_JSON_at_all (0.00s)
       --- PASS: TestLLMReranker_MalformedOutput/JSON_but_not_an_int_array (0.00s)
       --- PASS: TestLLMReranker_MalformedOutput/empty_text_content (0.00s)
   --- PASS: TestLLMReranker_NilContentIsAnError (0.00s)
   --- PASS: TestLLMReranker_TransportErrorPropagates (0.00s)
   --- PASS: TestLLMReranker_BatchCapsPromptSizeAndPreservesTail (0.00s)
   --- PASS: TestRerankingRetriever_OverFetchesFromBase (0.00s)
   --- PASS: TestRerankingRetriever_OverFetchClampsUpToTopK (0.00s)
   --- PASS: TestRerankingRetriever_TopKRespectedAndOrdered (0.00s)
   --- PASS: TestRerankingRetriever_DegradesToBaseOrderingOnRerankerError (0.00s)
   --- PASS: TestRerankingRetriever_TopKLessOrEqualZeroIsAnError (0.00s)
   --- PASS: TestRerankingRetriever_Contract (0.00s)
       --- PASS: TestRerankingRetriever_Contract/topK_is_respected (0.00s)
       --- PASS: TestRerankingRetriever_Contract/results_are_ordered_by_descending_score (0.00s)
       --- PASS: TestRerankingRetriever_Contract/topK_larger_than_the_corpus_returns_everything,_no_error (0.00s)
       --- PASS: TestRerankingRetriever_Contract/partial_topK_returns_the_best_K,_not_merely_a_sorted_K (0.00s)
       --- PASS: TestRerankingRetriever_Contract/topK_<=_0_is_an_error (0.00s)
       --- PASS: TestRerankingRetriever_Contract/empty_query_is_an_error (0.00s)
       --- PASS: TestRerankingRetriever_Contract/every_returned_chunk_exists_in_the_ingested_corpus (0.00s)
       --- PASS: TestRerankingRetriever_Contract/the_exact_text_of_a_chunk_ranks_that_chunk_first (0.00s)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag	0.025s
   ```

   `TestRerankingRetriever_Contract` roda `RetrieverContract` (o mesmo
   contrato que `QdrantStore` passa, no Lab 05) contra
   `NewRerankingRetriever(sliceRetriever, identityReranker{}, 3)` — se o
   wrapper quebrasse o contrato (por exemplo, devolvendo resultados fora de
   ordem depois do reranking), não seria um `Retriever` válido.

3. **Políticas explícitas — malformação do LLM e falha do reranker.**

   Duas decisões distintas, cada uma testada separadamente:

   - **`NewLLMReranker.Rerank` sobre saída malformada do modelo** (índice
     fora de faixa, repetido, ou lista incompleta/longa demais): retorna um
     **erro descritivo**, não um resultado parcial/best-effort. Aceitar
     silenciosamente uma permutação quebrada esconderia exatamente a falha
     que este lab pede para testar. Ver `validatePermutation` em
     [`rerank.go`](../05-rag-fundamentos/rag/rerank.go) e o bloco
     `TestLLMReranker_MalformedOutput` acima (7 formas de malformação, cada
     uma com sua própria mensagem de erro).
   - **`RerankingRetriever.Retrieve` sobre um `Reranker` que falha**
     (qualquer erro, incluindo o do item anterior): **degrada para a ordem
     do retriever base**, sem propagar o erro — busca continua funcionando,
     só sem o reforço de reranking. A mesma lógica de "um verificador
     ortográfico quebrado não deveria derrubar a busca inteira". Ver
     `TestRerankingRetriever_DegradesToBaseOrderingOnRerankerError`.

   As duas políticas são compatíveis: o reranker LLM é rigoroso sobre o que
   aceita como saída válida do modelo, e o wrapper que o envolve é
   tolerante a essa rigidez — a rigidez de um vira a resiliência do outro,
   em vez de as duas se somarem numa busca frágil.

4. **O golden set — [`golden.go`](golden.go), 18 casos.**

   Todo `RelevantIDs` foi escrito lendo
   `labs/05-rag-fundamentos/corpus/*.md` diretamente — nunca rodando um
   retriever e gravando o que ele respondeu (essa inversão é exatamente o
   Exercício 4 quebrado de propósito). Assume `rag.NewSectionChunker(1500)`
   — o mesmo chunker que `main.go`'s `loadChunks` usa, sem a flag
   `ADK_LAB_CHUNKER` configurável que o Lab 05 expõe: trocar o chunker aqui
   quebraria todo `RelevantIDs` silenciosamente (ver o comentário de
   `goldenCases()`).

   Composição: 8 casos onde denso tende a ganhar (paráfrase, vocabulário
   diferente), 8 onde esparso tende a ganhar (identificador exato, métrica,
   número, flag), e 2 no par-armadilha
   `runbook-checkout-latency.md`×`runbook-postgres-connection-pool.md` —
   mesmo vocabulário (`pg_stat_activity`, "connection pool"), mitigação
   OPOSTA (elevar o teto 50→200 vs. explicitamente NÃO elevar e corrigir um
   vazamento de `tx.Rollback()`).

5. **`main.go` — três subcomandos, uma tool inalterada.**

   `ingest` popula DUAS collections Qdrant (`adk_labs_12_dense`,
   só-densa, formato idêntico ao Lab 05; `adk_labs_12_hybrid`, vetor denso
   + esparso nomeados no mesmo ponto). `eval` mede as três configurações
   contra `goldenCases()` e imprime a tabela. Nenhum subcomando muda
   `search_runbooks`/`SearchRunbooksArgs`/`RunbookHit`/a `Instruction` do
   agente — são cópia byte-a-byte do Lab 05; só a construção do
   `rag.Retriever` passado à tool muda, por `ADK_LAB_RETRIEVER`.

6. **Rodado de verdade — a tabela real.**

   ```bash
   make infra-up
   go run ./labs/12-rag-hibrido-avaliacao ingest
   ```
   ```
   ingest ok: 6 documentos, 36 chunks (chunker=section, maxRunes=1500) -> "adk_labs_12_dense" (dense) e "adk_labs_12_hybrid" (hybrid)
   ```

   ```bash
   go test -tags=integration ./labs/12-rag-hibrido-avaliacao/ -v -run Eval
   ```
   ```
   === RUN   TestEval_Configurations
       eval_test.go:111:
           | configuração | hit@3 | hit@5 | MRR |
           |---|---|---|---|
           | denso puro | 1.000 | 1.000 | 0.796 |
           | híbrido (RRF) | 1.000 | 1.000 | 0.898 |
           | híbrido + rerank | 1.000 | 1.000 | 1.000 |
   --- PASS: TestEval_Configurations (293.08s)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/12-rag-hibrido-avaliacao	293.091s
   ```

   **Leitura honesta.** hit@3 e hit@5 saturam em 1.000 nas TRÊS
   configurações — neste corpus de 36 chunks, o chunk certo está sempre
   dentro do top-3 de qualquer uma das três, então essas duas colunas não
   diferenciam nada aqui (efeito teto: um corpus de 6 milhões de chunks
   quase certamente NÃO saturaria hit@3 tão facilmente — ver a nota de
   escala abaixo). Quem conta a história inteira é o MRR: **0.796 → 0.898
   → 1.000**. Denso, sozinho, às vezes enfia o chunk certo em 2º ou 3º
   lugar em vez de 1º; híbrido melhora isso; híbrido+rerank acerta o
   ranking perfeito (MRR=1.000, todo caso com o chunk certo em 1º) nos 18
   casos.

   O caso concreto onde a intuição erra — o par-armadilha:

   ```
   pergunta: "payments-worker keeps queuing PgBouncer connections even during
              low traffic, and pg_stat_activity shows idle-in-transaction rows
              — should I raise the pool size?"
   resposta certa: runbook-postgres-connection-pool.md, seção Mitigation (#3)
                   ("Do not raise the pool ceiling...")

   denso   #1 runbook-postgres-connection-pool#4 (Root cause)
           #2 runbook-postgres-connection-pool#1 (Symptoms)
           #3 runbook-postgres-connection-pool#2 (Diagnosis)   ← primeiro relevante, rank 3
           #4 runbook-postgres-connection-pool#3 (Mitigation)  ← A RESPOSTA CERTA, fora do top-3
           #5 runbook-checkout-latency#4          ← o documento do par-armadilha aparece, mas só no rank 5

   híbrido #1 runbook-postgres-connection-pool#1 (Symptoms)
           #2 runbook-postgres-connection-pool#4 (Root cause)
           #3 runbook-postgres-connection-pool#2 (Diagnosis)   ← primeiro relevante, rank 3 (igual ao denso)
           #4 runbook-postgres-connection-pool#3 (Mitigation)  ← ainda fora do top-3

   rerank  #1 runbook-postgres-connection-pool#3 (Mitigation)  ← A RESPOSTA CERTA, agora em 1º
           #2 runbook-postgres-connection-pool#1 (Symptoms)
           #3 runbook-postgres-connection-pool#2 (Diagnosis)
   ```

   A intuição comum sobre este par-armadilha é "o risco é confundir os DOIS
   DOCUMENTOS" — nenhuma das três configurações faz isso aqui: os cinco
   primeiros resultados de denso e híbrido são quase inteiramente do
   documento certo (`postgres-connection-pool`, só um chunk de
   `checkout-latency` aparece, e no rank 5, fora de qualquer k relevante).
   O erro real é mais sutil e só aparece olhando o ranking de verdade:
   Diagnosis/Symptoms/Root cause do documento CERTO compartilham mais
   vocabulário literal com a pergunta (`PgBouncer`, `idle-in-transaction`,
   `pg_stat_activity` aparecem quase textualmente na seção Diagnosis) do
   que a seção que de fato responde a pergunta (Mitigation, que fala em
   "não subir o teto" sem repetir esses termos). Nem denso nem BM25 sabem
   distinguir "seção que MENCIONA os sintomas" de "seção que RESPONDE a
   pergunta feita" — só o reranker, lendo o texto completo e julgando
   relevância à pergunta específica, promove a Mitigation para o topo.
   Confirmado também pela tool de verdade, rodada interativamente
   (`ADK_LAB_RETRIEVER=hybrid+rerank`, mesma pergunta):

   ```
   Agent -> **Não, você não deve aumentar o pool.**
   Segundo o `runbook-postgres-connection-pool.md`, seção `Mitigation`,
   aumentar o limite do pool apenas adia o esgotamento de conexões, pois não
   resolve o vazamento. [...]
   ```

   **Nota de escala.** Este resultado (hybrid ganha em MRR, rerank ganha
   mais ainda) não é "hybrid search sempre vence" generalizado — é o que
   ESTE golden set, sobre ESTE corpus de 36 chunks, mostrou. Um corpus de
   produção de milhões de chunks tem muito mais candidatos competindo por
   cada posição do top-k, então hit@k deixa de saturar tão facilmente
   quanto saturou aqui — nesse regime, a diferença apareceria em hit@k
   também, não só em MRR, e o custo do reranker (uma chamada de LLM por
   consulta, sobre um conjunto MUITO maior de candidatos plausíveis) cresce
   junto. A conclusão certa deste lab é "meça no SEU corpus antes de gastar
   com reranking", não "reranking sempre compensa 20 pontos de MRR".

   ```bash
   make infra-down
   ```

7. **A prova que importa: a tool do Lab 05 não mudou.**

   Mesma pergunta, três backends, três invocações do MESMO
   `search_runbooks`/`SearchRunbooksArgs`/`Instruction`:

   ```bash
   printf 'como mitigo latência alta no checkout-api?\n' \
     | ADK_LAB_RETRIEVER=dense go run ./labs/12-rag-hibrido-avaliacao console
   ```
   ```
   Agent -> Segundo o arquivo `runbook-checkout-latency.md`, seção `Mitigation`, [...]
   1. **Aumentar o limite do pool de conexões**: O valor padrão de `DB_POOL_MAX_CONNS` é 50; eleve para 200 [...]
   ```

   ```bash
   printf 'como mitigo latência alta no checkout-api?\n' \
     | ADK_LAB_RETRIEVER=hybrid go run ./labs/12-rag-hibrido-avaliacao console
   ```
   ```
   Agent -> Segundo o arquivo **runbook-checkout-latency.md**, seção **Mitigation**, [...]
   1. **Aumentar o limite do pool de conexões:** O padrão do `DB_POOL_MAX_CONNS` é 50. Eleve o valor para 200 [...]
   ```

   Nenhuma linha de `search_runbooks`, `SearchRunbooksArgs`,
   `Instruction`, ou do wiring do `llmagent` sabe qual das duas rodou —
   exatamente a promessa do `Retriever` do Lab 05.

## Exercícios

1. *(fácil)* **Rode o par-armadilha você mesmo, nos três backends.** Ingerido
   o corpus (`go run ./labs/12-rag-hibrido-avaliacao ingest`), rode a MESMA
   pergunta do Passo a passo 6 (`payments-worker keeps queuing PgBouncer
   connections...`) por `ADK_LAB_RETRIEVER=dense`, depois `=hybrid`, depois
   `=hybrid+rerank`, pelo console. Confira se a resposta muda de "pode
   aumentar o pool" para "não deve aumentar o pool" nalgum ponto — e RELEIA
   a análise de ranking do Passo a passo 6 para explicar por quê.

2. *(médio)* **`rerankBatch`/`rerankOverFetch` pequenos vs. grandes.** Em
   `main.go`, `rerankOverFetch = 10` e `rerankBatch = 10` cobrem
   folgadamente os cortes k=3/k=5 que `eval` usa. Reduza os dois para `3` e
   rode `eval` de novo. Duas perguntas para responder a partir do que você
   observar: (a) o hit@5 de "híbrido+rerank" pode cair abaixo de 1.000
   agora? Por quê (pense em quantos candidatos sobram para o reranker
   reordenar quando `overFetch=topK=3` e o teste pede k=5). (b) o prompt
   enviado ao modelo fica menor — isso é sempre uma vitória de custo, ou
   existe uma pergunta do golden set em que um `batch` pequeno demais corta
   candidatos que deveriam competir pelo topo?

3. *(o exercício central)* **Leia a tabela medida, escolha uma
   configuração, e justifique com os números — não com a intuição.** Rode
   o Passo a passo 6 até o fim (ou use a tabela colada ali, já real). A
   partir dela: qual configuração você colocaria em produção para este
   corpus, e por quê? A resposta correta depende de custo/latência que a
   tabela sozinha não mostra — declare explicitamente que trade-off você
   está fazendo (ex.: "MRR perfeito não justifica uma chamada de LLM a mais
   por busca, se o consumidor já lê os 5 resultados" é uma resposta válida;
   "vale a pena porque X consumidor confia cegamente no top-1" também é,
   se X for verdade no seu caso). Aponte, sem ambiguidade, o caso do golden
   set em que sua intuição inicial (provavelmente "o risco é confundir os
   dois documentos do par-armadilha") errou o motivo real (ver Passo a
   passo 6).

4. *(quebrado de propósito)* **Golden set enviesado.** Ver
   [`solucao/exercicio-4-golden-enviesado/`](solucao/exercicio-4-golden-enviesado/)
   e [`solucao/README.md`](solucao/README.md) para a transcrição completa.
   Antes de olhar a solução: um colega escreveu um golden set rodando o
   retriever ATUAL e gravando o top-1 de cada pergunta como "a resposta
   certa" — muito mais rápido que ler 6 arquivos de corpus à mão. Rodado
   contra ESSE MESMO retriever, o hit@3 e o MRR desse golden set batem em
   1.000 sempre. Isso prova que o retriever é ótimo? Explique, em termos
   do que `RelevantIDs` realmente representa em cada um dos dois golden
   sets, por que a resposta é não — e o que aconteceria com essa métrica se
   o retriever piorasse amanhã (por exemplo, um `ADK_LAB_EMBED_MODEL`
   trocado por engano).

## Critérios de sucesso

- **(a)** As métricas rodam como teste automatizado, sem intervenção manual:
  `go test -tags=integration ./labs/12-rag-hibrido-avaliacao/ -v -run Eval`
  imprime a tabela das três configurações — colada de verdade no Passo a
  passo 6, não inventada.
- **(b)** Você sabe dizer, a partir dos SEUS números (ou dos números
  colados aqui, se ainda não rodou ao vivo), qual configuração escolheria
  para este corpus e por quê — incluindo o trade-off de custo/latência que
  a tabela sozinha não mostra (Exercício 3).
- **(c)** Você sabe apontar, sem ambiguidade, um caso do golden set em que
  a intuição inicial errou o motivo real do erro de ranking (o par-armadilha,
  Passo a passo 6) — não só "hybrid ganhou", mas ONDE especificamente
  (seção errada do documento certo, não o documento errado).
- **(d)** `go test ./labs/05-rag-fundamentos/rag/ -v` e
  `go test ./labs/12-rag-hibrido-avaliacao/ -v` passam, sem rede e sem
  infra — incluindo `TestRerankingRetriever_Contract`
  (8 subtestes, o mesmo `RetrieverContract` que `QdrantStore` passa no
  Lab 05).
- **(e)** Você viu `TestLLMReranker_BatchCapsPromptSizeAndPreservesTail`
  falhar de verdade (bug real no teste, não no código de produção) e
  passar depois — Passo a passo 2 tem a transcrição vermelha e verde
  completa.
- **(f)** `go build ./...`, `go vet ./...`/`go vet -tags=integration ./...`,
  e `golangci-lint run ./...`/`golangci-lint run --build-tags=integration ./...`
  (0 issues nos dois modos) passam para o módulo inteiro.
- **(g)** `make test` passa sem nenhuma infra no ar (nenhum teste deste
  lab fora de `//go:build integration` toca rede).
- **(h)** A mesma tool `search_runbooks` respondeu corretamente sob os três
  valores de `ADK_LAB_RETRIEVER`, com a MESMA `Instruction` e o MESMO
  wiring de agente — Passo a passo 7.
- **(i)** O Exercício 4 foi rodado (`solucao/exercicio-4-golden-enviesado/`)
  e você sabe explicar, em uma frase, por que um golden set derivado do
  retriever atual não mede nada além de "o retriever concorda consigo
  mesmo".

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `qdrant não respondeu (rode `make infra-up`)` em qualquer subcomando | Qdrant não está de pé, ou `QDRANT_URL` aponta para o endereço errado (gRPC, porta 6334 — não a 6333 REST). |
| `evaluate denso puro at k=3: rag: query collection "adk_labs_12_dense": ...` (ou `adk_labs_12_hybrid`) mencionando que a collection não existe | `eval`/`TestEval_Configurations` rodou antes de `go run ./labs/12-rag-hibrido-avaliacao ingest`. As duas collections são populadas juntas por `ingest`; `eval` só lê. |
| `rag: llm reranker: incomplete permutation: model returned N indices, want M` (ou `out-of-range index`/`duplicate index`) numa chamada de verdade a um modelo real | Comportamento esperado, não um bug — é exatamente a malformação que `NewLLMReranker` foi desenhado para detectar (Passo a passo 3). Se aparecer com `ADK_LAB_RETRIEVER=hybrid+rerank` pelo console, a busca não trava: `RerankingRetriever` degrada para a ordem híbrida sem reranking (mesma política, ver o mesmo Passo a passo). |
| Métricas voltam todas zeradas depois de mexer no chunker | `goldenCases()` assume `rag.NewSectionChunker(1500)` — IDs como `runbook-checkout-latency#3` só existem com ESSE chunker exato. `main.go` deste lab não expõe `ADK_LAB_CHUNKER` (ao contrário do Lab 05) exatamente para evitar isso; se você editar `loadChunks` para usar outro chunker, reescreva `golden.go` junto. |
| `TestEval_Configurations`/`TestBiasedGoldenSetIsTautologicallyPerfect` param sem rodar, sem erro | `QDRANT_URL` não setada — `go test -tags=integration` sem essa env pula com `t.Skip`, de propósito (ver `make test` no Critério de sucesso (g)). |
| Corrida de `eval` demora ~5 minutos | Real, não um travamento: 18 casos × 2 cortes (k=3,k=5) × 3 configurações = 108 avaliações de `Retrieve`, e a configuração "híbrido+rerank" soma uma chamada de LLM por avaliação em cima do embedding. Ver a nota de escala no Passo a passo 6 sobre por que isso importa para custo em produção. |
| `unable to parse version` / `Client version is not compatible with server version` nos logs | Aviso do `qdrant-go-client` sobre a imagem `qdrant/qdrant:v1.15.5` do `docker-compose.yml` vs. a versão do client (`v1.18.3`) — inofensivo, mesma mensagem que já aparecia no Lab 05. |

## Próximo lab

[Lab 13 — RAG agêntico como grafo](../13-rag-agentico-grafo/README.md)
