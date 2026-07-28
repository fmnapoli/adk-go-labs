# Lab 05 — RAG fundamentos (Qdrant)

## Objetivo

Entender, batendo de frente com o código, que o ADK Go não abstrai vector
store: não existe um pacote `rag` no SDK, nenhum `Retriever` embutido, nada
equivalente ao que outros frameworks chamam de "RAG integration". Este lab
constrói chunking, geração de embeddings, ingestão e retrieval à mão contra
um Qdrant local (partes A e B, já prontas em `rag/`), expõe a busca ao
modelo como uma tool comum via `tool/functiontool.New` — atrás de uma
interface `Retriever` que é do lab, não do ADK — e fecha provando a
agnosticidade real dessa escolha: reimplementar o mesmo `Retriever` sobre
PostgreSQL + pgvector sem mudar uma linha do agente que o consome
(Exercício 4, com solução em [`solucao/exercicio-4-pgvector/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/05-rag-fundamentos/solucao/exercicio-4-pgvector)).

## Conceitos

| Símbolo | Onde |
|---|---|
| `tool.Tool` (interface: `Name`/`Description`/`IsLongRunning`) | [`tool/tool.go:38`](https://github.com/google/adk-go/blob/v2.1.0/tool/tool.go#L38) |
| `functiontool.New[TArgs, TResults]` | [`tool/functiontool/function.go:79`](https://github.com/google/adk-go/blob/v2.1.0/tool/functiontool/function.go#L79) |
| `functiontool.Config` | [`tool/functiontool/function.go:37`](https://github.com/google/adk-go/blob/v2.1.0/tool/functiontool/function.go#L37) |
| `agent.Context` (interface; embute `context.Context`) | [`agent/context.go:142`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L142) |
| `llmagent.New` / `llmagent.Config` | [`agent/llmagent/llmagent.go:35`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L35) |
| `launcher.Config` | [`cmd/launcher/launcher.go:58`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/launcher.go#L58) |
| `full.NewLauncher` | [`cmd/launcher/full/full.go:31`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/full/full.go#L31) |
| `rag.Retriever` / `rag.Ingester` (interfaces **do lab**, não do ADK) | [`rag/retriever.go:21`](rag/retriever.go#L21) |
| `rag.RetrieverContract` (bateria de testes que qualquer `Retriever` deve passar) | [`rag/contract.go`](rag/contract.go) |
| `rag.Chunker` / `rag.NewFixedSizeChunker` / `rag.NewSectionChunker` | [`rag/chunk.go:30`](rag/chunk.go#L30) |
| `rag.Embedder` / `rag.NewGeminiEmbedder` | [`rag/embed.go:35`](rag/embed.go#L35) |
| `rag.QdrantStore` (implementa `Retriever` + `Ingester` sobre Qdrant) | [`rag/qdrant.go:57`](rag/qdrant.go#L57) |
| `genai.Models.EmbedContent` | **biblioteca externa**, `google.golang.org/genai` v1.63.0 — **não** faz parte de `reference/adk-go` |
| `qdrant.Client.Query` / `.Upsert` / `.CreateCollection` | **biblioteca externa**, `github.com/qdrant/go-client` v1.18.3 — **não** faz parte de `reference/adk-go` |
| `pgx.Batch` / `pgxpool.Pool` (Exercício 4) | **biblioteca externa**, `github.com/jackc/pgx/v5` — **não** faz parte de `reference/adk-go` |

Toda a superfície ADK deste lab é uma única função: `functiontool.New`. Tudo
o mais neste diretório — cliente Qdrant/pgx, chunking, embeddings — é código
de aplicação que o lab escreveu (partes A/B), não uma feature do framework.
`rag.Retriever` é a interface que faz essa fronteira explícita: `main.go`
(este arquivo) depende só dela, nunca de `*rag.QdrantStore` diretamente — é
essa linha (ou falta dela) que o Exercício 4 testa.

## Teoria

### O pipeline completo

```mermaid
flowchart TD
    subgraph ingest["ingestão (offline, subcomando 'ingest')"]
        C["corpus/*.md"] --> L["LoadCorpus"] --> CH["Chunker<br/>fixed vs section"]
        CH --> E1["Embedder<br/>TaskType=RETRIEVAL_DOCUMENT"]
        E1 --> U["Upsert no Qdrant<br/>ID determinístico = idempotente"]
    end
    subgraph query["consulta (online, por turno)"]
        Q["pergunta do usuário"] --> E2["Embedder<br/>TaskType=RETRIEVAL_QUERY"]
        E2 --> S["Query topK"] --> R["[]Result"]
    end
    U -.->|"mesma collection"| S
    R --> T["functiontool search_runbooks"] --> A["llmagent<br/>cita source e section"]
```

Duas metades que rodam em momentos diferentes e nunca se tocam diretamente:
ingestão é um subcomando (`ingest`) que roda uma vez (ou toda vez que o
corpus muda) e sai; consulta é o loop normal do agente, um turno de cada
vez. A única coisa que as conecta é a collection do Qdrant — se ingestão
nunca rodou, ou rodou contra uma collection diferente, consulta encontra uma
collection vazia (ou inexistente) e retorna zero resultados. Isso não é um
bug, é o comportamento correto de duas etapas desacopladas — e é
exatamente o primeiro item do Troubleshooting.

### Por que `TaskType` difere entre documento e consulta

`rag/embed.go` chama a API de embeddings com `TaskType: "RETRIEVAL_DOCUMENT"`
para o corpus (`EmbedDocuments`) e `TaskType: "RETRIEVAL_QUERY"` para a
pergunta do usuário (`EmbedQuery`). Isso não é um parâmetro decorativo: o
modelo de embeddings da Gemini é treinado para produzir representações
**assimétricas** — um documento longo e uma pergunta curta sobre o mesmo
fato não deveriam, geometricamente, ficar no mesmo lugar do espaço vetorial
só porque falam da mesma coisa; `TaskType` diz ao modelo qual dos dois
papéis cada texto está desempenhando, para que a similaridade de cosseno
entre os dois seja calibrada para esse papel. Usar o mesmo `TaskType` dos
dois lados (o Exercício 3 pede para tentar) não quebra nada de forma óbvia
— a chamada continua funcionando, os vetores continuam tendo a dimensão
certa — mas a geometria deixa de estar otimizada para "pergunta busca
documento", que é exatamente o caso de uso deste lab.

Na prática, com o corpus de 6 documentos deste lab (Teoria, mais abaixo, e
Exercícios), a diferença raramente aparece na resposta final do agente para
perguntas fáceis — ver a nota honesta no Exercício 3.

### Por que `Chunk` carrega `Section` e `Source`

Um `Chunk` (`rag/chunk.go`) não é só `Text`: carrega `Source` (o arquivo de
origem) e `Section` (o heading mais próximo, para o `sectionChunker`). Isso
não é metadado de conveniência — é o que separa RAG de "alucinação com
passos extras". Um LLM com um monte de texto relevante no contexto ainda
pode inventar um detalhe plausível, misturar dois documentos, ou generalizar
demais; a única forma de o USUÁRIO verificar se a resposta veio do corpus
(e de qual parte dele) é a resposta citar `Source`/`Section` explicitamente
— e a única forma de o agente conseguir citar isso é a tool devolver essa
informação junto com o texto, não só o texto. É por isso que a
`Instruction` deste lab (`main.go`) é explícita: "Every fact you state MUST
be attributed... name the source file and the section" — sem essa
obrigação, nada nos Critérios de sucesso seria verificável sem confiar
cegamente no modelo, o que o Lab 00 já mostrou (3/3) ser uma aposta ruim.

### O trade-off do tamanho do chunk

`ADK_LAB_CHUNKER` escolhe entre dois `Chunker`s com filosofias opostas:

- **`fixed`** (`NewFixedSizeChunker(500, 80)`) — janelas de tamanho fixo em
  runas, com overlap, ignorando completamente a estrutura do markdown. Um
  chunk pode começar no meio de uma frase e terminar no meio de outra.
- **`section`** (`NewSectionChunker(1500)`) — um chunk por seção
  (`## Diagnosis`, `## Mitigation`, ...), subdividindo só se a seção passar
  do teto. Preserva a unidade semântica que o autor do runbook já desenhou.

O trade-off central: **chunk grande dá mais contexto, mas dilui o sinal**
(o embedding de um chunk de 1500 runas é uma média de tudo que está nele —
se metade é relevante e metade não, a metade irrelevante "puxa" o vetor
para longe da pergunta). **Chunk pequeno é mais preciso, mas perde o
entorno** (uma frase isolada pode ser tecnicamente sobre o tópico certo e
ainda assim inútil sem a frase anterior que dá o contexto — "aumente o
limite" sem saber qual limite, de qual serviço). Não existe um vencedor
universal; o Exercício 1 pede para medir isso com perguntas reais em vez de
assumir.

### A armadilha do vocabulário compartilhado

O corpus tem um par deliberado: `runbook-checkout-latency.md` e
`runbook-postgres-connection-pool.md` compartilham vocabulário pesado —
"PgBouncer", "pool ceiling", `pg_stat_activity`, "idle in transaction" — e
cada um até menciona o outro por nome. As respostas corretas são opostas:
checkout-api deve **aumentar** o pool (50→200, é capacidade, não bug);
payments-worker **não deve** aumentar o pool (é um vazamento de conexão por
`tx.Rollback()` faltando — aumentar só adia o esgotamento). Um retriever
"o chunk mais parecido vence" ingênuo, apontado para o documento errado,
produz uma mitigação ativamente prejudicial. Testado durante a implementação
deste lab com a pergunta ambígua "as conexões com o banco esgotaram e
`pg_stat_activity` mostra muitas conexões, devo aumentar o pool?" (sem
nomear o serviço): o agente chamou `search_runbooks`, recebeu chunks dos
dois documentos, e respondeu corretamente **condicionando** a resposta ao
diagnóstico ("se for vazamento... se for pico de tráfego..."), citando os
dois runbooks por nome. Esse par é justamente o material bruto do Lab 12
(reranking) — reduzir a ambiguidade que `topK` sozinho não resolve.

### IDs determinísticos e idempotência

`rag.QdrantStore` deriva o ID de cada ponto do Qdrant a partir de
`Chunk.ID` via um hash UUIDv5 (`chunkPointID`, `rag/qdrant.go`) — Qdrant só
aceita UUID ou inteiro sem sinal como ID de ponto, e `Chunk.ID` (formato
`"doc#3"`) não é nenhum dos dois. Reingerir o mesmo corpus produz os mesmos
IDs, então `Upsert` **atualiza** os pontos existentes em vez de duplicá-los
— é isso que faz `go run ./labs/05-rag-fundamentos ingest` ser seguro de
rodar de novo (ver Critérios de sucesso, item d, com números reais). O
Exercício 4 nota que PostgreSQL não tem essa restrição: `Chunk.ID` já é um
`TEXT PRIMARY KEY` válido, então a solução pgvector usa `ON CONFLICT (id) DO
UPDATE` diretamente, sem a indireção do UUID — uma simplificação real que o
backend compra, não um acaso de implementação.

## Passo a passo

1. **Subir a infra e ingerir o corpus.**

   ```bash
   make infra-up
   go run ./labs/05-rag-fundamentos ingest
   ```

   Saída real (chunker padrão, `section`):

   ```
   ingest ok: 6 documentos, 36 chunks (chunker=section), collection "adk_labs_05_runbooks"
   ```

2. **Perguntar.**

   ```bash
   printf 'como mitigo latência alta no checkout-api?\n' | make run-05
   ```

   Resposta real observada (truncada): cita `runbook-checkout-latency.md`,
   seção `Mitigation`, com o fato distintivo do corpus —
   `DB_POOL_MAX_CONNS` de 50 (padrão) para 200 via Helm. Ver Critérios de
   sucesso para a verificação completa contra o corpus.

3. **Trocar o chunker e reingerir.**

   ```bash
   ADK_LAB_CHUNKER=fixed go run ./labs/05-rag-fundamentos ingest
   ```

   Saída real: `ingest ok: 6 documentos, 55 chunks (chunker=fixed-size),
   collection "adk_labs_05_runbooks"`. Repita a pergunta do passo 2 e
   compare — ver Exercício 1 para o que observar.

4. **Comparar as respostas nas mesmas perguntas.** O Exercício 1 pede
   exatamente isso, com um roteiro de 3 perguntas cobrindo os 3 documentos
   restantes do corpus (Kafka consumer lag, postmortem de auth-gateway).

## Exercícios

1. *(fácil)* Rode as mesmas 3 perguntas com `fixed` e com `section`
   (reingerindo entre uma e outra — passo 3 acima). Sugestão de perguntas,
   cada uma batendo em um documento diferente do corpus:

   - `como mitigo latência alta no checkout-api?`
   - `qual o índice do elasticsearch e o tópico do kafka afetados por lag no consumer? qual o threshold de lag?`
   - `qual foi a duração do incidente de jwks no auth-gateway e qual mudança foi feita no ttl do cache?`

   Rodado durante a implementação deste lab: as três perguntas acertaram o
   fato certo, com citação de fonte e seção, nos dois chunkers — o corpus é
   pequeno (36 a 55 chunks) e topicamente bem distinto o suficiente para que
   ambas as estratégias funcionem nessas perguntas diretas. Onde a diferença
   deveria aparecer, segundo a Teoria: perguntas cuja resposta depende de
   **duas frases não-adjacentes** dentro da mesma seção longa (o
   `fixedSizeChunker` pode cortar entre elas; o `sectionChunker` as mantém
   juntas se couberem no teto de 1500 runas), ou perguntas sobre um trecho
   de transição entre duas seções (onde o `fixedSizeChunker`, ignorando
   headings, pode capturar as duas metades num único chunk, e o
   `sectionChunker` as separa). Escreva sua conclusão a partir das
   respostas reais que você rodou, não da intuição — se as três perguntas
   sugeridas não mostrarem diferença para você também, tente uma que force
   uma dessas duas situações.

2. *(médio)* Baixe `defaultTopK` (constante em `main.go`) para 1 e depois
   para 20, reiniciando o agente entre uma mudança e outra (não precisa
   reingerir — só a consulta usa `topK`). Ache a pergunta que só acerta com
   `topK` alto — é o argumento para o reranking do Lab 12. Achado real
   rodando este experimento: com `topK=1`, uma pergunta ambígua o
   suficiente para bater nos dois documentos do par
   checkout-latency/postgres-connection-pool ainda produziu uma resposta
   correta, porque o modelo compensou chamando `search_runbooks` **mais de
   uma vez** com queries diferentes — um `topK` baixo por chamada não
   significa `topK` baixo por turno, se o modelo decide investigar em
   partes. Para isolar o efeito de verdade, meça o `Retriever` diretamente
   (um teste Go chamando `store.Retrieve(ctx, query, 1)` vs. `topK=20` e
   inspecionando `[]Result`), não só a resposta final do agente — o agente
   pode mascarar uma limitação do retriever com mais tool calls.

3. *(médio)* Troque `"RETRIEVAL_QUERY"` por `"RETRIEVAL_DOCUMENT"` na
   chamada de `EmbedQuery` (`rag/embed.go`) e meça a degradação nas mesmas
   perguntas do Exercício 1. Achado real rodando este experimento: nas três
   perguntas de fato distintivo direto (Exercício 1) e até na pergunta
   ambígua do par checkout-latency/postgres-connection-pool, a resposta
   final do agente não mudou de forma perceptível — o corpus é pequeno e
   topicamente bem separado o suficiente para que o `TaskType` errado não
   derrube a resposta final visivelmente. Isso não significa que o
   `TaskType` não importa (a Teoria explica por que ele deveria); significa
   que medir pela resposta final do LLM, num corpus pequeno, é um
   instrumento pouco sensível. Para medir de verdade: compare os `Score`
   brutos e a ordem de `[]Result` retornados por `store.Retrieve` chamando
   o `Retriever` diretamente (fora do agente) com os dois `TaskType`s, na
   mesma query — a diferença deve aparecer nos números antes de aparecer
   (se aparecer) na resposta em texto. Lembre de reverter a mudança em
   `rag/embed.go` depois — é um arquivo compartilhado com o resto do lab.

4. *(difícil — o exercício central)* Implemente `rag.Retriever` e
   `rag.Ingester` sobre **PostgreSQL + pgvector**, sem tocar em `main.go`
   nem na tool `search_runbooks`. A prova é dupla: `rag.RetrieverContract`
   (a mesma bateria que `rag.QdrantStore` passa) tem que passar contra a
   sua implementação, e o agente tem que continuar funcionando trocando
   **uma linha de construção**. Tente sozinho antes de olhar a solução —
   ela existe em [`solucao/exercicio-4-pgvector/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/05-rag-fundamentos/solucao/exercicio-4-pgvector),
   com o próprio README de soluções explicando as decisões (tipo de coluna,
   índice, driver Postgres escolhido e por quê).

## Critérios de sucesso

- **(a)** `go test ./labs/05-rag-fundamentos/...` passa sem infra nenhuma de
  pé (nem Qdrant nem PostgreSQL). Verificado:
  ```
  ok  	github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag	0.006s
  ?   	github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos	[no test files]
  ?   	github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/solucao/exercicio-4-pgvector	[no test files]
  ```
- **(b)** Com `-tags=integration` e Qdrant de pé, `rag.RetrieverContract`
  passa contra o Qdrant real (`TestQdrantStore_Contract`, todos os 8
  subtestes, incluindo o que rejeita um `Retriever` que devolve o pior K em
  vez do melhor K).
- **(c)** O agente cita fatos do corpus com arquivo de origem. Verificado
  com as 3 perguntas do Exercício 1 — nas três, a resposta nomeou o arquivo
  (`runbook-checkout-latency.md`, `runbook-kafka-consumer-lag.md`,
  `postmortem-2026-03-auth-outage.md`) e citou o fato distintivo exato do
  corpus (pool 50→200; índice `products-v3`/tópico `catalog-updates`/limite
  50000; TTL 3600→600s / 47 minutos). Uma pergunta fora do corpus ("qual é
  a receita de pão de queijo recomendada pelo runbook?") recebeu a resposta
  "Não encontrei nenhuma informação... no acervo de runbooks e postmortems"
  — confirmando que a `Instruction` também funciona no sentido contrário
  (recusar em vez de inventar).
- **(d)** Reingerir duas vezes **não** duplica — conferido via `Count` real
  da collection (não "no olho"): coleção zerada, `ingest` #1 → **36**
  pontos, `ingest` #2 (mesmo corpus, mesmo chunker) → **36** pontos.
- **(e)** O pgvector do Exercício 4 passa no mesmo contrato — `go test
  -tags=integration ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/`
  com `PGVECTOR_DSN` configurado: 8/8 subtestes de
  `TestPgvectorStore_Contract` mais `TestPgvectorStore_IngestIsIdempotent`
  (3 linhas → 3 linhas). Ver [`solucao/README.md`](solucao/README.md) para
  o log completo.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `search_runbooks` devolve vazio, ou o agente responde de forma genérica | Ingestão nunca rodou (ou rodou contra outra collection). Rode `go run ./labs/05-rag-fundamentos ingest` antes de `console`. |
| Processo falha imediatamente com "Qdrant não respondeu... Rode `make infra-up`" | O Qdrant não está de pé, ou `QDRANT_URL` aponta para o endereço errado. `main.go` chama `EnsureCollection` como health check antes de subir o agente — é intencional, não existe fallback silencioso para um retriever em memória. |
| `create collection` falha, ou os scores retornados parecem aleatórios/sem relação com a query | A collection existe com uma dimensão diferente da do embedder atual (`embeddingDims` em `main.go`, ou `ADK_LAB_EMBED_MODEL` trocado sem reingerir). `EnsureCollection` só verifica se a collection existe, não se o tamanho bate — apague a collection no Qdrant (dashboard em `localhost:6333/dashboard`, ou `DELETE /collections/<nome>`) e reingira. |
| Reingerir parece "duplicar" ou perder resultados antigos ao trocar `ADK_LAB_CHUNKER` sem apagar a collection primeiro | `chunkPointID` deriva o ID do ponto de `Chunk.ID` (`"<DocID>#<index>"`). Trocar de chunker muda quantos chunks cada documento produz — se o novo chunker produzir MENOS chunks para algum documento que o anterior, os pontos de índice mais alto do chunker antigo ficam **órfãos** na collection (não são sobrescritos, porque o novo ID nunca é gerado). Observado durante a implementação: trocar de `section`(1500)→`fixed`(500,80) não deixou órfãos neste corpus porque `fixed` produz mais chunks por documento em todos os 6 casos — mas isso é uma coincidência deste corpus/parâmetros, não uma garantia. Para uma comparação limpa entre chunkers, apague a collection entre uma ingestão e outra. |
| Resposta cita o runbook errado do par checkout-latency/postgres-connection-pool | Esperado quando a pergunta é genérica o suficiente (não nomeia o serviço) — ver "A armadilha do vocabulário compartilhado" na Teoria. Não é um bug do retriever; é o motivo de o Lab 12 existir. |
| `EmbedContent` retorna erro 400 `API_KEY_INVALID` mesmo com o `.env` preenchido com uma chave boa | **O ambiente do shell vence o `.env`.** `labkit.LoadEnv` só define uma variável que ainda não existe no processo (`os.LookupEnv` antes do `os.Setenv`), então uma `GOOGLE_API_KEY` velha exportada no seu `~/.zshrc` sombreia silenciosamente a chave correta do arquivo. Some com isso: `env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/05-rag-fundamentos ingest`. Note que `make run-05` **não** sofre disso, porque o Makefile faz `set -a && . ./.env`, que sobrescreve. Se as duas variáveis estiverem setadas, o SDK ainda avisa qual escolheu: `"Both GOOGLE_API_KEY and GEMINI_API_KEY are set. Using GOOGLE_API_KEY."`. Não é específico do Lab 05 — vale para qualquer lab no caminho Gemini API. |
| Ingestão lenta ou erro de rate limit num corpus maior que este | `rag/embed.go` já faz batching (`embedBatchSize = 32`) — se mesmo assim há rate limit, é a API de embeddings sendo chamada rápido demais; considere reduzir `embedBatchSize` ou adicionar um delay entre lotes (não implementado neste lab, que assume um corpus pequeno o suficiente para não precisar). |
| `TaskType` errado (Exercício 3) não muda a resposta final | Ver a nota honesta no próprio Exercício 3 — corpus pequeno/bem separado é um instrumento pouco sensível; meça `Score`/ordem de `[]Result` diretamente contra o `Retriever`, não só o texto da resposta. |

## Próximo lab

[Lab 06 — Workflow agents clássicos](../06-workflow-agents/README.md)
