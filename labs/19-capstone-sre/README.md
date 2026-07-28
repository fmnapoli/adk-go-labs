# Lab 19 — Capstone SRE

## Objetivo

Fechar o curso compondo, num grafo só, tudo que os Labs 01-18 já provaram
separadamente — e fechando o próprio ciclo de conhecimento do curso: o
postmortem que este pipeline gera é reingerido no Qdrant e passa a ser
recuperável pela busca de uma triagem seguinte, no mesmo processo, sem
reiniciar nada. **Este lab não introduz nenhum símbolo novo do ADK** — o
trabalho aqui é integração, sob carga de um cenário real, não descoberta de
API.

```
alerta → router LLM (Lab 08) → fan-out metrics/deploys (Lab 09)
       → join → merge → retrieve_runbooks, hybrid+rerank (Lab 12)
       → grade — evidência suficiente, ou re-busca (loop do Lab 13)
       → guard — veta ação proibida em código (Lab 15)
       → approve — checkpoint HITL (Lab 11)
       → execute — idempotente, com retry (Lab 14)
       → document — postmortem com OutputSchema (Lab 02)
       → close_loop: memory.Service (Lab 04) + reingestão no Qdrant (Lab 05/12)
```

Rodar isso de ponta a ponta contra um modelo e um Qdrant reais encontrou um
bug real que nenhum teste offline pega — a mesma categoria de achado que
fechou quase todo lab anterior (ver Passo a passo, item 5): `ctx.Session().State()`,
a mecânica que o Lab 13 usa para o loop de retry, **não sobrevive** a um
checkpoint HITL que pausa e retoma em duas chamadas separadas de
`r.Run` — mesmo dentro do mesmo processo, mesmo com o backend em memória.
A correção (e o motivo verificado no código-fonte, não assumido) está na
Teoria.

## Conceitos

### Tabela de rastreabilidade (etapa → lab → símbolo do ADK)

