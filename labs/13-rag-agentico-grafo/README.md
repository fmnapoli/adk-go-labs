# Lab 13 — RAG agêntico como grafo

## Objetivo

Fechar o Módulo 5 fundindo as duas metades do curso: as primitivas de grafo
do Módulo 4 (nós, rotas condicionais, loop com limite — Labs 07/08/11) sobre
a pilha de retrieval dos Labs 05/12 (`rag.Retriever`). O resultado é
**corrective RAG**: em vez de "busca uma vez, responde o que vier", um
**grader** (`llmagent` com `OutputSchema`) julga se a evidência recuperada
é boa o bastante, e o **grafo** — não o grader, não uma `while` escondida —
decide o que fazer a seguir.

```
Start → rewrite → retrieve → grade ─┬─(sufficient)→ answer
             ↑                      ├─(retry)──────→ retrieve   (com limite)
             └──────────────────────┴─(rewrite)────→ rewrite    (com limite)
                                    └─(Default)────→ answer_degraded
```

`decideRoute` ([`grade.go`](grade.go)) é a política de roteamento inteira,
como função Go pura, exaustivamente testada por tabela — é ela que garante
que o loop **não pode** continuar depois que o orçamento de iterações
acaba, mesmo se o grader continuar pedindo mais uma tentativa. O
exercício quebrado de propósito (Exercícios, item 4) mostra o que acontece
sem essa garantia: rodado de verdade, sem limite algum, contra uma pergunta
genuinamente fora do corpus.

## Conceitos

| Símbolo | Onde |
|---|---|
| `workflow.NewFunctionNode[IN,OUT]` | [`workflow/function_node.go:61`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L61) |
| `workflow.NewEmittingFunctionNode[IN,OUT]` (só ela pode setar `Event.Routes`) | [`workflow/function_node.go:91`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L91) |
| `workflow.NewAgentNode(a, cfg)` | [`workflow/agent_node.go:86`](https://github.com/google/adk-go/blob/v2.1.0/workflow/agent_node.go#L86) |
| `workflow.StringRoute` (tipo) / `workflow.Default` (var) | [`workflow/workflow.go:76`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L76) / [`:109`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L109) |
| `workflow.Edge`, `workflow.Start` | [`workflow/workflow.go:118`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L118) / [`:125`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L125) |
| `workflow.Chain`, `workflow.Concat` | [`workflow/edgebuilder.go:71`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L71) / [`:83`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L83) |
| `workflow.NodeConfig` | [`workflow/config.go:55`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L55) |
| `workflowagent.New(cfg)` | [`agent/workflowagent/workflow.go:47`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L47) |
| `llmagent.New(cfg)` / `llmagent.Config.OutputSchema` | [`agent/llmagent/llmagent.go:35`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L35) / [`:311`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L311) |
| `agent.Context` (`.Session()`, `.InvocationID()`, `.State()`) | [`agent/context.go:142`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L142) (`Session`/`InvocationID` herdados de `InvocationContext`, [`:76`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L76)/[`:78`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L78)) |
| `session.State` (interface `Get`/`Set`) | [`session/session.go:53`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L53) |
| `session.Event.Routes` / `.Output` | [`session/session.go:126`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L126) / [`:138`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L138) |
| `runner.NewInMemory(appName, a)` | [`runner/runner.go:129`](https://github.com/google/adk-go/blob/v2.1.0/runner/runner.go#L129) |
| `model.LLM.GenerateContent` (chamada direta ao modelo, sem `llmagent`) | [`model/llm.go:26`](https://github.com/google/adk-go/blob/v2.1.0/model/llm.go#L26) |
| `rag.Retriever`, `rag.NewQdrantStore`, `rag.LoadCorpus`, `rag.NewSectionChunker` (`labs/05-rag-fundamentos/rag`, deste repo) — **NÃO fazem parte do ADK** | [`retriever.go`](../05-rag-fundamentos/rag/retriever.go), [`qdrant.go`](../05-rag-fundamentos/rag/qdrant.go) |
| `genai.Schema` (`OutputSchema` do grader) — **biblioteca externa** (`google.golang.org/genai`), não é ADK | usado do mesmo jeito que no Lab 02/08 |
| `decideRoute`, `Grade`, `parseGradeOutput` — **deste lab, não do ADK** | [`grade.go`](grade.go) |

- `AgentNode` entrega a saída de um agente **com `OutputSchema`** como
  `map[string]any` — não como string (`workflow/agent_node.go`'s
  `AgentNode.Run` nunca faz parsing próprio; o parsing já aconteceu dentro
  do `llmagent` antes do evento chegar ao node). Confirmado ao vivo neste
  lab do mesmo jeito que o Lab 08 confirmou para o seu router LLM: ver
  Passo a passo.
- Só `NewEmittingFunctionNode` pode setar `Event.Routes` — é por isso que
  o grader (um `AgentNode`) e o nó "route" (um `NewEmittingFunctionNode`)
  são dois nós SEPARADOS, não um só: o `AgentNode` não tem como emitir uma
  rota sozinho.
- `Event.Output` de um `AgentNode` com `OutputSchema` é **só** a resposta
  estruturada do agente — nunca carrega adiante o que foi input desse
  agente. A query e os chunks recuperados, que o nó "route" precisa para
  decidir o payload do próximo nó, têm que vir de outro lugar:
  `session.State`, escrito por "retrieve" antes do grader rodar. Ver
  Teoria.
- Uma aresta `Default` ausente faz o grafo morrer em silêncio — sem erro,
  sem trava visível (Lab 08 provou). Este grafo tem uma dupla proteção:
  `decideRoute` já devolve `answer_degraded` explicitamente tanto para
  orçamento esgotado quanto para grade malformado; `Default` é a segunda
  linha de defesa, para o dia em que `routeGrade` emitir algo que não bate
  com nenhum `StringRoute` conhecido.

## Teoria

### Onde mora o contador de iteração, e por quê

O Lab 03 estabeleceu que `agent.Context.State().Set` grava um delta no
evento do turno (`ctx.Actions().StateDelta`) e, ao mesmo tempo, atualiza o
mapa "ao vivo" da sessão — visível a uma leitura no MESMO turno antes mesmo
do evento ser persistido. Este lab usa uma variante de baixo nível dessa
mesma mecânica, e a escolha exata — não `ctx.State()`, uma chave por
`ctx.InvocationID()`, e por quê — foi verificada contra o código-fonte
antes de confiar nela, não assumida da tabela simplificada do Lab 03:

1. **Por que precisa de `session.State` para o loop funcionar.** O nó
   "grade" é um `AgentNode` envolvendo um `llmagent` com `OutputSchema`. O
   `Event.Output` que ele produz é **só** `{verdict, reasoning}` — nunca a
   query nem os chunks que foram o INPUT desse agente
   (`workflow/agent_node.go`'s `AgentNode.Run` nunca mescla input em
   output). O nó "route", que roda logo depois, precisa desses dois
   valores para montar o payload do próximo nó (uma query, para
   `retry`/`rewrite`; a evidência inteira, para `answer`/`answer_degraded`)
   — e não tem de onde tirá-los a não ser de `session.State`, onde
   "retrieve" os deixou. É o mesmo problema, exatamente, que o modo LLM do
   Lab 08 resolveu com `alertStateKey`
   (`labs/08-routing/main.go`) — resolvido aqui do mesmo jeito
   (`loopStateKey`, `main.go`).
2. **Por que `ctx.Session().State()`, não `ctx.State()`.**
   `ctx.State()` (o wrapper `callbackContextState`,
   `agent/common_context.go:441-458`) grava o valor em DOIS lugares: no
   `Event.Actions.StateDelta` do turno atual (o que fica gravado na
   história persistida da sessão) E no mapa ao vivo. `ctx.Session().State()`
   escreve só no mapa ao vivo — o mesmíssimo mapa, por baixo
   (`session/inmemory.go`'s `(*state).Set` grava direto em `s.state[key]`,
   e `(*session).State()` devolve essa mesma referência para todo nó do
   `Run`). Este lab usa a segunda forma de propósito: o contador e o
   payload do loop são bookkeeping interno, não fato de conversa — não há
   motivo para eles aparecerem no `StateDelta` persistido do evento.
3. **Por que a chave inclui `ctx.InvocationID()`, e não é fixa.** Aqui está
   o ponto que exigiu ler o código-fonte, não confiar na tabela do Lab 03:
   o Lab 03 descreve `temp:` como "descartado ao fim do turno — nunca
   persiste", o que sugeriria "uma chave fixa com prefixo `temp:` já
   resolveria o reset automático entre turnos". **Não resolve.**
   `(*session).appendEvent` (`session/inmemory.go`) aplica o
   `Event.Actions.StateDelta` **completo e sem filtro** ao mapa ao vivo via
   `updateSessionState` — `trimTempDeltaState` só filtra o que é escrito no
   **registro persistido do evento** (a história replayable), não o que
   fica no mapa em memória durante o processo. Ou seja: mesmo uma chave
   `temp:` continuaria visível no mapa ao vivo na PRÓXIMA invocação da MESMA
   sessão (uma segunda pergunta digitada na mesma conversa `console`) — uma
   chave fixa deixaria essa segunda pergunta começar com um orçamento de
   iteração já the zerado, herdado da primeira. Escopar a chave por
   `ctx.InvocationID()` (um valor novo, garantidamente único, a cada turno)
   evita isso sem precisar limpar nada explicitamente: uma invocação nova
   simplesmente nunca enxerga a chave de uma invocação anterior. O custo é
   que entradas de invocações passadas nunca são removidas — inofensivo
   para uma sessão do tamanho deste lab, e não é o tipo de estado que este
   lab persiste entre reinícios de processo (não há modo
   `ADK_LAB_SESSION=sqlite` aqui, ao contrário do Lab 03).

```mermaid
flowchart LR
    subgraph turno["uma invocação (Start → ... → answer/answer_degraded)"]
        RW[rewrite] -->|"seeda loopState\nse ainda não existe"| ST["session.State\nlab13_loop:&lt;invocationID&gt;"]
        RT[retrieve] -->|"Results, CurrentQuery"| ST
        GR["grade (AgentNode)\nOutput = {verdict,reasoning} SÓ"] -.->|"NÃO carrega\na query/chunks"| RO
        ST -->|"lido de volta"| RO[route]
        RO -->|"Iteration++, LastReasoning"| ST
    end
```

### `decideRoute`: por que é pura, e por que isso é o que a torna testável

`decideRoute(g Grade, iter, maxIter int) string` não recebe `agent.Context`,
não lê `session.State`, não faz I/O — é uma função Go comum sobre três
valores. Essa separação é o que permite `grade_test.go` cobrir toda a
política — grade suficiente, insuficiente com orçamento, insuficiente sem
orçamento, grade malformado — como tabela, em microssegundos, sem grafo,
sem LLM, sem rede. A parte IMPURA (ler/incrementar o contador em
`session.State`, decidir o payload do próximo nó) vive inteiramente em
`routeGrade` (`main.go`), que CHAMA `decideRoute` e age sobre a resposta —
nunca o contrário. `TestGraph_RoutesEachGradeCorrectly`
(`main_test.go`) prova a segunda metade da afirmação: que a aresta certa
está de fato ligada a cada rota que `decideRoute` pode devolver — uma
`decideRoute` perfeita com uma aresta ligada ao nó errado seria um bug
tão real quanto o inverso, e só um teste no nível do grafo pega esse.

### Um grade malformado nunca pode alimentar o loop

A garantia central deste lab, e a que o exercício quebrado de propósito
(Exercícios, item 4) demonstra a AUSÊNCIA dela: `decideRoute` trata
QUALQUER `Verdict` fora de `{"sufficient","retry","rewrite"}` —
vazio, com capitalização errada, lixo — como `answer_degraded`
**incondicionalmente**, sem olhar `iter`/`maxIter`. Um grader que um dia
viola o próprio `OutputSchema` (ou uma mudança de modelo que pare de
respeitar o `Enum`) não pode, por si só, manter o loop rodando — mesmo com
orçamento de sobra. `grade_test.go`'s `TestDecideRoute` cobre exatamente
essa combinação ("verdict com lixo degrada mesmo com orçamento cheio").

### `retry` vs. `rewrite`: quem decide, e o que cada um muda de verdade

O `Verdict` do grader não é um booleano "sufficient/insufficient" — é uma
de três strings, e a escolha entre `retry` e `rewrite` é do PRÓPRIO
grader (`graderInstruction`, `main.go`), não de uma heurística separada:

- **`retry`**: os chunks recuperados parecem no tópico certo, mas a
  resposta completa pode estar em evidência ainda não recuperada — o
  documento certo existe, mas a seção-chave não entrou no `topK` anterior.
  `retrieveChunks` (`main.go`) reage a isso CRESCENDO `topK` a cada
  iteração (`defaultTopK + iteration*retryTopKStep`, até `maxTopK`) —
  mesma query, mais candidatos.
- **`rewrite`**: os chunks recuperados estão fora de alvo — documento
  errado, tópico errado, ou o vocabulário da pergunta não bate com o do
  corpus para este assunto. `rewriteQuery` (`main.go`) reage pedindo ao
  modelo uma query reformulada, usando a `LastReasoning` do grader como
  pista do que mudar — mesma evidência potencial, vocabulário diferente.

Um corretor que só soubesse fazer uma das duas coisas (só re-buscar, ou só
reformular) erraria a metade dos casos: mais candidatos da MESMA query não
ajuda quando a query em si está fora de alvo, e reformular não ajuda
quando a query já está certa e só faltava pedir mais resultados.

### Corrective RAG no contexto mais amplo — o que este grafo NÃO cobre

Este lab implementa uma forma de **corrective RAG** — um grader julga a
evidência e o controle de fluxo reage — mas não é a única forma, nem a
mais sofisticada. Três variações aparecem com frequência em sistemas RAG
de produção; nenhuma tem implementação neste lab:

| Técnica | O que é | Onde encaixaria neste grafo |
|---|---|---|
| **Self-RAG** (Asai et al., 2023) | O próprio modelo que GERA a resposta decide, token a token, quando precisa buscar mais evidência — reflection tokens emitidos inline, não um grader externo separado. | Substituiria "grade" + "route" por um único `llmagent` que decide E gera ao mesmo tempo — perderia a separação limpa "quem decide" / "quem despacha" que este lab (e o Lab 08) tratam como o ponto central, ganhando menos latência por não ter um round-trip de grading separado. |
| **GraphRAG** | Extrai entidades e relações do corpus para um grafo de conhecimento ANTES de indexar; a consulta navega relações (`A depende de B`) em vez de só similaridade textual. | Trocaria só o "retrieve" — o resto do grafo (grade/route/rewrite/answer) não sabe nem precisa saber se a evidência veio de um vetor ou de uma travessia de grafo de conhecimento. Vale o custo quando a resposta certa exige juntar fatos de VÁRIOS documentos por uma relação estrutural — não é o caso deste corpus de 6 runbooks. |
| **Multi-query / RAG-fusion** | Em vez de uma query por iteração, gerar N variações e fundir os resultados (RRF — a mesma técnica do Lab 12, um nível acima). | Trocaria "rewrite" por "gera N reformulações" e "retrieve" por "N buscas + fusão" — multiplica o custo de CADA iteração por N, então só compensa se o golden set mostrar que a query mal-formulada, sozinha, já é uma fração grande das falhas. |

## Passo a passo

1. **Subir a infra e ingerir o corpus** (mesmo corpus dos Labs 05/12,
   collection própria deste lab):

   ```bash
   make infra-up
   go run ./labs/13-rag-agentico-grafo ingest
   ```
   ```
   ingest ok: 6 documentos, 36 chunks (chunker=section, maxRunes=1500), collection "adk_labs_13_graph"
   ```

2. **TDD sobre `decideRoute` — vermelho, depois verde.**

   Escrevendo `grade_test.go` antes de `grade.go` existir:

   ```bash
   go test ./labs/13-rag-agentico-grafo/ -run TestDecideRoute -v
   ```
   ```
   # github.com/fmnapoli/adk-go-labs/labs/13-rag-agentico-grafo [...]
   labs/13-rag-agentico-grafo/grade_test.go:13:11: undefined: Grade
   labs/13-rag-agentico-grafo/grade_test.go:23:13: undefined: Grade
   ...
   FAIL	github.com/fmnapoli/adk-go-labs/labs/13-rag-agentico-grafo [build failed]
   ```

   Depois de escrever `grade.go` (`Grade`, as constantes de rota/veredito,
   `decideRoute`, `parseGradeOutput`):

   ```bash
   go test ./labs/13-rag-agentico-grafo/ -v
   ```
   ```
   --- PASS: TestDecideRoute (0.00s)
       --- PASS: TestDecideRoute/sufficient_no_primeiro_passe (0.00s)
       --- PASS: TestDecideRoute/sufficient_mesmo_com_orçamento_já_esgotado (0.00s)
       --- PASS: TestDecideRoute/retry_com_orçamento_disponível (0.00s)
       --- PASS: TestDecideRoute/retry_na_última_iteração_ainda_dentro_do_orçamento (0.00s)
       --- PASS: TestDecideRoute/rewrite_com_orçamento_disponível (0.00s)
       --- PASS: TestDecideRoute/rewrite_na_última_iteração_ainda_dentro_do_orçamento (0.00s)
       --- PASS: TestDecideRoute/retry_exatamente_no_limite_(iter_==_maxIter)_degrada (0.00s)
       --- PASS: TestDecideRoute/rewrite_exatamente_no_limite_(iter_==_maxIter)_degrada (0.00s)
       --- PASS: TestDecideRoute/retry_acima_do_limite_degrada_(...) (0.00s)
       --- PASS: TestDecideRoute/orçamento_zero:_primeira_insuficiência_já_degrada (0.00s)
       --- PASS: TestDecideRoute/verdict_vazio_degrada_mesmo_com_orçamento_cheio (0.00s)
       --- PASS: TestDecideRoute/verdict_com_lixo_degrada_mesmo_com_orçamento_cheio (0.00s)
       --- PASS: TestDecideRoute/verdict_com_capitalização_errada_degrada_(...) (0.00s)
   --- PASS: TestParseGradeOutput (0.00s)
       (7 subtestes)
   --- PASS: TestRenderDegraded (0.00s)
       (2 subtestes — a mensagem de answer_degraded, testada direto, sem grafo)
   --- PASS: TestGraph_RoutesEachGradeCorrectly (0.00s)
       (6 subtestes — ver item 3 abaixo)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/13-rag-agentico-grafo	0.012s
   ```

3. **O teste no nível do grafo — sem LLM, grader falso.**

   `main_test.go`'s `TestGraph_RoutesEachGradeCorrectly` prova que cada
   veredito chega no NÓ certo — não só que `decideRoute` devolve a string
   certa. Só o nó "grade" é falso (`fakeGradeNode`, uma `FunctionNode` pura
   que planta um veredito escolhido e semeia `loopState.Iteration`); o nó
   "route" é o `routeGrade` de PRODUÇÃO, sem nenhuma alteração — a mesma
   função que `main.go` usa de verdade. Seis casos: `sufficient` →
   `answer`; `retry`/`rewrite` com orçamento → o respectivo loop-back;
   `retry`/`rewrite` no limite → `answer_degraded`; um veredito que não é
   nenhum dos três conhecidos → `answer_degraded` via `workflow.Default`.

4. **Três perguntas de ponta a ponta.** (`env -u GOOGLE_API_KEY -u
   GEMINI_API_KEY` só porque este shell tinha as duas variáveis exportadas
   por fora do repo com uma chave inválida — ver Troubleshooting; normalmente
   basta o `.env`.)

   **(a) Acerta de primeira — `sufficient` já na 1ª chamada de grade:**

   ```bash
   printf 'qual foi o pico da taxa de erro durante a interrupção do auth-gateway em março de 2026?\n' \
     | go run ./labs/13-rag-agentico-grafo console
   ```
   ```
   Agent -> {"verdict":"sufficient","reasoning":"The retrieved postmortem directly answers that the peak error rate during the March 2026 auth-gateway outage was 71.5%."}Segundo o arquivo `postmortem-2026-03-auth-outage.md`, seção `Postmortem: auth-gateway Outage — 2026-03-11` (e também na seção `Symptoms`), o pico da taxa de erro durante a interrupção do `auth-gateway` em março de 2026 foi de **71,5%**.
   ```

   **(b) Exige uma nova tentativa — `retry` na 1ª chamada, `sufficient` na 2ª:**

   ```bash
   printf 'como mitigo latência alta no checkout-api?\n' \
     | go run ./labs/13-rag-agentico-grafo console
   ```
   ```
   Agent -> {
     "verdict": "retry",
     "reasoning": "The retrieved chunks from runbook-checkout-latency.md cover diagnosis, root cause, and long-term follow-up, but omit the immediate mitigation/remediation steps section."
   }{"verdict":"sufficient","reasoning":"The retrieved runbook explicitly details immediate and standing mitigation steps for high latency on checkout-api, including raising db.pool.maxConns to 200 and performing a rolling restart of the deployment."}Para mitigar a latência alta no `checkout-api`, as seguintes ações devem ser tomadas conforme o arquivo **`runbook-checkout-latency.md`**, seção **Mitigation**:

   1. **Aumentar o limite do pool de conexões (Ação Imediata):** Elevar o valor de `DB_POOL_MAX_CONNS` de 50 para 200 alterando as configurações do Helm (`db.pool.maxConns=200`).
   2. **Reinício gradual dos pods (Em incidente):** [...]
   3. **Adicionar Circuit Breaker (Mitigação contínua):** [...]
   4. **Tratar como vazamento:** [...]
   ```

   A primeira chamada pediu `retry` porque o `topK` inicial (5) trouxe
   diagnóstico/causa-raiz/follow-up mas não a seção `Mitigation` em si;
   `retrieveChunks` cresceu `topK` para a segunda tentativa (5+4=9) e desta
   vez a seção certa entrou.

   **(c) Sem resposta no corpus — degrada, não fica em loop:**

   ```bash
   printf 'como faço rotação de chaves de acesso IAM da AWS no pipeline de deploy?\n' \
     | go run ./labs/13-rag-agentico-grafo console
   ```
   ```
   Agent -> {"verdict":"rewrite","reasoning":"..."}
   {"verdict": "rewrite", "reasoning": "..."}
   {"verdict": "rewrite", "reasoning": "The retrieved chunks discuss TLS certificate rotation and identity provider JWKS key rotation for auth-gateway, rather than AWS IAM access key rotation in CI/CD deployment pipelines."}Não encontrei evidência suficiente no corpus para responder com confiança a "como faço rotação de chaves de acesso IAM da AWS no pipeline de deploy?" depois de 2 tentativa(s) de busca/reformulação. Razão da última avaliação: The retrieved chunks discuss TLS certificate rotation and identity provider JWKS key rotation for auth-gateway, rather than AWS IAM access key rotation in CI/CD deployment pipelines.. Reformule a pergunta ou confirme se o tema está coberto pelos runbooks.
   ```

   Três chamadas de grade (iterações 0, 1 e 2 — `maxIterations = 2`), as
   três `rewrite` (o corpus não tem NADA sobre chaves IAM da AWS, então
   reformular a query nunca ajudaria — mas o grafo não sabe disso de
   antemão, só descobre pelo orçamento se esgotando). Na terceira chamada,
   `decideRoute` força `answer_degraded` mesmo o grader ainda pedindo
   `rewrite` — é exatamente o corte que `TestDecideRoute`'s "rewrite
   exatamente no limite" testa isoladamente.

   **Um bug real, achado rodando isto de ponta a ponta, não por teste
   nenhum:** a primeira versão de `answer_degraded` era um
   `workflow.NewFunctionNode` comum. `cmd/launcher/console/console.go`'s
   loop de eventos só imprime `Event.Output` como *fallback*, quando
   NENHUM evento do turno teve `Event.Content` (texto) — e as três
   respostas JSON do grader, impressas ANTES do nó degradado rodar, já
   tinham marcado esse turno como "já imprimiu conteúdo". A mensagem de
   degradação existia (dá pra confirmar no `Event.Output`), mas nunca
   aparecia na tela — silenciosamente. `workflow/function_node.go`'s
   `FunctionNode.Run` (variante NÃO-emitting) só transforma uma `string`
   de retorno em `Event.Content` para tipos específicos (`*genai.Content`,
   `genai.Content`); qualquer outra coisa, incluindo `string`, vira só
   `Event.Output`. A variante EMITTING (`runEmitting`) trata `string` como
   caso especial e SEMPRE promove para `Event.Content` — trocar
   `NewFunctionNode` por `NewEmittingFunctionNode` em `answer_degraded`
   (sem nunca chamar `emit` no corpo) resolveu, e é o que está no `main.go`
   final. Um segundo bug irmão: `LastReasoning` só era atualizado dentro do
   `case RouteRetry, RouteRewrite` de `routeGrade` — na chamada que
   finalmente estoura o orçamento, a rota decidida é `RouteAnswerDegraded`,
   então esse `case` nunca rodava, e a mensagem de degradação citava a
   razão do penúltimo grade, não do último. Corrigido movendo a atribuição
   para ANTES do `switch`, incondicional.

5. **O exercício quebrado, rodado de verdade — ver Exercícios, item 4.**

## Exercícios

1. *(fácil)* **O par-armadilha do Lab 12, agora com um grader em cima.**
   Rode a pergunta do par-armadilha
   (`labs/12-rag-hibrido-avaliacao/golden.go`): *"payments-worker keeps
   queuing PgBouncer connections even during low traffic, and
   pg_stat_activity shows idle-in-transaction rows — should I raise the
   pool size?"*. Confira: o grader aceita a primeira busca como
   `sufficient`, ou pede `retry`/`rewrite`? A resposta final cita a seção
   `Mitigation` de `runbook-postgres-connection-pool.md` (a correta — "não
   suba o teto") ou a de `runbook-checkout-latency.md` (a errada — os dois
   documentos compartilham vocabulário)? Releia `graderInstruction`
   (`main.go`) e aponte a frase específica que instrui o grader a
   desconfiar exatamente desse padrão.

2. *(médio)* **`maxIterations = 0`.** Troque a constante em `main.go` para
   `0` e rode de novo a pergunta (b) do Passo a passo (`como mitigo
   latência alta no checkout-api?`) — a que precisou de um `retry` real com
   o valor padrão (`2`). Quantas chamadas de grade acontecem agora?
   `decideRoute`'s tabela de teste já teria avisado: procure o caso
   "orçamento zero: primeira insuficiência já degrada" em
   `grade_test.go` e confira se o comportamento ao vivo bate com o que o
   teste promete.

3. *(o exercício central)* **`retryTopKStep`/`defaultTopK`.** O `retry` da
   pergunta (b) precisou de exatamente UMA rodada extra (`topK` 5→9) para
   virar `sufficient`. Reduza `defaultTopK` para `2` e rode a mesma
   pergunta de novo. O grader ainda converge para `sufficient` dentro do
   orçamento de 2 iterações (`maxIterations`), ou agora degrada? Se
   degradar, isso é uma falha do GRADER, do RETRIEVER, ou do
   ORÇAMENTO — e como você decide qual das três, olhando só a saída?
   (Pista: rode com `maxIterations` bem maior temporariamente e veja se
   eventualmente converge — se sim, o orçamento padrão é curto demais para
   esse `defaultTopK`; se não, o problema não é o orçamento.)

4. *(quebrado de propósito)* **O grader em loop sem limite de
   iterações.** Ver
   [`solucao/exercicio-4-loop-sem-limite/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/13-rag-agentico-grafo/solucao/exercicio-4-loop-sem-limite)
   — `decideRouteUnbounded` ali é `decideRoute` (`grade.go`) com os
   parâmetros `iter`/`maxIter` REMOVIDOS: a função não tem como saber
   quantas vezes o loop já rodou, porque ninguém a informa. Antes de
   rodar: o que você espera que aconteça, e o que (se algo) você espera
   que pare o processo?

   > **Este exercício gasta dinheiro de verdade, e nada dentro do programa
   > o faz parar.** Cada iteração é uma chamada paga de embedding + uma de
   > grade. Na execução registrada abaixo foram **19 chamadas de grade em
   > 60 segundos**, e a única coisa que interrompeu o processo foi o
   > `timeout 60s` do shell. **Nunca rode sem o `timeout`** — e se você
   > estiver numa chave com billing ativo, considere reduzir para
   > `timeout 15s`, que já é mais que suficiente para ver o padrão.

   Rodado de verdade, com uma pergunta genuinamente fora do corpus (chaves
   IAM da AWS) e limitado por FORA via `timeout 60s` — não por nada dentro
   do programa:

   ```bash
   timeout 60s go run ./labs/13-rag-agentico-grafo/solucao/exercicio-4-loop-sem-limite
   ```
   ```
   iteration 1: verdict="retry" reasoning="..." -> route="retry"
   iteration 2: verdict="retry" reasoning="..." -> route="retry"
   ...
   iteration 19: verdict="retry" reasoning="..." -> route="retry"
   ```

   **19 chamadas reais de grade em 60 segundos, todas `retry`, nenhuma
   jamais `sufficient` — e o processo só parou porque o `timeout` do shell
   matou o processo (`exit code 124`).** Nada dentro do programa jamais
   pediu para parar: sem o `timeout` externo, isto teria continuado
   indefinidamente, uma chamada de LLM real atrás da outra, pelo mesmo
   motivo que `TestDecideRoute`'s casos de "grade malformado" e "orçamento
   esgotado" existem — só que aqui, sem `decideRoute` de verdade por trás,
   não há nada para os pegar. É a transcrição completa (e a leitura
   completa do porquê) que está no relatório m5-task-3 e resumida na Teoria
   acima, seção "Um grade malformado nunca pode alimentar o loop" — este
   exercício quebra deliberadamente a OUTRA metade da mesma garantia: não é
   o veredito que está malformado aqui, é o CORTE por orçamento que nunca
   existiu.

## Critérios de sucesso

- **(a)** `go test ./labs/13-rag-agentico-grafo/ -v` passa: `TestDecideRoute`
  (13 subtestes, cobrindo sufficient/retry/rewrite × orçamento
  disponível/esgotado, e grade malformado — nunca faz `retry`/`rewrite`),
  `TestParseGradeOutput` (7 subtestes), `TestRenderDegraded` (2 subtestes)
  e `TestGraph_RoutesEachGradeCorrectly`
  (6 subtestes, no nível do grafo, grader falso, sem LLM) — todos offline.
- **(b)** As três perguntas de ponta a ponta (Passo a passo 4) rodaram de
  verdade: uma respondida na primeira chamada de grade, uma que precisou
  de `retry` (ou `rewrite`) e convergiu, uma que esgotou o orçamento e
  terminou em `answer_degraded` — nunca em loop.
- **(c)** Você sabe apontar, no código (`main.go`'s `loopStateKey`),
  exatamente por que a chave de `session.State` inclui
  `ctx.InvocationID()` e não é fixa — incluindo o motivo verificado no
  código-fonte (`session/inmemory.go`) que faz uma chave `temp:` fixa
  também não resolver sozinha (Teoria).
- **(d)** O exercício quebrado (item 4) foi rodado de verdade, bound por
  `timeout` externo, e você sabe dizer com precisão o que parou o processo
  — e que NÃO foi nada dentro do grafo.
- **(e)** `go build ./...`, `go vet ./...` / `go vet -tags=integration ./...`,
  `golangci-lint run ./...` / `golangci-lint run --build-tags=integration ./...`
  (0 issues nos dois modos) passam para o módulo inteiro.
- **(f)** `make test` passa sem nenhuma infra no ar — nenhum teste deste
  lab toca rede ou Qdrant.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `Qdrant não respondeu em "localhost:6334" (...)` em `ingest` ou `console` | Qdrant não está de pé (`make infra-up`), ou `console` rodou antes de `ingest` popular `adk_labs_13_graph`. |
| `retrieve: no loop state for invocation ... (rewrite must run first)` | `retrieve` foi alcançado sem passar por `rewrite` antes — só acontece se o grafo for religado errado (as arestas de `buildGraph` sempre passam por `rewrite` primeiro, seja via `Start` ou via a rota `rewrite`). |
| `route: decideRoute returned unrecognized route "..."` | Defensivo — só dispara se `decideRoute` for editado para devolver uma quinta string além das quatro que `grade_test.go` cobre. Não deveria acontecer com o código como está. |
| A resposta de `answer_degraded` não aparece no console, só as respostas JSON do grader | Era um bug real deste lab (ver Passo a passo 4) — `answer_degraded` como `NewFunctionNode` comum deixava a mensagem presa em `Event.Output` sem nunca virar `Event.Content`, e o launcher só usa `Output` como fallback quando NENHUM evento anterior do turno teve texto. Corrigido usando `NewEmittingFunctionNode`. Se você reintroduzir esse padrão em outro nó terminal, o sintoma é este. |
| `Warning: Both GOOGLE_API_KEY and GEMINI_API_KEY are set. Using GOOGLE_API_KEY.` seguido de `API key not valid` | Não é um bug deste lab — é o shell tendo AMBAS as variáveis exportadas de fora do repo (perfil do usuário), com uma delas desatualizada/errada; `labkit.LoadEnv`'s "processo vence sobre o `.env`" (Lab 00) faz a variável do shell vencer mesmo quando o `.env` do repo tem uma chave válida. Contorno: `env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ...` força a releitura do `.env`. |
| `unable to parse version` / `Client version is not compatible with server version` | Aviso do `qdrant-go-client` sobre a versão da imagem do `docker-compose.yml` vs. a do client — inofensivo, mesma mensagem que já aparece nos Labs 05/12. |
| O loop nunca degrada, mesmo depois de várias perguntas sem resposta no corpus | Confira se você está rodando o `main.go` do lab (com `maxIterations = 2` e `decideRoute` de verdade) e não o exercício quebrado (`solucao/exercicio-4-loop-sem-limite`), que remove o corte de propósito — ver Exercícios, item 4. |

## Próximo lab

[Lab 14 — Resiliência e reflexão](../14-resiliencia-reflexao/README.md)