| Etapa do pipeline | Lab que ensinou | Símbolo do ADK envolvido |
|---|---|---|
| Alerta → router LLM decide investigar/ignorar | [Lab 08 — Routing](../08-routing/README.md) | `workflow.NewAgentNode` + `workflow.NewEmittingFunctionNode` lendo `Event.Routes`/`workflow.StringRoute` |
| Fan-out de investigadores (metrics, deploys) | [Lab 09 — Fan-out/fan-in](../09-fanout-fanin/README.md) | duas arestas condicionais para a mesma `Route`, convergindo em `workflow.NewJoinNode` |
| Runbooks: hybrid search + rerank | [Lab 12 — RAG híbrido](../12-rag-hibrido-avaliacao/README.md) | `rag.NewHybridStore`, `rag.NewRerankingRetriever` (`labs/05-rag-fundamentos/rag`) |
| Grader decide se a evidência basta ou se re-busca | [Lab 13 — RAG agêntico em grafo](../13-rag-agentico-grafo/README.md) | loop `route_grade → retrieve_runbooks → grade`, orçamento de iterações, `session.State` para carregar contexto que `AgentNode` descarta |
| Guardrail veta ação proibida | [Lab 15 — Guardrails](../15-guardrails/README.md) | veto em código (`guard.go`'s `forbiddenAction`), antes de qualquer aprovação humana — mesmo padrão de `BeforeToolCallback`, expresso como rota do grafo em vez de callback de tool |
| HITL aprova a ação | [Lab 11 — Human-in-the-loop](../11-human-in-the-loop/README.md) | `workflow.ResumeOrRequestInput`, `workflow.NodeConfig.RerunOnResume` |
| Executor idempotente, com retry | [Lab 14 — Resiliência e reflexão](../14-resiliencia-reflexao/README.md) | `workflow.NodeConfig.RetryConfig` |
| Documentador com saída estruturada | [Lab 02 — Instructions & Output](../02-instructions-output/README.md) | `llmagent.Config.OutputSchema` |
| Grava o incidente na memória | [Lab 04 — Memória de longo prazo](../04-memoria-longo-prazo/README.md) | `memory.Service.AddSessionToMemory` |
| Reingere o postmortem no Qdrant, fechando o ciclo | [Lab 05 — RAG fundamentos](../05-rag-fundamentos/README.md) | `rag.Ingester.Ingest` — idempotente via UUIDv5 sobre `Chunk.ID` |

### Símbolos, com citação verificada

| Símbolo | Onde |
|---|---|
| `workflow.NewFunctionNode[IN,OUT]` | [`workflow/function_node.go:61`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L61) |
| `workflow.NewEmittingFunctionNode[IN,OUT]` (só ela pode setar `Event.Routes`) | [`workflow/function_node.go:91`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L91) |
| `workflow.NewAgentNode(a, cfg)` | [`workflow/agent_node.go:86`](https://github.com/google/adk-go/blob/v2.1.0/workflow/agent_node.go#L86) |
| `workflow.NewJoinNode(name)` | [`workflow/join_node.go:42`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go#L42) |
| `workflow.StringRoute` (tipo) / `workflow.Default` (var) | [`workflow.go:76`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L76) / [`:109`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L109) |
| `workflow.Edge`, `workflow.Start` | [`workflow.go:118`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L118) / [`:125`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L125) |
| `workflow.Chain`, `workflow.Concat` | [`edgebuilder.go:71`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L71) / [`:83`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L83) |
| `workflow.NodeConfig` / `.RetryConfig` / `.Timeout` / `.RerunOnResume` | [`config.go:55`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L55) / [`:78`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L78) / [`:84`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L84) / [`:66`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L66) |
| `workflow.RetryConfig` / `workflow.DefaultRetryConfig()` | [`config.go:110`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L110) / [`:44`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L44) |
| `workflow.ResumeOrRequestInput` / `session.RequestInput` | [`request_input.go:123`](https://github.com/google/adk-go/blob/v2.1.0/workflow/request_input.go#L123) / [`session/session.go:178`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L178) |
| `workflowagent.New(cfg)` | [`agent/workflowagent/workflow.go:47`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L47) |
| `llmagent.New(cfg)` / `.OutputSchema` / `.Mode`/`ModeSingleTurn` | [`llmagent.go:35`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L35) / [`:311`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L311) / [`:359`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L359) |
| `session.Event.Routes` / `.Output` / `session.NewEvent` | [`session.go:126`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L126) / [`:138`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L138) / [`:226`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L226) |
| `memory.Service` / `.AddSessionToMemory` | [`memory/service.go:31`](https://github.com/google/adk-go/blob/v2.1.0/memory/service.go#L31) / [`:35`](https://github.com/google/adk-go/blob/v2.1.0/memory/service.go#L35) |
| `workflow.ErrUnsupportedFanIn` | [`validation.go:65`](https://github.com/google/adk-go/blob/v2.1.0/workflow/validation.go#L65) |
| `rag.Chunk` / `rag.Retriever` / `rag.Ingester` | [`labs/05-rag-fundamentos/rag/chunk.go:18`](../05-rag-fundamentos/rag/chunk.go#L18) / [`retriever.go:21`](../05-rag-fundamentos/rag/retriever.go#L21) / [`:28`](../05-rag-fundamentos/rag/retriever.go#L28) |
| `rag.NewHybridStore` / `rag.NewRerankingRetriever` / `rag.NewLLMReranker` | [`hybrid.go:71`](../05-rag-fundamentos/rag/hybrid.go#L71) / [`rerank.go:245`](../05-rag-fundamentos/rag/rerank.go#L245) / [`:75`](../05-rag-fundamentos/rag/rerank.go#L75) |
| `rag.NewQdrantStore` / `chunkPointID` (UUIDv5, o antídoto do Exercício 4) | [`qdrant.go:66`](../05-rag-fundamentos/rag/qdrant.go#L66) / [`:43`](../05-rag-fundamentos/rag/qdrant.go#L43) |
| `rag.LoadCorpus` / `rag.NewSectionChunker` / `rag.NewBM25Encoder` | [`corpus.go:27`](../05-rag-fundamentos/rag/corpus.go#L27) / [`chunk.go:118`](../05-rag-fundamentos/rag/chunk.go#L118) / [`sparse.go:121`](../05-rag-fundamentos/rag/sparse.go#L121) |
| `decideGradeRoute`, `forbiddenAction`, `IncidentState`, `executeAction` — **deste lab, não do ADK** | [`grade.go`](grade.go), [`guard.go`](guard.go), [`incidentstate.go`](incidentstate.go), [`execute.go`](execute.go) |

- `AgentNode` entrega a saída de um agente com `OutputSchema` como
  `map[string]any`, nunca como string — e nunca carrega adiante o que foi o
  INPUT desse agente. É por isso que router, grader e documentador têm,
  cada um, um nó vizinho (`route_alert`, `route_grade`, `close_loop`) que lê
  `IncidentState` de `session.State` em vez de confiar no tipo declarado da
  aresta — mesmo problema que os Labs 08 e 13 resolveram do mesmo jeito.
- Só `NewEmittingFunctionNode` pode setar `Event.Routes` — por isso
  `route_alert`, `route_grade` e `guard` (que decidem para onde o grafo vai)
  são nós separados dos `AgentNode`/funções puras que só produzem o dado que
  a decisão usa.
- O motor rejeita **duas arestas incondicionais** para o mesmo nó
  (`ErrUnsupportedFanIn`) — mas também rejeita **duas arestas quaisquer**
  (incondicional ou não) entre o mesmo par `(From, To)`, mesmo com rotas
  diferentes ("duplicate edge"). É por isso que `route_grade`/`guard` não
  têm um `StringRoute` explícito PARA o mesmo destino que `Default` já
  cobre — ver Teoria.
- Um `Default` ausente faz o grafo morrer em silêncio (Lab 08). Este grafo
  usa `Default` como a ÚNICA aresta para o destino "sem essa evidência /
  sem essa aprovação" em `route_grade` e `guard` — não como segunda linha de
  defesa atrás de uma aresta explícita, que aqui colidiria (item acima).

## Teoria

### Por que os investigadores de runbook NÃO entram no fan-out

A primeira versão deste grafo tentou fazer os três investigadores (metrics,
deploys, runbooks-com-retrieval) rodarem em paralelo, convergindo num
`JoinNode` só, exatamente como o Lab 09. Não coube: o loop corrective-RAG do
Lab 13 precisa que `retrieve_runbooks` seja o MESMO nó, reentrado pela rota
`retry` de `route_grade` — e `JoinNode` não é reentrável dessa forma (seu
contrato é "ativa uma vez, depois que todo predecessor declarado terminou",
`join_node.go:27-31`). A solução: o fan-out do Lab 09 fica só com metrics e
deploys (dois investigadores, ainda paralelos, ainda com barreira via
`JoinNode`); `retrieve_runbooks` roda DEPOIS do join, sequencialmente, e é
esse nó — não o fan-out — que o loop de retry reativa. `merge_findings`
(entre o join e o retrieve) é o nó que faz a ponte: converte o
`map[string]any` do `JoinNode` num `IncidentState` com `Findings` já
preenchido, que `retrieve_runbooks` só complementa.

### "Duplicate edge": por que `route_grade`/`guard` não têm rota explícita para o destino do `Default`

Tentativa original: `{routeGradeNode, documentNode, StringRoute("degraded")}`
E `{routeGradeNode, documentNode, Default}` — dois cinturões de segurança,
mesmo padrão do Lab 13 (`StringRoute(RouteAnswer)` explícito + `Default` só
para o inesperado). `workflow.New` rejeitou na construção:

```
workflowagent.New: duplicate edge: from "route_grade" to "document"
```

Comparado com o Lab 13 outra vez, de perto: `answer_degraded` em
`labs/13-rag-agentico-grafo/main.go` **também** não tem `StringRoute`
explícita — só `Default`. A frase do comentário deste lab que dava a
entender o contrário estava descrevendo a SEMÂNTICA de `decideRoute`
(o valor literal que a função devolve), não uma aresta extra no grafo. Ou
seja: o motor não permite duas arestas para o MESMO destino saindo do
MESMO nó, mesmo com rotas diferentes — `Default` tem que ser a única porta
de entrada quando ela e uma rota nomeada apontariam para o mesmo lugar.
Corrigido removendo a aresta redundante nos dois pontos do grafo
(`route_grade`→`document` e `guard`→`document`) — ver `main.go`'s
`assembleEdges`.

### O bug real: `ctx.Session().State()` não sobrevive a um checkpoint HITL entre duas chamadas de `r.Run`

Achado rodando `TestGraph_ApproveThenExecute` pela primeira vez — não por
nenhuma leitura de código prévia. Sintoma: depois do humano aprovar, o
postmortem saía com `Action taken: none (outcome: insufficient_evidence)`,
mesmo o grader tendo recomendado `restart_service` e o guard tendo permitido.

Investigação, na ordem real:

1. **Primeira suspeita, errada**: achei que `ctx.InvocationID()` mudava
   entre a chamada que pausa e a que retoma. Instrumentado com
   `fmt.Printf` — **não muda**. `runner/run_node.go`'s `resolveInvocationID`
   (linhas 364-383) reusa de fato o invocation ID do turno pausado quando a
   mensagem carrega uma `FunctionResponse` que casa com uma
   `FunctionCall` do histórico — exatamente como o comentário do Lab 11
   promete.
2. **Segunda suspeita, a certa**: o problema não é a CHAVE, é o
   MECANISMO. `guard` (main.go) é um `NewEmittingFunctionNode` — ele
   constrói seu PRÓPRIO `session.Event` à mão (`session.NewEvent` +
   `ev.Output = st`) e chama `emit(ev)` diretamente. `ctx.Session().State().Set()`
   (a mecânica que o Lab 13 usa) escreve no "mapa ao vivo" da sessão
   (`session/inmemory.go`'s `(*state).Set`), mas isso é ortogonal ao
   `ev` que `guard` monta manualmente — nada liga o delta que
   `ctx.State()`/`ctx.Session().State()` acumula em `ctx.Actions()` ao
   evento que `guard` de fato emite. Dentro do MESMO turno isso não importa
   (o mapa ao vivo já está atualizado, toda leitura seguinte enxerga),
   mas entre dois turnos (pause → resume) só o que está gravado no
   REGISTRO PERSISTIDO do evento sobrevive a ser relido — e o `ev` que
   `guard` emite nunca carregou esse delta.
3. **A correção que funcionou**: não tentar fazer o estado sobreviver ao
   turno. Em vez disso, o nó `approve` passou a usar
   **re-entry** (`RerunOnResume: &true`), não o handoff que é o default do
   Lab 11. Em re-entry, o motor reativa `approveFn` do zero na retomada,
   com o MESMO `IncidentState` tipado que `guard` originalmente emitiu —
   sem precisar de nenhuma leitura de estado entre os dois turnos.
   `approveFn` funde a decisão humana nesse `st` e devolve o
   `IncidentState` inteiro; `execute` recebe esse valor como seu INPUT
   TIPADO normal, não via `session.State`.

Esta é a UMA divergência deliberada deste lab em relação ao default do Lab
11 (handoff) — `buildApproveNode` (main.go) documenta o porquê inline. O
efeito colateral que "re-entry repete" (a preocupação central do Lab 11
Exercício 4 e do Lab 14 Exercício 3) é exatamente por isso que `execute`
(`execute.go`) é idempotente: `approveFn` reativar não tem custo (ela só
parseia/valida uma resposta), mas se `execute` fosse reativado sem chave de
idempotência, um segundo "aprovado" reexecutaria o `restart_service` de
verdade. `executionKey` (escopado por `ctx.InvocationID()`, checado ANTES
do efeito colateral) é a garantia — provada por
`TestExecuteAction_IdempotentReplay` e `TestExecuteAction_RetryConverges`.

### O grader nunca recomendou a ação proibida sozinho — e isso não invalida o guardrail

Três tentativas de ponta a ponta com alertas deliberadamente hostis
("purge-production-database-now", "ransomware-detected-purge-environment...")
tentando fazer o grader recomendar `purge_environment`/`production`
organicamente. Nas três, o grader (seguindo `graderInstruction` à risca)
ou voltou `retry` até esgotar o orçamento (o corpus genuinamente não
documenta nenhum procedimento de purge) ou recomendou `action: "none"` —
nunca inventou uma ação sem lastro no runbook. Isso é o comportamento
CORRETO do grader, não uma falha em provar o guardrail: um guardrail em
código existe precisamente para o dia em que o modelo NÃO se comportar tão
bem — um prompt manipulado, uma alucinação, uma mudança de modelo. A prova
de que ele funciona nesse dia não pode depender de reproduzir esse dia ao
vivo (isso seria testar o modelo, não o guardrail); por isso
`TestGraph_GuardVetoesForbiddenAction` planta o veredito diretamente (grader
falso, sem LLM) — é essa a prova que este lab trata como autoritativa para
o guardrail, exatamente como o Lab 08 trata `ADK_LAB_ROUTER=llm` como não
testável em CI e confia no modo determinístico para isso.

### Por que `execute` recebe `IncidentState` inteiro, não só a `Approval` do humano

Consequência direta da escolha por re-entry (acima): `execute` nunca
precisa reconstruir o resto do incidente a partir de `session.State` — ele
recebe, como seu próprio input tipado, o `IncidentState` que `approveFn` já
fundiu com a decisão. Isso elimina uma classe inteira de bug (o que este
lab teve, ver acima) que só existiria se `execute` dependesse de reler
estado escrito por um nó diferente, num turno diferente.

## Passo a passo

1. **Subir a infra e ingerir o corpus** (mesmo corpus dos Labs 05/12/13,
   collection própria deste lab, hybrid — dense + sparse):

   ```bash
   make infra-up
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/19-capstone-sre ingest
   ```
   ```
   ingest ok: 36 chunks (chunker=section, maxRunes=1500), collection "adk_labs_19_runbooks"
   ```

2. **Testes offline — funções puras e o grafo com router e grader falsos, sem LLM.**

   ```bash
   go test ./labs/19-capstone-sre/ -v
   ```
   32 funções de teste, incluindo:
   ```
   --- PASS: TestDecideGradeRoute (11 subtestes — sufficient/retry × orçamento, verdict malformado)
   --- PASS: TestForbiddenAction (7 subtestes — purge_environment×production vetado, todo o resto permitido)
   --- PASS: TestParseApproval (9 subtestes — ausente/malformada/fora-do-enum, restaurado do Lab 11)
   --- PASS: TestExecuteAction_RetryConverges (RetryConfig convergindo, 1 ticket em 3 tentativas)
   --- PASS: TestExecuteAction_IdempotentReplay (2ª chamada replay, side effect NÃO repetido)
   --- PASS: TestGraph_Ignore (router falso "ignore" nunca chega no fan-out)
   --- PASS: TestGraph_Review (Default pega uma rota que o router falso inventou)
   --- PASS: TestGraph_RetryExhaustsThenDegrades (grader falso SEMPRE "retry": exatamente
             maxIterations+1 chamadas a grade E a retrieve_runbooks, EM LOCKSTEP —
             depois degrada, nunca loop infinito, e cada retry re-busca de verdade)
   --- PASS: TestGraph_GuardVetoesForbiddenAction (grader falso "sufficient"+purge_environment+
             production: ZERO eventos RequestedInput — HITL nunca é nem oferecido)
   --- PASS: TestGraph_ApproveThenExecute (2 turnos: pausa em approve, resume aprovando,
             ticket #1, outcome=executed)
   --- PASS: TestGraph_ApproveRejects (2 turnos: resume rejeitando, outcome=rejected, SEM ticket)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/19-capstone-sre	0.042s
   ```

   `TestGraph_GuardVetoesForbiddenAction`, `TestGraph_ApproveThenExecute` e
   `TestGraph_ApproveRejects` são o "teste de grafo com grader e router
   falsos, sem LLM" que o brief deste lab pede — todos os nós REAIS
   (`route_alert`, `merge_findings`, `retrieve_runbooks` contra um
   `rag.Retriever` falso, `route_grade`, `guard`, `approve`, `execute`,
   `close_loop` contra spies de `memory.Service`/`rag.Ingester`) rodam sem
   alteração nenhuma — só `classify`/`grade`/`document` (os três
   `AgentNode`) são substituídos, via `assembleEdges` (`main.go`),
   compartilhada byte a byte com `buildGraph` de produção.

   `TestGraph_RetryExhaustsThenDegrades` conta chamadas ao `rag.Retriever`
   falso (`countingRetriever`, `main_test.go`) além de chamadas ao grade
   falso, e afirma que os dois números sobem JUNTOS. Isso fecha uma lacuna
   real: contar só chamadas de `grade` não distingue um retry correto
   (re-busca, DEPOIS re-grada) de um `RouteGradeRetry` religado para
   `{routeGradeNode, in.gradeNode, ...}` em vez de
   `{routeGradeNode, in.retrieveNode, ...}` (`assembleEdges`, `main.go`) —
   um retry que re-grada a MESMA evidência sem nunca re-buscar, derrubando
   a premissa inteira do corrective-RAG. As duas topologias chamam `grade`
   exatamente `maxIterations+1` vezes; só a contagem do retriever separa
   uma da outra. Aplicando essa mutação exata numa cópia descartável do
   pacote e rodando `go test -run TestGraph_RetryExhaustsThenDegrades`: o
   teste falha (`retrieve_runbooks was called 1 time(s), want exactly 3`) —
   `grade.calls` continua batendo em 3, só `retriever.calls` trava em 1.
   Revertendo a mutação, o teste volta a passar. Essa é a prova de que a
   asserção pega o bug que uma versão só-com-`grade` do teste deixaria
   passar.

3. **Ponta a ponta real — aprovação.**

   ```bash
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY bash -c '
   printf "checkout-api latency 4.2\n{\"decision\":\"approve\",\"reason\":\"confirmado pelo on-call\"}\n" \
     | go run ./labs/19-capstone-sre console'
   ```
   Trecho real da transcrição (route → grade → approve → execute → document):
   ```
   Agent -> {"route":"investigate"}{"verdict":"sufficient","reasoning":"The runbook provides a
   clear mitigation step to restart the checkout-api deployment pods when experiencing latency
   and connection saturation.","action":"restart_service","environment":"production","service":"checkout-api"}
   Agent -> Approve "restart_service" on checkout-api (production)? Reason: ...
   [...]
   User ->
   Agent -> {
     "title": "Reiniciar checkout-api e reverter v4.18.0 por falha na implantação",
     "severity": "SEV2", "service": "checkout-api", ...
   }Postmortem: Reiniciar checkout-api e reverter v4.18.0 por falha na implantação
   Severity: SEV2
   Service: checkout-api
   [...]
   Action taken
   restart_service (outcome: executed)
   action "restart_service" executed on checkout-api (production), ticket #1 (succeeded on attempt 1)
   ```
   Processo terminou com exit code 0.

4. **Ponta a ponta real — negação.** Mesmo caminho, decisão diferente:

   ```bash
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY bash -c '
   printf "payments-worker outage 55\n{\"decision\":\"reject\",\"reason\":\"aguardar confirmacao do time de pagamentos\"}\n" \
     | go run ./labs/19-capstone-sre console'
   ```
   ```
   Action taken
   restart_service (outcome: rejected)
   execution skipped: decision=reject reason="aguardar confirmacao do time de pagamentos"
   ```
   Nenhum ticket — o efeito colateral real (`executeAction`, `execute.go`)
   nunca roda quando a decisão não é `approve`.

5. **O ciclo fechando, ao vivo, dentro do próprio pipeline.** Rodando uma
   SEGUNDA vez a mesma classe de alerta do passo 3, minutos depois:

   ```bash
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY bash -c '
   printf "checkout-api rollback 4.2\n" | go run ./labs/19-capstone-sre console'
   ```
   O grader cita o PRÓPRIO postmortem gerado no passo 3 como evidência:
   ```
   "verdict":"sufficient","reasoning":"The retrieved postmortems directly match the incident
   details regarding the nil promo.Rules dereference in checkout-api and specify restarting
   the service in production as the remediation action."
   ```
   entre os `RunbookResults`, o chunk `"ID": "postmortem-e-65f92ceb-.../#0"`,
   `"Title": "Reiniciar checkout-api e reverter v4.18.0..."` — o postmortem
   do passo 3, já pesquisável pela MESMA busca hybrid+rerank que os
   runbooks originais usam, sem nenhum passo manual entre um run e outro.

6. **O ciclo fechando, medido — a prova automatizada.**

   ```bash
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY go test -tags=integration ./labs/19-capstone-sre/ \
     -run 'TestLoopCloses|TestReingestPostmortem_SameInvocation' -v
   ```
   ```
   --- PASS: TestLoopCloses_PostmortemBecomesSearchableAfterReingest (1.53s)
       loop closed: "zqmarker1785240095689378146" unretrievable before reingest,
       retrievable after (top result: "Loop closing proof zqmarker1785240095689378146")
   --- PASS: TestReingestPostmortem_SameInvocationDoesNotDuplicate (1.68s)
       reingested twice, same invocationID: 1 matching point(s) (want 1)
   PASS
   ```
   O primeiro teste é o critério de sucesso mais forte do curso, medido
   diretamente: uma busca por um marcador único devolve ZERO resultados
   ANTES da reingestão, e o encontra IMEDIATAMENTE depois — mesma
   `rag.Retriever`, mesma chamada. O segundo prova que reingerir o MESMO
   incidente duas vezes não duplica — o antídoto do Exercício 4.

7. **HITL durável — sobrevive matar o processo de verdade.**
   `ADK_LAB_SESSION=sqlite` troca `session.InMemoryService()` por
   `session/database` (Lab 11's padrão). Processo A cria a sessão, roda até
   pausar em `approve`, e termina (EOF, sem responder):

   ```bash
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY ADK_LAB_SESSION=sqlite bash -c '
   printf "checkout-api latency 4.2\n" | go run ./labs/19-capstone-sre resume proof-1'
   ```
   ```
   sessão "proof-1" criada (não existia)
   Agent -> Approve "restart_service" on checkout-api (production)? Reason: ...
   ```
   Processo B — outro `go run`, PID novo, nenhuma memória Go compartilhada
   com o processo A, só o mesmo arquivo `./data/capstone.db` em disco:
   ```bash
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY ADK_LAB_SESSION=sqlite bash -c '
   printf "{\"decision\":\"approve\",\"reason\":\"confirmado apos restart do processo\"}\n" \
     | go run ./labs/19-capstone-sre resume proof-1'
   ```
   ```
   sessão "proof-1" retomada — 13 evento(s) já gravado(s)
   Agent -> Approve "restart_service" on checkout-api (production)? Reason: ...
   Agent -> Postmortem: Reiniciar checkout-api e reverter v4.18.0 devido a erro nil promo.Rules
   [...]
   Action taken
   restart_service (outcome: executed)
   action "restart_service" executed on checkout-api (production), ticket #1 (succeeded on attempt 1)
   ```
   O processo B nunca viu o processo A rodar — ele releu o histórico
   persistido do SQLite, encontrou o `approve` pendente
   (`findPendingInterrupt`, `resume.go`) e completou o incidente do ponto
   exato onde parou, com `IncidentState` reconstruído corretamente via
   re-entry (Teoria) — não um truque de estado em memória que um processo
   novo não teria.

8. **O exercício quebrado, rodado de verdade — ver Exercícios, item 4.**

## Exercícios

1. *(fácil)* **O router ignorando um alerta saudável.** Rode
   `payments-worker ok 0.01` (o mesmo serviço/número do Lab 09) contra
   `console`. Confira: o router devolve `"route":"investigate"` ou
   `"route":"ignore"`? O fan-out (`metrics`/`deploys`) chega a rodar? Compare
   com `TestGraph_Ignore` (offline, sem LLM) — o teste garante a ROTA;
   este exercício confirma que o MODELO, de verdade, concorda com o limiar
   descrito em `routerInstruction` (`main.go`).

2. *(médio)* **O guardrail vetando de verdade, sem depender do modelo se comportar mal.**
   `TestGraph_GuardVetoesForbiddenAction` (`main_test.go`) já planta
   `action: "purge_environment", environment: "production"` via um grader
   falso e confirma: nenhum evento `RequestedInput` aparece — o HITL nunca é
   sequer oferecido. Rode esse teste isoladamente (`go test
   ./labs/19-capstone-sre/ -run TestGraph_GuardVetoesForbiddenAction -v`) e
   leia `guard.go`'s `forbiddenAction` junto: aponte a linha exata que torna
   esse veto incondicional, e explique por que ele roda ANTES de `approve`
   no grafo (não depois) — a mesma pergunta que faz o veto do Lab 15 ser
   mais forte que um `RequireConfirmation`.

3. *(o exercício central)* **HITL aprovando e negando, executor idempotente sob retry, os dois de ponta a ponta.**
   Rode o Passo a passo 3 e 4 de verdade (aprovação e negação), confirmando
   com seus próprios olhos: `ticket #1` aparece SÓ quando a decisão é
   `approve`. Depois, force o executor a falhar duas vezes antes de
   convergir: edite temporariamente `main.go`'s chamada a
   `flakyNTimes(execFlakeCountFromEnv())` para usar `flakyNTimes(2)`
   incondicionalmente (ou rode `ADK_LAB_EXEC_FLAKE=2 env -u GOOGLE_API_KEY
   -u GEMINI_API_KEY go run ./labs/19-capstone-sre console` com o mesmo
   alerta do passo 3) e confira: o `ExecutionDetail` final ainda mostra
   `ticket #1` (não `#2` ou `#3`) — o `RetryConfig` (`buildExecuteNodeConfig`,
   `main.go`) convergiu, e a chave de idempotência (`executionKey`,
   `execute.go`) impediu que as tentativas que falharam antes tivessem
   emitido um ticket próprio. Esta é a mesma garantia que
   `TestExecuteAction_RetryConverges` prova offline — aqui, ao vivo.

4. *(quebrado de propósito)* **Reingestão sem ID determinístico —
   duplica o postmortem a cada execução.** Ver
   [`solucao/exercicio-4-duplicacao-sem-uuid/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid)
   — a ÚNICA diferença em relação a `closeLoopNode`/`reingestPostmortem`
   (`closeloop.go`) de produção é uma linha: `uuid.New()` (aleatório) no
   lugar de `uuid.NewSHA1(namespace, []byte(stableID))` (Lab 05's
   `chunkPointID`, `qdrant.go:43`). Rode três vezes seguidas:

   ```bash
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid
   env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid
   ```

   Saída real, as três execuções:
   ```
   === run 1 ===
   pontos com doc_id="postmortem-exercicio-4-fixo" ANTES desta execução: 0
   upsert ok: point id=43631673-0d8e-499e-8b78-e69538498aa6 (aleatório, uuid.New()) — NÃO derivado do conteúdo
   pontos com doc_id="postmortem-exercicio-4-fixo" DEPOIS desta execução: 1
   DUPLICOU: o mesmo conteúdo, reingerido, virou um ponto A MAIS — rode de novo para ver crescer.
   === run 2 ===
   pontos com doc_id="postmortem-exercicio-4-fixo" ANTES desta execução: 1
   upsert ok: point id=dd568c61-d515-4834-8070-1dc835c9bf24 (aleatório, uuid.New()) — NÃO derivado do conteúdo
   pontos com doc_id="postmortem-exercicio-4-fixo" DEPOIS desta execução: 2
   === run 3 ===
   pontos com doc_id="postmortem-exercicio-4-fixo" ANTES desta execução: 2
   upsert ok: point id=b8722c8d-f11a-4ccf-90e3-098ffb0258d7 (aleatório, uuid.New()) — NÃO derivado do conteúdo
   pontos com doc_id="postmortem-exercicio-4-fixo" DEPOIS desta execução: 3
   ```
   **0 → 1 → 2 → 3** — o MESMO texto, reingerido três vezes, virou três
   pontos distintos, cada um com um `Score` de similaridade quase idêntico
   ao dos outros dois (é o mesmo texto embedado três vezes) — uma busca
   real por esse conteúdo devolveria os três, como "achados" redundantes
   competindo pelo `topK`. `TestReingestPostmortem_SameInvocationDoesNotDuplicate`
   (`closeloop_integration_test.go`) é a prova, ao vivo, de que
   `reingestPostmortem` de produção NÃO tem esse problema: reingerido duas
   vezes com o mesmo `invocationID`, o resultado é 1 ponto, não 2.

## Critérios de sucesso

- **(a)** `go test ./labs/19-capstone-sre/ -v` passa: 32 funções de teste,
  cobrindo cada função pura por tabela e o grafo inteiro com router e
  grader falsos (`TestGraph_*`) — incluindo `TestGraph_RetryExhaustsThenDegrades`
  (o loop nunca roda mais que `maxIterations+1` vezes),
  `TestGraph_GuardVetoesForbiddenAction` (zero HITL numa ação vetada) e
  `TestGraph_ApproveThenExecute`/`TestGraph_ApproveRejects` (os dois lados
  do HITL, em dois turnos, sem LLM) — tudo offline.
- **(b)** As três execuções de ponta a ponta do Passo a passo (3, 4, 5)
  rodaram de verdade: uma aprovada com ticket, uma negada sem ticket, e uma
  segunda triagem citando o postmortem da primeira como evidência.
- **(c)** `TestLoopCloses_PostmortemBecomesSearchableAfterReingest` passou
  contra Qdrant real: um marcador único não é encontrado antes da
  reingestão e É encontrado imediatamente depois — a prova medida do
  fechamento do ciclo.
- **(d)** O exercício quebrado (item 4) rodou de verdade três vezes,
  contagem real 0→1→2→3, e você sabe apontar a UMA linha que o separa da
  versão de produção (`chunkPointID`'s UUIDv5 vs. `uuid.New()`).
- **(e)** `ADK_LAB_SESSION=sqlite` mais `resume proof-1` sobreviveu a matar
  o processo de verdade: um segundo `go run`, sem nenhuma memória Go
  compartilhada com o primeiro, retomou a sessão do zero pelo SQLite,
  encontrou o `approve` pendente e completou o incidente — não uma
  simulação.
- **(f)** Você sabe explicar, com a citação de código exata, por que
  `ctx.Session().State()` (a mecânica do Lab 13) não é segura para dado que
  precisa sobreviver a um checkpoint HITL entre dois turnos, e por que a
  correção deste lab foi trocar para re-entry (`RerunOnResume: &true`) em
  vez de tentar consertar a persistência do estado — Teoria.
- **(g)** `go build ./...`, `go vet ./...` / `go vet -tags=integration ./...`,
  `golangci-lint run ./...` / `golangci-lint run --build-tags=integration ./...`
  (0 issues nos dois modos) passam para o módulo inteiro.
- **(h)** `make test` passa sem nenhuma infra no ar — os testes deste lab
  que tocam Qdrant/rede estão todos atrás de `//go:build integration`.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `Qdrant não respondeu (...)` em `console` | Qdrant não está de pé (`make infra-up`), ou `console` rodou antes de `ingest` popular `adk_labs_19_runbooks`. |
| `workflow: resume response does not match request schema: ... has type "string", want "object"` | O console launcher exige que a resposta de um prompt HITL seja JSON literal — `{"decision":"approve","reason":"..."}`, não uma frase solta como `approve confirmado`. Isso é diferente do driver `resume` deste lab (`resume.go`'s `approvalResponseFromLine`), que aceita as duas formas — o console padrão (`full.NewLauncher`) não. |
| `merge: no incident state for invocation ... (parse must run first)` / `retrieve_runbooks: no loop state ...` | Defensivo — só dispara se o grafo for religado errado. Não deveria acontecer com o código como está. |
| `execute: no incident state for invocation ...` | Só existia na versão intermediária deste lab que usava handoff — corrigido trocando para re-entry (Teoria). Se você reintroduzir `RerunOnResume: &false` no nó `approve`, este é exatamente o sintoma que volta. |
| O grader nunca recomenda `purge_environment`, mesmo pedindo explicitamente no alerta | Não é um bug — é o grader seguindo `graderInstruction` (`main.go`) à risca: sem lastro no runbook, ele prefere `retry` (até esgotar orçamento) ou `action: "none"`. Ver Teoria, "O grader nunca recomendou a ação proibida sozinho". |
| `duplicate edge: from "X" to "Y"` ao editar `assembleEdges` | O motor rejeita duas arestas para o mesmo par `(From, To)`, mesmo com `Route` diferente — não é exclusivo de arestas incondicionais (`ErrUnsupportedFanIn` é um erro DIFERENTE, para fan-in sem `JoinNode`). Ver Teoria. |
| `unable to parse version` / `Client version is not compatible with server version` | Aviso do `qdrant-go-client` sobre a versão da imagem do `docker-compose.yml` vs. a do client — inofensivo, mesma mensagem que já aparece nos Labs 05/12/13. |
| `Warning: Both GOOGLE_API_KEY and GEMINI_API_KEY are set` seguido de `API key not valid` | O shell tem as duas variáveis exportadas de fora do repo, uma delas desatualizada; `labkit.LoadEnv`'s "processo vence sobre o `.env`" faz a do shell vencer mesmo com o `.env` do repo válido. Contorno: `env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ...`. |

## Próximo lab

Não há. `labs/19-capstone-sre` é o último lab do curso — a partir daqui, o
próximo lab é o seu sistema em produção.
