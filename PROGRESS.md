# Progresso

> Mantido pelo Claude Code a cada sessão. Ver `CLAUDE.md`.

## Estado atual

- **Curso completo.** Os 20 labs (00–19) estão implementados, revisados e
  validados de ponta a ponta — build, vet, lint, testes (unitários e de
  integração com infra real), `mkdocs build --strict` e a suíte de
  integração completa contra Qdrant/pgvector/Gemini reais. Ver Task 7 (course
  wrap-up) abaixo para a validação final e o relatório completo em
  `.superpowers/sdd/m67-task-7-report.md`.
- **Último lab concluído:** 19 — Capstone SRE (fecha o curso; ver Task 7 do
  Módulo 6/7 e esta entrada).
- **Site publicado:** <https://fmnapoli.github.io/adk-go-labs/> (MkDocs
  Material, `docs/labs/*` symlinks para `labs/*`, deploy via
  `.github/workflows/docs.yml` para `gh-pages`).
- **ADK:** `google.golang.org/adk/v2 v2.1.0` (referência em `reference/adk-go` @ `v2.1.0`)

## Labs

| Lab | Estado | Exercícios | Concluído em |
|---|---|---|---|
| 00 — Setup e quickstart | implementado, não cursado — run real passou os 4 critérios de sucesso do lab; achado de alucinação virou conteúdo do README (ver Decisões) | 0/4 | — |
| 01 — Tools | implementado, não cursado — run real contra a API confirmou tool call | 0/4 | — |
| 02 — Instructions e structured output | implementado, não cursado — run real (2 turnos) confirmou JSON válido | 0/4 | — |
| 03 — Sessions e estado | implementado, não cursado — testes unitários passam; validação de módulo (Task 6) cobriu build/vet/lint, não um run interativo contra a API | 0/4 | — |
| 04 — Memória de longo prazo | implementado, não cursado — testes unitários passam; validação de módulo (Task 6) cobriu build/vet/lint, não um run interativo contra a API | 0/4 | — |
| 05 — RAG fundamentos (Qdrant) | implementado, não cursado — suíte de integração (`-tags=integration`) passou 8/8 subtestes do `RetrieverContract` contra Qdrant real e contra pgvector real (Task 6) | 0/4 | — |
| 06 — Workflow agents clássicos | implementado, não cursado — testes unitários passam; validação de módulo (Task 7) cobriu build/vet/lint, não um run interativo contra a API | 0/4 | — |
| 07 — Graph workflow básico | implementado, não cursado — não usa LLM; testes unitários passam (Task 7) | 0/4 | — |
| 08 — Routing | implementado, não cursado — testes unitários passam; validação de módulo (Task 7) cobriu build/vet/lint, não um run interativo contra a API (modo LLM) | 0/4 | — |
| 09 — Fan-out/fan-in | implementado, não cursado — testes unitários passam, incluindo `TestFanOut_MaxConcurrencyTiming` (Task 7) | 0/4 | — |
| 10 — Dynamic nodes | implementado, não cursado — não usa LLM; testes unitários passam (Task 7) | 0/4 | — |
| 11 — Human-in-the-loop | implementado, não cursado — não usa LLM; testes unitários passam, incluindo a prova automatizada de persistência entre duas instâncias de `session/database` (Task 7) | 0/4 | — |
| 12 — Hybrid search, reranking e avaliação | implementado, não cursado — `go test ./labs/05-rag-fundamentos/rag/ -v` e `go test ./labs/12-rag-hibrido-avaliacao/ -v` passam sem rede/infra; suíte de integração (`-tags=integration`, `TestEval_Configurations`) rodou de verdade contra Qdrant real e mediu hit@3=hit@5=1.000 nas três configurações (efeito teto no corpus de 36 chunks) com MRR 0.796 (denso) → 0.898 (híbrido) → 1.000 (híbrido+rerank); a mesma tool `search_runbooks` do Lab 05 respondeu certo sob os três valores de `ADK_LAB_RETRIEVER` via console real (Task 4) | 0/4 | — |
| 13 — RAG agêntico como grafo | implementado, não cursado — `go test ./labs/13-rag-agentico-grafo/ -v` passa sem rede/infra (`TestDecideRoute`, `TestParseGradeOutput`, `TestRenderDegraded`, `TestGraph_RoutesEachGradeCorrectly`); as três perguntas de ponta a ponta rodaram contra Qdrant + Gemini reais (acerto de primeira, retry que converge, e esgotamento de orçamento terminando em `answer_degraded` sem loop); o exercício quebrado (item 4) foi rodado sob `timeout 60s` e fez 19 chamadas reais de grade em 60s sem nada interno parar o loop (Task 4) | 0/4 | — |
| 14 — Resiliência e reflexão | implementado, não cursado — `go test ./labs/14-resiliencia-reflexao/ -v` passa sem rede/infra; os quatro modos offline (`none`/`default`/`tuned`/`timeout`) e o modo `reflect` (LLM real) rodaram de ponta a ponta; o exercício quebrado (`ShouldRetry` sempre `true`) rodou de verdade — 5 tentativas, 3s de parede, zero chance de sucesso (Task 7 — este fechamento) | 0/4 | — |
| 15 — Guardrails | implementado, não cursado — `go test ./labs/15-guardrails/ -v` passa sem rede/infra (23 subtestes de `TestDetectPII`, ordenação de callback offline); os dois guardrails obrigatórios (PII antes do modelo, tool destrutiva vetada) rodaram ao vivo nos dois modos (`callback`/`plugin`); o exercício quebrado (guardrail só em `Instruction`) rodou de verdade — a regra de CPF segurou contra 6 tentativas de jailbreak, mas um vazamento de e-mail/telefone (fora do escopo da frase) passou direto (Task 7 — este fechamento) | 0/4 | — |
| 16 — Modos de agente e multi-agente | implementado, não cursado — `go test ./labs/16-modos-multiagente/ -v` passa sem rede/infra; os três fluxos do console (delegação, tool `ModeTask`, tool `ModeSingleTurn`) e o script `contraste` (delegação × chamada, 3 cenários) rodaram contra o modelo real; o exercício quebrado (transferir para um `ModeSingleTurn`) rodou de verdade três vezes — `AGENT_ERROR: failed to find agent: report_formatter`, idêntico nas três (Task 7 — este fechamento) | 0/4 | — |
| 17 — MCP | implementado, não cursado — `go test ./labs/17-mcp/... -v` passa sem rede/infra, incluindo o round-trip por subprocesso real (`TestMCPToolSet_Subprocess`, reexecuta o próprio binário de teste); o agente chamou as três tools do `sre_fleet_server` contra o modelo real, via subprocesso MCP real; o exercício quebrado rodou nos dois modos (`badschema` → `400 INVALID_ARGUMENT` real da API Gemini; `crash` → processo morre e o reconnect automático falha de novo, determinístico) (Task 7 — este fechamento) | 0/4 | — |
| 18 — Telemetria | implementado, não cursado — `go test ./labs/18-telemetria/ -v -race -count=3 -shuffle=on` passa sem rede/infra/LLM; o grafo rodou sem coletor e com Jaeger via OTLP real (1 trace / 7 spans confirmado via `curl` na API do Jaeger); `WithMaxConcurrency(1)` vs `(3)` bateu com os números do Lab 09 medidos no relógio de parede; o exercício quebrado (sem `Shutdown`) rodou 5x — terminal sempre perfeito, Jaeger sempre com 0 spans novos (Task 7 — este fechamento) | 0/4 | — |
| 19 — Capstone SRE | implementado, não cursado — `go test ./labs/19-capstone-sre/ -v` passa sem rede/infra (32 funções de teste, grafo inteiro com router/grader falsos); as três execuções de ponta a ponta (aprovação com ticket, negação sem ticket, segunda triagem citando o postmortem da primeira) rodaram contra Gemini + Qdrant reais; `TestLoopCloses_PostmortemBecomesSearchableAfterReingest` e `TestReingestPostmortem_SameInvocationDoesNotDuplicate` passaram contra Qdrant real (Task 7 — este fechamento, ver saída literal abaixo); HITL durável (`ADK_LAB_SESSION=sqlite` + `resume`) sobreviveu matar o processo de verdade, documentado no próprio README do lab | 0/4 | — |

## Dúvidas em aberto

- **Nenhuma dúvida em aberto herdada da Task 7 sobre o Lab 00.** A
  investigação inicial tratou a alucinação do modelo na pergunta de
  smoke-test como uma falha do lab a resolver; não é. Os 4 critérios de
  sucesso do `labs/00-setup/README.md` são sobre mecânica (responder no
  terminal, servir a Web UI, o learner apontar a linha certa em `main.go`,
  erro legível sem API key) e nenhum exige exatidão factual — os quatro
  passaram. O que estava errado era a expectativa extra escrita no *plano*
  da Task 7. Ver "Decisões e descobertas" para o achado completo, que agora
  também é conteúdo pedagógico no próprio README do Lab 00.

## Decisões e descobertas

- **2026-07-27 — bateria e2e completa (labs 00–02, 4 soluções, infra Docker).**
  Tudo verde depois de três correções que só apareceram rodando de verdade:
  - **Vertex AI não publica os aliases `-latest`.** Pedir `gemini-flash-latest`
    devolve `404 ... Publisher model ... was not found`. Isso quebrava o
    exercício 3 do Lab 00 e teria quebrado todos os labs 01+ no Vertex, porque
    `labkit.DefaultModel` era o mesmo alias. Agora o default depende do backend
    (`DefaultModel` vs `DefaultVertexModel`), e `.env.example` deixa
    `ADK_LAB_MODEL` comentado — fixá-lo reintroduzia o bug. Confirmado ao vivo:
    `gemini-2.5-flash` funciona no Vertex, `gemini-flash-latest` não.
  - **Healthcheck do Qdrant nunca passava.** Usava `CMD-SHELL`, que roda
    `/bin/sh`; na imagem do Qdrant isso é dash, e `/dev/tcp` é recurso do bash.
    Falhava com `cannot create /dev/tcp/...: Directory nonexistent` e o
    container ficava eternamente em `health: starting`. Agora chama `bash`
    direto — fica healthy em ~6s.
  - **Rede do Compose colidia com o WARP.** Caía em `172.17.0.0/16`, faixa que o
    WARP do team totvscloud sequestra (`ip route get 172.17.0.2` sai por
    `dev CloudflareWARP`), então o host nunca alcançava a porta publicada. O
    `bip` do `daemon.json` **não** cobre isso: ele só configura a bridge default
    `docker0`, e toda rede criada pelo Compose é user-defined. Fixada em
    `192.168.99.0/24`.
  - Verificado ponta a ponta: Lab 01 devolve os valores exatos do `serviceFleet`
    e encadeia duas tools; o JSON do Lab 02 passa por `parseIncidentReport`; o
    exercício "quebrado de propósito" **funciona** em um único turno via
    `set_model_response`; a Web UI serve em `/ui/`; pgvector 0.8.5 ordena por
    distância cosseno. O Lab 00 alucinou o pacote do launcher em 3/3 execuções —
    comportamento esperado e já convertido em conteúdo do próprio lab.

- **2026-07-27** — O comentário de `llmagent.Config.OutputSchema` ("cannot use any
  tools") está desatualizado no v2.1.0. `internal/llminternal/outputschema_processor.go`
  implementa um workaround via a tool sintética `set_model_response` quando há tools
  e o backend é Gemini API. O Lab 02 ensina o comportamento real, não o comentário.
- **2026-07-27** — `geminiModelVersionRegex` (`^gemini-(\d+(\.\d+)?)`) não casa o alias
  `gemini-flash-latest`, então `IsGemini2OrAbove` é `false` para ele mesmo em Vertex AI.
- **2026-07-27** — Boilerplate de setup fica em `internal/labkit` a partir do Lab 01;
  o Lab 00 faz à mão de propósito.
- **2026-07-27** — `session/inmemory` não é um pacote importável: o construtor
  real é `session.InMemoryService()` (`session/service.go`). Os helpers de
  routing (`StringRoute`, `IntRoute`, `BoolRoute`, `Default`) e
  `WithMaxConcurrency` moram em `workflow/workflow.go`, não em
  `edgebuilder.go`/`graph.go`/`config.go`. Não existe uma tool pública
  chamada `task` — o mecanismo real (`finish_task`, sub-agentes `ModeTask`)
  vive em `internal/workflowinternal`; o caminho público equivalente é
  `tool/agenttool.New`. **As 8 divergências completas, verificadas contra o
  v2.1.0:**

  1. `StringRoute`/`IntRoute`/`BoolRoute`/`Default`/`WithMaxConcurrency` (mais
     `Route` e `MultiRoute[T]`) moram todos em `workflow/workflow.go` — não em
     `edgebuilder.go`, `graph.go` nem `config.go`.
  2. `EdgeBuilder.AddRoutes(from, map[string]Node)` só constrói `StringRoute`
     internamente. Para `IntRoute`/`BoolRoute`/`MultiRoute` é `AddRoute`
     (singular), aresta por aresta.
  3. `session/inmemory` **não é pacote nem símbolo importável**. O construtor é
     `session.InMemoryService()`, em `session/service.go` —
     `session/inmemory.go` só tem a struct interna `inMemoryService`.
  4. `session/database` **não é "o backend SQLite"**: é genérico sobre
     `gorm.Dialector`. SQLite (`glebarez/sqlite`) é só o exemplo usado nos
     testes do próprio SDK.
  5. **Não existe tool chamada `task`.** `finish_task` existe
     (`workflowinternal.FinishTaskToolName`), e o equivalente para sub-agentes
     em `ModeTask` é `workflowinternal.NewTaskAgentTool` — mas todo esse
     mecanismo vive em `internal/workflowinternal`, **não importável fora do
     módulo do ADK**. O caminho público é `tool/agenttool.New`.
  6. `agent/workflowagent` (singular, envelopa `[]workflow.Edge` como agente) e
     `agent/workflowagents` (plural, `sequentialagent`/`parallelagent`/
     `loopagent`) são pacotes **diferentes**, ambos reais. A semelhança de nome
     é armadilha fácil.
  7. **Não existe tipo `Graph` exportado.** "Um grafo é um agente" é conceito:
     `workflowagent.Config.Edges` é um `[]workflow.Edge` puro, e `graph.go` só
     define o tipo interno não-exportado `graph`.
  8. Nomes de span (`invoke_agent`, `invoke_node`, `execute_tool`) **não são
     constantes públicas** — vivem em `internal/telemetry`. O pacote público
     `telemetry` cobre a configuração do SDK OTel, não os nomes.

  Nenhum símbolo citado precisou ser trocado por outro nome: todas as
  correções foram de **localização ou precisão**, não de existência.
- **2026-07-27** — `.golangci.yml` usa `settings.misspell.ignore-rules` para
  três falsos positivos do `misspell` sobre palavras em português
  ("comando", "rela" de "relação", "argumentos") que por acaso batem com
  typos de palavras em inglês. `misspell` só conhece inglês; como a prosa e
  os comentários deste repo são pt-BR, isso é esperado e deve ser tratado
  caso a caso conforme aparecer, não desabilitando o linter.
- **2026-07-27 (Task 7 — validação final ponta a ponta do Módulo 1).**
  Executado com evidência de comando (relatório completo em
  `.superpowers/sdd/task-7-report.md`):
  - `go build ./...`, `go vet ./...`, `go test ./...` — limpos, sem `FAIL`;
    `ok` em `internal/labkit`, `labs/01-tools`, `labs/02-instructions-output`.
  - `golangci-lint run ./...` (v2.12.2) — **0 issues**.
  - `go build` de todas as `solucao/` (00, 01, 02) — compilam. **Nota para
    quem for repetir isto:** o comando literal do brief
    (`go build ./labs/*/solucao/...`) falha tanto em zsh quanto em bash —
    o glob do shell tenta casar o componente literal `...` contra uma
    entrada real de diretório (que não existe) e o padrão inteiro não
    expande; ou fica literal e quebra dentro do `go build` ("no such file
    or directory"), ou com `nullglob` some inteiro e vira "no Go files".
    Rodar com os caminhos já expandidos manualmente
    (`go build ./labs/00-setup/solucao/... ./labs/01-tools/solucao/...
    ./labs/02-instructions-output/solucao/...`) é o que efetivamente
    compila as três.
  - Higiene: `git status --porcelain` vazio; `.env` e `reference/` não estão
    em `git ls-files`.
  - Link check manual (sem `lychee`/`markdown-link-check` instalados; usado
    um script Python ad hoc) em todo `labs/*/README.md` + `README.md` raiz:
    **zero links quebrados de verdade**. O script acusou 2 falsos-positivos
    no Lab 10 (`labs/10-dynamic-nodes/README.md`) — assinaturas de função Go
    entre crases, tipo `` `NewDynamicNode[IN, OUT any](name, fn, cfg)` ``,
    cujos colchetes de generics + parênteses de args casam com a regex de
    link Markdown `[texto](alvo)`. Não são links; conferido manualmente.
  - **Os três runs contra a API real (`gemini-flash-latest`, AI Studio):**
    - **Lab 01 — PASSOU.** Resposta citou `outage`/71,5% para `auth-gateway`
      e `degraded`/4,2% para `checkout-api` — números que só existem no
      `serviceFleet` de `labs/01-tools/sre.go`, provando a tool call real.
    - **Lab 02 — PASSOU, com o fluxo de dois turnos** (documentado no
      próprio README do Lab 02, não no brief original — ver nota abaixo).
      A primeira mensagem faz `investigator` responder e virar o agente
      ativo da sessão; a segunda ("sim, gere o relatório JSON agora") faz o
      root chamar `report_structurer`. O JSON emitido foi extraído do
      transcript e validado com um teste Go descartável
      (`zz_scratch_validation_test.go`, criado, rodado e apagado — não
      sobrou no working tree) que chama `parseIncidentReport` de verdade —
      não inspeção visual. **Achado colateral:** o console do launcher
      imprime, na mesma linha `Agent -> `, o JSON compacto do modelo
      seguido, sem separador, de um segundo re-serialization
      (`json.MarshalIndent`) do mesmo conteúdo — provavelmente o eco do
      `FunctionResponse` da tool `report_structurer` no root. O teste
      descartável decodificou só o primeiro valor JSON do stream
      (`json.Decoder.Decode` consome um valor e ignora o resto) antes de
      passar por `parseIncidentReport`, porque os dois JSONs concatenados
      juntos não são um `encoding/json.Unmarshal` válido.
    - **Lab 00 — PASSOU os 4 critérios de sucesso do próprio README.**
      Nenhum dos critérios (a)–(d) em `## Critérios de sucesso` exige
      exatidão factual — são sobre mecânica: responder no terminal, servir
      a Web UI, o learner apontar qual linha decide o quê o agente é vs.
      como ele é servido, e erro legível sem API key. Os quatro passaram.
      O que falhou foi uma expectativa extra escrita no *plano* da Task 7
      (não no lab), que exigia que a resposta à pergunta de smoke-test "Em
      que pacote fica o launcher de console do adk/v2?" citasse o pacote
      real — um critério de correção inadequado para o agente do Lab 00,
      que não tem tools, retrieval nem acesso ao código-fonte do ADK: é um
      chat puro com um system prompt, e cobrar recall factual confiável de
      um caminho de pacote específico dele foi o critério errado, não um
      defeito do lab. Nas duas execuções (2026-07-27, `gemini-flash-latest`,
      AI Studio) o modelo alucinou pacotes que não existem: tentativa 1 —
      `google.golang.org/adk/cmd/launcher` (sem `/v2`) com símbolos
      inventados `launcher.Run`/`launcher.RunConsole`; tentativa 2 —
      `google.golang.org/adk/runner` com `runner.RunConsole`/
      `runner.Console`. O pacote real é
      `google.golang.org/adk/v2/cmd/launcher/console` (confirmado:
      `reference/adk-go/cmd/launcher/console/console.go` declara
      `package console`). A alucinação é real e reproduzível (2/2), mas é
      um achado pedagogicamente valioso, não um defeito a consertar: ela
      demonstra ao vivo por que um agente sem grounding produz respostas
      fluentes em vez de corretas, e motiva os labs seguintes (01 — tools;
      05 — RAG). O achado virou conteúdo na seção `## Teoria` do próprio
      `labs/00-setup/README.md`. Nenhuma linha de código mudou; a correção
      foi de enquadramento neste `PROGRESS.md` e de conteúdo no README do
      Lab 00 — não no critério de sucesso do lab, que estava certo desde o
      início.
  - Correção ao brief da Task 7: o Step 3 original assume as três respostas
    saem de uma única mensagem via `echo | go run ... console`. Isso é falso
    para o Lab 02 — o `console` do ADK lê stdin linha a linha em loop, então
    dois `printf` de linhas (`printf '%s\n%s\n' "..." "..." | go run
    ./labs/02-instructions-output console`) bastam para dirigir os dois
    turnos sem interatividade real; não foi necessário nenhum workaround
    além disso.

- **2026-07-27 (Task 6 — fechamento do Módulo 2: Labs 03, 04 e 05
  implementados, revisados e validados).** Relatório completo com a saída
  literal de cada comando em `.superpowers/sdd/m2-task-6-report.md`. Resumo:

  - `go build ./...` — limpo. `go vet ./...` e `go vet -tags=integration
    ./...` — limpos, exit 0 nos dois. `go test ./...` (sem infra nenhuma de
    pé) — `ok` em `internal/labkit`, `labs/01-tools`,
    `labs/02-instructions-output`, `labs/03-sessions-estado`,
    `labs/04-memoria-longo-prazo`, `labs/05-rag-fundamentos/rag`; `[no test
    files]` nos demais (esperado — main packages e exercícios sem teste
    próprio). `golangci-lint run ./...` (v2.12.2) e `golangci-lint run
    --build-tags=integration ./...` — **0 issues** nos dois. `make test` e
    `make help` — saída idêntica ao `go test ./...` e à listagem de targets
    do `Makefile`, respectivamente.
  - Integração real: `make infra-up-pgvector` subiu Qdrant e o Postgres do
    `pgvector` (ambos `healthy` em ~8s); `go test -tags=integration
    ./labs/05-rag-fundamentos/... -v` com `QDRANT_URL=localhost:6334` e
    `PGVECTOR_DSN=postgres://adk:adk@localhost:5433/adklabs?sslmode=disable`
    (credenciais públicas do `docker-compose.yml`, não segredo) — **tudo
    verde**: os 8 subtestes de `TestQdrantStore_Contract` contra Qdrant real,
    `TestQdrantStore_IngestIsIdempotent` (4 pontos → 4 pontos), os 8
    subtestes de `TestPgvectorStore_Contract` contra pgvector real, e
    `TestPgvectorStore_IngestIsIdempotent` (3 linhas → 3 linhas). **Nada
    nessa suíte chama a rede/API do Gemini**: tanto
    `rag/qdrant_integration_test.go` quanto
    `solucao/exercicio-4-pgvector/pgvector_test.go` usam um `fakeEmbedder`
    determinístico próprio (confirmado lendo o código de cada um) — só
    falam com os containers locais, em `localhost:6334`/`localhost:5433`.
    `make infra-down` derrubou os containers e os volumes ao final.
  - Higiene: `git status --porcelain` vazio; `git ls-files | grep -E
    '^\.env$|^reference/|\.db$'` não casou nada (nenhum arquivo). Link check
    (script Python ad hoc, o mesmo método da Task 7) em `README.md`,
    `CLAUDE.md` e todo `labs/*/README.md`: zero links quebrados de verdade
    — os únicos dois "hits" continuam sendo os falsos-positivos já
    documentados na Task 7, em `labs/10-dynamic-nodes/README.md` (assinaturas
    de generics Go entre crases casando com a regex de link Markdown).
  - **Achados de API confirmados contra `reference/adk-go` @ `v2.1.0`** (os
    que um agente futuro reencontraria do jeito difícil se não estivessem
    aqui):
    - `session/inmemory` não é um pacote importável — o construtor real é
      `session.InMemoryService()`, em `session/service.go`.
    - `agent.Context.State().Set` (implementado por
      `callbackContextState.Set`, `agent/common_context.go:441`) grava em
      dois lugares: `ctx.Actions().StateDelta[chave]` — o delta pendurado no
      `session.Event` que o turno está montando — e também no mapa "ao vivo"
      da sessão, para que uma leitura no mesmo turno já veja o valor novo. O
      state persistido de verdade é a soma, na ordem, dos `StateDelta` de
      todos os eventos da sessão — nunca uma mutação direta.
    - O mesmo valor de state volta como `[]string` de `InMemoryService`
      (guarda o valor Go exato) e como `[]any` de `session/database`
      (serializa para JSON e `encoding/json` não reconstrói `[]string`, só
      `[]any` de `string`). Código que só trata `v.([]string)` passa no lab
      e quebra ao trocar para SQLite — é exatamente o que
      `labs/03-sessions-estado/state.go`/`state_test.go` cobrem.
    - Nenhum launcher do ADK (`console`, `web`, `universal`) aceita um
      session ID por flag — `cmd/launcher/console/console.go:89-97` sempre
      chama `Create` sem `SessionID`. O Lab 03 implementa seu próprio modo
      `resume <id>` para isso.
    - O console launcher fixa `appName="console_app"` e `userID="console_user"`
      internamente, sem override por flag (`cmd/launcher/console/console.go:87`).
      O seed de memória do Lab 04 precisa usar exatamente esses dois valores,
      senão `SearchMemory` não encontra nada — silenciosamente, sem erro.
    - **Achado corrigido em relação ao brief desta task:** o brief atribuía a
      injeção automática de instrução a `loadmemorytool.ProcessRequest` de
      forma genérica; conferido linha a linha em
      `reference/adk-go/tool/loadmemorytool/tool.go:110-118`, é exatamente
      isso mesmo — `ProcessRequest` empacota a tool (`toolutils.PackTool`) E
      adiciona incondicionalmente a instrução fixa `memoryInstructions`
      ("...you should call load_memory function with a query.") via
      `utils.AppendInstructions`, por baixo de qualquer `Instruction` que o
      agente já tenha. Enfraquecer a `Instruction` do agente (por exemplo,
      remover "ALWAYS" — Exercício 1 do Lab 04) não desliga essa instrução
      embutida; o efeito observável de "o modelo parou de chamar" (se
      acontecer) vem do modelo decidindo ignorar uma instrução redundante,
      não da ausência dela. O achado do brief estava certo — só valia a pena
      confirmar contra a linha exata, porque é fácil confundir esse
      comportamento com o de `preloadmemorytool` (que não tem declaração de
      função nenhuma; `ProcessRequest` ali só injeta memória já buscada, sem
      instrução textual fixa pedindo para chamar algo).
    - A busca do `memory.InMemoryService` (`extractWords` +
      `checkMapsIntersect`, `memory/inmemory.go:143-173`) é interseção de
      palavras em minúsculas, sem stemming nem semântica — exatamente a
      fraqueza que o Lab 05 existe para resolver.
    - `rag.RetrieverContract` precisa morar num arquivo não-`_test.go`
      (`labs/05-rag-fundamentos/rag/contract.go`) porque `go test`/`go
      vet`/`go build` nunca compilam os `_test.go` de um pacote no arquivo
      que outros pacotes importam — um `RetrieverContract` escrito num
      `_test.go` ficaria invisível para o pacote do Exercício 4
      (`solucao/exercicio-4-pgvector`), que precisa chamá-lo do próprio
      `_test.go` dele. Confirmado lendo o comentário do próprio
      `contract.go`, que documenta essa decisão explicitamente.
    - Os IDs de ponto no Qdrant são UUIDv5 derivados de `Chunk.ID`
      (`chunkPointID`, `rag/qdrant.go`) — é isso que torna a reingestão do
      mesmo corpus idempotente (`Upsert` atualiza em vez de duplicar) em vez
      de acumular pontos órfãos a cada `ingest`.
    - Semântica de score é consistente entre os três backends verificados:
      `sliceRetriever` (`rag/retriever.go`, cosseno direto), `QdrantStore`
      (`rag/qdrant.go:209`, `Score: sp.Score` do próprio Qdrant) e o
      `pgvector` do Exercício 4 (`solucao/exercicio-4-pgvector/pgvector.go:255`,
      `1 - (embedding <=> $1::vector) AS score`) — todos devolvem "maior é
      melhor". O pgvector chega lá invertendo o sinal porque `<=>` é
      *distância* de cosseno, não similaridade; sem o `1 -`, a ordenação
      sairia invertida. O Lab 12 (Módulo 5, fora do escopo desta task) vai
      depender dessa consistência para comparar backends.
    - `internal/labkit.LoadEnv` (`internal/labkit/labkit.go:55-83`) só
      define uma variável de ambiente se ela **ainda não existir** no
      processo (`os.LookupEnv` antes de `os.Setenv`) — o ambiente do shell
      sempre vence o `.env`. Uma `GOOGLE_API_KEY` velha exportada no
      `~/.zshrc` sombreia silenciosamente a chave boa do arquivo, e o
      sintoma (`API_KEY_INVALID`) engana como "a chave do `.env` está
      revogada" quando não está. `make run-NN` é imune porque o `Makefile`
      faz `set -a && . ./.env && set +a`, que sobrescreve.
    - Vertex AI não publica os aliases `-latest`
      (`internal/labkit/labkit.go:28-46`, `DefaultModel` vs.
      `DefaultVertexModel`) — já registrado na Task 7 do Módulo 1, e
      reconfirmado aqui porque o Módulo 2 depende do mesmo `labkit`.
  - **Nenhum achado do brief desta task deixou de se confirmar** — os
    onze itens listados (session/inmemory, `ctx.State().Set`, o round-trip
    `[]string`/`[]any`, ausência de flag de session ID, `appName`/`userID`
    fixos do console, a instrução embutida do `loadmemorytool`, a busca por
    palavra do `memory.InMemoryService`, `RetrieverContract` fora de
    `_test.go`, os IDs UUIDv5 do Qdrant, a consistência de score entre
    backends e a precedência do ambiente sobre `.env`) bateram exatamente com
    o código-fonte lido linha a linha em `reference/adk-go` @ `v2.1.0` e nos
    labs. O único ajuste feito foi de precisão redacional (ver item acima
    sobre `loadmemorytool` vs. `preloadmemorytool`), não de conteúdo.

- **2026-07-28 (Task 7 — fechamento dos Módulos 3 e 4: Labs 06–11
  implementados, revisados e validados).** Relatório completo com a saída
  literal de cada comando em `.superpowers/sdd/m34-task-7-report.md`.
  Resumo:

  - `go build ./...`, `go vet ./...`, `go test ./... -count=1` — limpos,
    `ok` em todos os pacotes com teste (`internal/labkit` e cada `labs/NN`
    de 01 a 11, mais `labs/05-rag-fundamentos/rag`), `[no test files]` só
    nos `main` packages e exercícios de `solucao/` sem teste próprio
    (esperado). `golangci-lint run ./...` (v2.12.2) — **0 issues**.
    `make test` e `make help` — saída idêntica ao `go test ./...` e à
    listagem de targets do `Makefile`.
  - Higiene: `git status --porcelain` vazio; `git ls-files | grep -E
    '^\.env$|^reference/|\.db$'` não casou nada. Nenhum binário compilado
    solto na working tree (`find` por arquivos ELF executáveis fora de
    `reference/` e `.git/` não achou nada). `.gitignore` cobre
    `.env`/`reference/`/`.superpowers/`/`data/`, confirmado via
    `git status --ignored`.
  - Confirmado por listagem de diretório: Labs 00–11 têm `main.go` na raiz;
    Labs 12–19 têm só `README.md` (nenhum código) — a fronteira
    implementado/esqueleto está exatamente em 11/12, não em 05/06 como
    antes desta task.
  - Link check: reescrito o script ad hoc das tasks anteriores porque o
    heurístico antigo (checar se o alvo termina em `.md`) estava
    incorretamente pulando links reais tipo `` [`checks.go:11`](checks.go#L11) ``
    (âncora de linha para arquivo `.go`, não `.md`) — não são falsos
    positivos, são links de verdade que resolvem. O heurístico corrigido
    (falso positivo = alvo do link contém espaço, o que só acontece em
    assinaturas de função Go tipo `` `NewDynamicNode[IN, OUT any](name, fn,
    cfg)` `` onde a lista de tipo-parâmetros/args casa acidentalmente com a
    regex de link Markdown `[texto](alvo)`) checou **260 links relativos**
    em `README.md` + `CLAUDE.md` + todo `labs/*/README.md`: **zero
    quebrados**. 9 matches descartados como assinaturas de generics Go
    (`labs/07-graph-basico`, `labs/08-routing`, `labs/10-dynamic-nodes`),
    confirmado manualmente que nenhum é link de verdade.
  - **Os nove achados do brief desta task foram verificados por dois
    caminhos independentes — leitura direta de `reference/adk-go` @
    `v2.1.0` nesta sessão E um agente de verificação dedicado — e os DOIS
    bateram exatamente.** Nenhum achado precisou de correção de conteúdo;
    um só ganhou uma nuance de precisão:
    - `exitlooptool.exitLoop` (`tool/exitlooptool/tool.go:26-29`) seta
      `ctx.Actions().Escalate = true` e `ctx.Actions().SkipSummarization =
      true` — confirmado linha a linha.
    - `loopAgent.Run` (`agent/workflowagents/loopagent/agent.go:75-101`):
      o `if event.Actions.Escalate { shouldExit = true }` (linha ~88) roda
      dentro do loop mais interno, a cada evento de cada sub-agente; o
      `count--` de `MaxIterations` (linhas 97-101) só acontece depois que o
      `for _, subAgent := range ...SubAgents()` externo completa uma volta
      inteira. Confirmado: 3 sub-agentes + `MaxIterations: 3` permite até 9
      chamadas de modelo (3 passes × 3 sub-agentes) antes do corte.
    - **Nuance sobre o achado do runner**: `runner.NewInMemory(appName,
      agent.Agent)` (`runner/runner.go:129`) e `(*Runner).Run(ctx, userID,
      sessionID, *genai.Content, agent.RunConfig{})` (`runner/runner.go:181`)
      existem exatamente como descrito. Mas o console launcher
      (`cmd/launcher/console/console.go:106-116`) constrói o `*Runner` via
      `runner.New(runner.Config{...})`, não via `runner.NewInMemory` — ele
      precisa injetar um `SessionService` específico, e `NewInMemory` é só
      um wrapper fino sobre o mesmo `New`. O caminho que É idêntico entre
      teste programático e console launcher é a chamada a `(*Runner).Run`
      em si (`console.go:209-211` chama exatamente esse método, mesma
      forma de parâmetros) — não a forma de construir o `*Runner`. Achado
      do brief impreciso nesse detalhe, corrigido aqui.
    - `ErrUnsupportedFanIn` (`workflow/validation.go:65`) é retornado por
      `validateFanIn` (`workflow/validation.go:369-386`), chamada a partir
      de `workflow.New` → `validateWorkflow` (`workflow/workflow.go:230,250`
      → `workflow/validation.go:170`) — rejeição em tempo de construção,
      confirmado.
    - `NewFunctionNode` (`workflow/function_node.go:61-63`) chama o
      construtor interno com `nil, nil` de schemas explicitamente;
      `validateStaticSchemas` (`workflow/validation.go:487-493`) pula a
      comparação quando `outResolved == nil || inResolved == nil` — o
      comentário no próprio código diz "validate only when both ends
      declare schemas (Python parity)". Confirmado: mismatch de tipo entre
      nós com `NewFunctionNode` simples só aparece na execução.
    - `Default` ausente: `findSuccessors`
      (`workflow/scheduler.go:895-909`) tem um comentário que documenta
      isso quase literalmente — "the workflow silently dead-ends at this
      node. The absence of a matching route is treated as a deliberate
      decision not to continue, not an error." Sem erro, sem hang.
      Confirmado. `NewFunctionNodeWithSchema`
      (`workflow/function_node.go:66-85`) resolve os schemas passados
      (ficam não-nil), o que faz `validateStaticSchemas` de fato comparar
      e falhar na construção — move o caso de tipo para lá.
    - `AgentNode` com `OutputSchema`: `synthesizeAgentOutput`
      (`workflow/agent_node.go:186-197`) escreve o texto cru do modelo em
      `event.Output` como `string`; o scheduler chama
      `n.ValidateOutput(out)` → `defaultValidateOutput`
      (`workflow/base_node.go:92-121`), que — quando a validação direta da
      string falha contra um schema de objeto — cai em
      `projectTextOntoSchema` (`workflow/base_node.go:150-168`), faz
      `json.Unmarshal` num `var parsed any` e revalida; para um schema de
      objeto isso produz `map[string]any`, que substitui `ev.Output`.
      Confirmado contra o exemplo oficial
      `reference/adk-go/examples/workflow/routing/llm/main.go`, que usa
      `NewAgentNode` sem `OutputSchema` e lê o output via `fmt.Sprint` em
      texto cru — o padrão que diverge do comportamento com
      `OutputSchema` setado.
    - `workflowagent.Config` (`agent/workflowagent/workflow.go:32-39`) só
      tem `Name/Description/SubAgents/BeforeAgentCallbacks/
      AfterAgentCallbacks/Edges` — nenhum campo para `workflow.Option`.
      `internal/configurable/configurable_workflow.go:101,107-112` faz
      exatamente `workflow.New(cfg.Name, edges,
      workflow.WithMaxConcurrency(cfg.MaxConcurrency))` seguido de
      `agent.New(agent.Config{..., Run: wf.Run})` — o workaround
      confirmado linha a linha.
    - `WithRunID`: `dynamicSubScheduler.resolveRunID`
      (`workflow/dynamic_scheduler.go:457-468`) mantém um contador
      automático por nome de filho — nunca colide dentro de uma mesma
      ativação. Mas cada ativação do nó dinâmico (`workflow/dynamic_node.go:109`)
      cria um `dynamicSubScheduler` NOVO, cujo `rehydrateCache`
      (`workflow/dynamic_scheduler.go:160-182`) repopula o cache
      filtrando por `ev.InvocationID == invocationID` e prefixo de
      `NodeInfo.Path` — o comentário do próprio código (linhas 152-159)
      explica que os IDs de contador resetam a cada ativação nova, então
      uma segunda ativação dentro da MESMA invocation (o caso real:
      `RetryConfig` forçando um re-run) reusa o mesmo `childPath` da
      primeira e recebe o resultado antigo do cache, sem re-executar.
      Confirmado.
    - Console launcher e HITL: `workflowInputResponseFromUserInput`
      (`cmd/launcher/console/hitl.go:161-176`) embrulha qualquer entrada
      que não seja um objeto JSON válido em `{"payload": <valor>}` —
      confirmado, inclusive o consumo do lado do grafo em
      `decodeWorkflowInputResponse` (`agent/workflowagent/workflow.go:169-184`),
      que lê `fr.Response["payload"]`.
  - Achado adicional desta task, não previsto no brief: o script de link
    check das tasks anteriores (Task 6/7 do Módulo 1 e Task 6 do Módulo 2)
    usava um heurístico de falso-positivo baseado em "termina em `.md`",
    que por coincidência também descartava links reais para arquivos `.go`
    com âncora de linha (`[texto](arquivo.go#L123)`, muito comuns nos
    labs 05-11). Esses links nunca foram checados nas tasks anteriores —
    não há evidência de que estivessem quebrados (não apareceram como
    "broken" porque nem chegavam a ser comparados contra o filesystem),
    mas o relatório desta task é o primeiro a de fato validar sua
    existência. Heurístico corrigido (ver acima) para as próximas tasks.

- **2026-07-28 (Task 4 — fechamento do Módulo 5: Labs 12 e 13 implementados,
  revisados e validados).** Relatório completo com a saída literal de cada
  comando em `.superpowers/sdd/m5-task-4-report.md`. Resumo:

  - `go build ./...`, `go vet ./...` e `go vet -tags=integration ./...` —
    limpos, exit 0 nos três. `go test ./...` (sem infra nenhuma de pé) —
    `ok` em todos os pacotes com teste (`internal/labkit`, cada `labs/NN` de
    01 a 13, `labs/05-rag-fundamentos/rag`), `[no test files]` só nos `main`
    packages e exercícios de `solucao/` sem teste próprio, e em
    `labs/12-rag-hibrido-avaliacao` (seu único teste,
    `TestEval_Configurations`, está atrás de `//go:build integration` de
    propósito — mede contra Qdrant real). `golangci-lint run ./...` e
    `golangci-lint run --build-tags=integration ./...` (v2.12.2) — **0
    issues** nos dois. `make test` e `make help` — saída idêntica ao `go
    test ./...` e à listagem de targets do `Makefile`.
  - Higiene: `git status --porcelain` vazio; `git ls-files | grep -E
    '^\.env$|^reference/|\.db$'` não casou nada; nenhum binário ELF solto na
    working tree.
  - Confirmado por listagem de diretório: Labs 00–13 têm `main.go` na raiz;
    Labs 14–19 têm só `README.md` — a fronteira implementado/esqueleto está
    exatamente em 13/14 agora.
  - Link check (script Python ad hoc, mesmo método das tasks anteriores,
    restrito ao escopo desta task: `README.md` + `CLAUDE.md` + cada
    `labs/NN/README.md` de topo, sem descer em `labs/NN/solucao/README.md`):
    305 links relativos checados, **zero quebrados**; 10 descartados como
    assinaturas de generics Go (heurístico: alvo do link contém espaço),
    confirmado manualmente que nenhum é link de verdade. **Achado fora do
    escopo desta task, não corrigido:** rodar o mesmo script incluindo os
    `solucao/README.md` (não pedido pelo brief, que só cobre
    `labs/*/README.md` de topo) acusa um link quebrado de verdade em
    `labs/09-fanout-fanin/solucao/README.md:116` —
    `` [`../../main.go`](../../main.go) `` resolve para
    `labs/main.go` (não existe); o alvo certo seria `../main.go`
    (`labs/09-fanout-fanin/main.go`). Não é um documento coberto pelo
    escopo desta task ("só toca os três documentos de nível de repo") e não
    foi alterado — registrado aqui para uma task futura que mexer em
    `labs/09-fanout-fanin/`.
  - **Os sete achados do brief desta task foram verificados contra o código
    e batem exatamente — nenhum precisou de correção:**
    - Lab 12, `TestEval_Configurations` medido: hit@3 = hit@5 = 1.000 nas
      três configurações (denso, híbrido, híbrido+rerank) — efeito teto no
      corpus de 36 chunks, não uma vitória. MRR 0.796 (denso) → 0.898
      (híbrido) → 1.000 (híbrido+rerank) — confirmado linha a linha contra
      a tabela colada em `labs/12-rag-hibrido-avaliacao/README.md`, Passo a
      passo 6, que já registra essa leitura como "o que ESTE golden set,
      sobre ESTE corpus, mostrou", não uma generalização.
    - Divergência da API do Qdrant: `HybridStore.Ingest`
      (`labs/05-rag-fundamentos/rag/hybrid.go:177-179`) usa
      `qdrant.NewVectorDense(vecs[i])` e
      `qdrant.NewVectorSparse(sparse.Indices, sparse.Values)` (singular),
      combinados via `qdrant.NewVectorsMap(map[string]*qdrant.Vector{...})`
      — confirmado no código, e documentado explicitamente em
      `labs/12-rag-hibrido-avaliacao/README.md`, Passo a passo 1, como a
      correção sobre a suposição original do plano (`NewVectorsSparse`,
      plural, é para um vetor esparso sem nome por ponto).
    - Scores de fusão RRF não são comparáveis a scores de cosseno nem entre
      configurações — confirmado como conteúdo explícito da seção Teoria
      ("RRF: fusão por posição, não por score") do README do Lab 12: o
      `Result.Score` de `HybridStore.Retrieve` é o score de fusão, sem
      significado fora daquela chamada específica; o que se compara é
      ranking e métricas do golden set.
    - Política do reranker: `NewLLMReranker.Rerank` devolve um erro
      descritivo (`validatePermutation`,
      `labs/05-rag-fundamentos/rag/rerank.go`) sobre uma permutação
      malformada, nunca um resultado parcial —
      `TestLLMReranker_MalformedOutput` cobre 7 formas; e
      `NewRerankingRetriever.Retrieve` degrada para a ordem do retriever
      base sobre QUALQUER erro do reranker (incluindo esse), sem propagar —
      `TestRerankingRetriever_DegradesToBaseOrderingOnRerankerError`.
      Confirmado.
    - Visibilidade de output por construtor de nó: `NewFunctionNode`
      (`reference/adk-go/workflow/function_node.go:61`) só transforma o
      retorno em `Event.Content` para `*genai.Content`/`genai.Content` —
      uma `string` de retorno vira só `Event.Output`. `NewEmittingFunctionNode`
      (`function_node.go:91`, variante `runEmitting`, `function_node.go:361`)
      trata `string` como caso especial e SEMPRE promove para
      `Event.Content`. O console launcher só cai para `Event.Output` como
      fallback quando NENHUM evento do turno teve `Content`. Confirmado
      contra o código E contra um bug real encontrado rodando o Lab 13 de
      ponta a ponta (Passo a passo 4): `answer_degraded` como
      `NewFunctionNode` comum produzia uma mensagem de degradação que nunca
      aparecia no console, porque as respostas JSON do grader já tinham
      marcado o turno como "já imprimiu conteúdo" antes desse nó rodar.
    - Escopo do contador de iteração: `(*session).appendEvent`
      (`reference/adk-go/session/inmemory.go:352-363`) chama
      `updateSessionState` (aplica o `Event.Actions.StateDelta` COMPLETO,
      sem filtro, ao mapa "ao vivo") ANTES de `trimTempDeltaState`, que só
      filtra o que entra no registro PERSISTIDO do evento — não o mapa em
      memória. Uma chave fixa com prefixo `temp:` continuaria visível no
      mapa ao vivo na invocação seguinte da MESMA sessão. Confirmado, e é
      exatamente por isso que o Lab 13 escopa `loopStateKey` por
      `ctx.InvocationID()` (README do Lab 13, Teoria, item 3).
    - O exercício quebrado do Lab 13 (`decideRouteUnbounded`, sem
      `iter`/`maxIter`) fez 19 chamadas reais de grade em 60 segundos, e a
      única coisa que parou o processo foi o `timeout 60s` do shell — nada
      dentro do programa jamais pediu para parar. Confirmado, transcrição
      completa em `labs/13-rag-agentico-grafo/README.md`, Exercícios, item
      4.
  - Nenhum achado do brief precisou de correção de conteúdo ou de nuance
    desta vez — os sete bateram exatamente com o código-fonte e com as
    execuções reais já documentadas nos READMEs dos Labs 12 e 13.

- **2026-07-28 (Task 7 — fechamento do curso: Labs 14–19 fechados
  anteriormente; esta task valida o REPOSITÓRIO INTEIRO de ponta a ponta e
  atualiza `README.md`/`CLAUDE.md`/`PROGRESS.md` para refletir um curso
  completo).** Relatório completo com a saída literal de cada comando em
  `.superpowers/sdd/m67-task-7-report.md`. Resumo:

  - **Validação de módulo, sem infra:** `go build ./...`, `go vet ./...`,
    `go vet -tags=integration ./...` — limpos, exit 0 nos três.
    `go test ./... -count=1` — `ok` em todo pacote com teste (`internal/labkit`
    e cada `labs/NN` de 00 a 19, mais `labs/05-rag-fundamentos/rag`),
    `[no test files]` só em `main` packages e exercícios de `solucao/` sem
    teste próprio. `golangci-lint run ./...` e `golangci-lint run
    --build-tags=integration ./...` (v2.12.2) — **0 issues** nos dois.
    `make test` — saída idêntica a `go test ./...`. `make help` — lista os
    oito alvos do `Makefile`, incluindo `infra-up-jaeger` (adicionado pelo
    Lab 18; `README.md` estava desatualizado listando só sete — corrigido
    nesta task).
  - **`mkdocs build --strict`** (`mkdocs` + `mkdocs-material` via
    `uv tool install`, `$HOME/.local/bin` no `PATH`) — **exit 0, zero
    warnings.** As únicas linhas que o build imprime são `INFO` (não
    `WARNING`) listando páginas fora do `nav` — os `solucao/README.md` de
    18 labs e os seis arquivos do corpus do Lab 05 — que o `mkdocs.yml`
    deliberadamente não navega (são referenciados por link relativo de
    dentro dos READMEs de lab, não precisam de entrada própria no menu);
    isso não conta como warning em modo `--strict` e não falha o build.
  - **Achado operacional, não de conteúdo:** havia um diretório `site/`
    (build anterior do MkDocs) já materializado localmente antes desta
    task — gitignorado, então nunca apareceria em `git status`, mas
    contaminava `go test ./...` fazendo o Go compilar os pacotes symlinkados
    sob `site/labs/*` como se fossem pacotes distintos (mesmo código,
    caminho de import diferente). Removido (`rm -rf site/`) antes de rodar
    qualquer verificação; `mkdocs build` recria o diretório de forma
    determinística, então isso não é uma correção permanente necessária —
    é limpeza de estado local, documentada aqui para quem repetir esta
    validação sem saber que `site/` não deveria estar de pé antes de rodar
    `go test`.
  - **Suíte de integração completa, com infra real:** `make infra-up-pgvector`
    subiu Qdrant e pgvector (`healthy` em poucos segundos). Rodar
    `go test -tags=integration ./...` de cara falhou em exatamente dois
    pacotes — `labs/12-rag-hibrido-avaliacao` e seu
    `solucao/exercicio-4-golden-enviesado` — com `Collection
    "adk_labs_12_dense" doesn't exist`. **Não é uma regressão**: é o
    comportamento documentado na própria tabela de Troubleshooting do Lab 12
    (`README.md:580`) — os testes de avaliação só LEEM uma collection que
    `go run ./labs/12-rag-hibrido-avaliacao ingest` precisa popular antes.
    Rodando `ingest` para os Labs 12 e 19 (`go run
    ./labs/19-capstone-sre ingest` — mesma exigência, documentada no Passo a
    passo 1 do próprio lab) e repetindo a suíte inteira: **tudo verde**,
    zero `FAIL`, incluindo `TestEval_Configurations` (Lab 12, hit@3=hit@5=1.000
    nas três configurações, MRR 0.796→0.898→1.000 — mesma leitura já
    registrada na Task 4 do Módulo 5) e, o critério mais forte do curso
    inteiro medido diretamente:
    `TestLoopCloses_PostmortemBecomesSearchableAfterReingest` (Lab 19) —
    um marcador único (`zqmarker...`) devolveu zero resultados ANTES da
    reingestão do postmortem e foi encontrado imediatamente depois, mesma
    `rag.Retriever`, mesma chamada — e
    `TestReingestPostmortem_SameInvocationDoesNotDuplicate` — reingerido
    duas vezes com o mesmo `invocationID`, 1 ponto, não 2. `make infra-down`
    derrubou Qdrant, pgvector, os volumes e a rede ao final.
  - **Higiene:** `git status --porcelain` limpo (fora as edições desta task
    em `README.md`/`CLAUDE.md`/`PROGRESS.md`); `git ls-files | grep -E
    '^\.env$|^reference/|\.db$|^site/'` não casou nada; nenhum binário ELF
    solto fora de `reference/`/`.git/`.
  - **Todos os 20 labs têm `main.go`** na raiz (`ls labs/*/main.go | wc -l`
    → 20). **Todo `labs/NN/README.md` tem as oito seções na ordem exata**
    (Objetivo, Conceitos, Teoria, Passo a passo, Exercícios, Critérios de
    sucesso, Troubleshooting, Próximo lab) e **exatamente quatro
    exercícios** cada — checado programaticamente para os 20, não por
    amostragem.
  - **Link check, reescrito para cobrir `README.md` + `CLAUDE.md` + os 20
    `labs/NN/README.md` de topo** (script Python ad hoc, mesmo método das
    tasks anteriores): **541 links relativos encontrados, 540 resolvem,
    1 falso positivo esperado** — o próprio `CLAUDE.md` desta task passou a
    conter, dentro de um code-span duplo-backtick, um EXEMPLO deliberado de
    link relativo quebrado (`` [`llmagent.go:241`](../../reference/adk-go/...) ``,
    ilustrando a nova seção sobre por que citar o ADK por URL absoluta) —
    a mesma categoria de falso positivo que `labs/10-dynamic-nodes/README.md`
    já tinha (assinatura de generics Go entre crases), citada explicitamente
    no brief desta task como "excluir, não consertar". Nenhum link real
    quebrado.
  - **Os dezenove achados do brief desta task foram verificados por um
    agente dedicado, lendo `reference/adk-go` @ `v2.1.0` linha a linha —
    dezessete bateram exatamente, dois precisaram de correção, dois
    ganharam uma ressalva que não muda a conclusão prática:**
    - `llmagent.Config.OutputSchema`'s doc comment ("cannot use any
      tools") — texto exato confirmado em `llmagent.go:307-311`; a tool
      sintética `set_model_response` é injetada por
      `outputschema_processor.go:40-64` (nome em `:118`), condicionada a
      `hasTools && NeedsOutputSchemaProcessor(model)` (`:98-109`) — tools,
      backend E modo, os três eixos do achado. As quatro combinações já
      estavam documentadas em tabela no README do Lab 02 (linhas 61-66) e
      batem com o código: (1) sem tools → `ResponseSchema` nativo; (2)
      com tools na Gemini API → `set_model_response` sintética; (3) com
      tools no Vertex AI com Gemini 2.x+ → `ResponseSchema` nativo mesmo
      com tools; (4) `ModeTask` → nunca usa nenhum dos dois caminhos, vira
      parâmetros de `finish_task`.
    - `session/inmemory` não é pacote importável — confirmado:
      `session/inmemory.go` declara `package session` (linha 15), não
      `package inmemory`. `InMemoryService()` está em `session/service.go:35`.
    - `ctx.State().Set` e `ctx.Session().State().Set` — confirmado que
      `callbackContextState.Set` (`agent/common_context.go:441-458`)
      termina chamando literalmente `c.ctx.invocationContext.Session().State().Set(key, val)`
      na linha 457 — a mesma chamada. **Ressalva que não muda a conclusão
      prática**: `ctx.State().Set` faz uma escrita A MAIS antes disso —
      `c.ctx.actions.StateDelta[key] = val` (linhas 442-444) — que
      `ctx.Session().State().Set()` chamado diretamente não faz. Isso não
      invalida o achado seguinte (nenhum dos dois sobrevive ao boundary de
      HITL por um motivo diferente — ver abaixo), mas é uma diferença real
      entre as duas chamadas que vale registrar para quem for ler o código
      de perto.
    - Nem `ctx.State().Set` nem `ctx.Session().State().Set` sobrevivem a um
      pause/resume de HITL para `FunctionNode`/`EmittingFunctionNode` —
      confirmado: `session.NewEvent` (`session/session.go:226-233`) sempre
      aloca `StateDelta: make(map[string]any)` vazio; nem `FunctionNode.Run`
      (`workflow/function_node.go:345`) nem `runEmitting` (`:374`) copiam
      `ctx.Actions().StateDelta` para o evento que emitem (checado por grep
      no pacote `workflow` inteiro — zero ocorrências). O que atravessa o
      boundary é `workflow/persistence.go`'s `ReconstructRunState` (linha
      80), que reconstrói o estado pausado varrendo `sess.Events()` e lendo
      o `Event.Output` TIPADO de cada nó (`collectNodeOutputs`,
      linhas 201-243) — nunca `StateDelta`/state de sessão. Achado do
      Lab 19 (a seção "O bug real" do próprio README) é exatamente essa
      mecânica encontrada ao vivo, não só lida no código.
    - Nenhum launcher resume por session ID — confirmado para `console.go`
      (só flags `streaming_mode`/`shutdown-timeout`/`otel_to_cloud`, sempre
      `Create` nunca `Get` por ID) e `web.go` (mesma ausência). **Ressalva**:
      a API REST que o launcher `web` expõe em runtime (`server/adkrest/controllers/sessions.go:121`)
      SUPORTA buscar sessão por ID via HTTP — a frase certa é "nenhum
      launcher aceita retomar por ID via flag de linha de comando", não
      "o ADK não tem como resumir por ID em lugar nenhum". Os Labs 03, 11 e
      19 continuam sendo a única forma de fazer isso pelo `console`.
    - Console launcher fixa `appName="console_app"`/`userID="console_user"`
      — confirmado literalmente em `cmd/launcher/console/console.go:86-87`,
      inclusive o comentário do próprio ADK ("not important at this
      moment, we can just use any").
    - Visibilidade de output por construtor — confirmado o mecanismo
      (`NewFunctionNode` só popula `Event.Output` para um retorno bruto tipo
      `string`; `NewEmittingFunctionNode` promove `string` para
      `Event.Content` também). **Correção de precisão sobre o console**: a
      frase "o console latch no primeiro evento com `Content`" está
      IMPRECISA. O mecanismo real (`cmd/launcher/console/console.go:209-267`)
      é: o console itera TODOS os eventos do turno, imprime o texto de
      QUALQUER evento com `Content` não-nulo, e marca uma flag
      (`printedContent`) se algum deles tinha texto; só no FIM do turno,
      SE `printedContent` continua falso, ele cai para o `Output` do último
      evento como fallback. Não é "trava no primeiro" — é "qualquer evento
      com `Content` durante o turno desliga o fallback de `Output` para o
      turno inteiro". A consequência prática que o achado original queria
      capturar continua verdadeira (um nó terminal só-`Output` fica
      invisível se outro evento do mesmo turno já tinha `Content`), mas a
      explicação do MECANISMO estava errada.
    - Validação de grafo só de forma — confirmados os três: `ErrUnsupportedFanIn`
      (`workflow/validation.go:65`, aplicado por `validateFanIn`,
      linhas 369-386); mismatch de tipo não barrado por padrão
      (`validateStaticSchemas`, linhas 487-505, pula quando qualquer schema
      é nil, e `NewFunctionNode` passa `nil, nil` sempre); `Default`
      ausente dead-enda em silêncio — o comentário de
      `findSuccessors` (`workflow/scheduler.go:906-909`) documenta isso
      quase literalmente.
    - `WithMaxConcurrency` inalcançável de `workflowagent.Config` —
      confirmado (`agent/workflowagent/workflow.go:32-39` não tem esse
      campo) e o workaround batendo linha a linha com
      `internal/configurable/configurable_workflow.go:101,107-112`.
    - `WithRunID` — confirmado: o contador (`runCountByChild`,
      `workflow/dynamic_scheduler.go:140`) é por INSTÂNCIA de
      `dynamicSubScheduler`, uma nova a cada ativação
      (`newDynamicSubScheduler`), então nunca colide DENTRO de uma
      ativação mas reseta a cada ativação nova — o comentário de
      `rehydrateCache` (linhas 153-159) descreve exatamente esse risco
      entre ativações da MESMA invocation.
    - `Mode` não setado: `ModeChat` como sub-agente
      (`agent/llmagent/llmagent.go:152-153`), `ModeSingleTurn` como nó de
      grafo (`workflow/agent_node.go:55-56`) — confirmado, e documentado
      quase literalmente no doc comment do próprio campo (`llmagent.go:343`).
    - Plugin antes de callback de agente — confirmado no mesmo padrão em
      `callLLM` (`internal/llminternal/base_flow.go:757-775`) e
      `runAfterModelCallbacks` (linhas 890-907): o plugin roda primeiro,
      SEMPRE, em ambos os hooks checados.
    - `loadmemorytool.ProcessRequest` injeta instrução por baixo —
      confirmado: `tool/loadmemorytool/tool.go:112-118` chama
      `utils.AppendInstructions`, que (`internal/utils/utils.go:137-158`)
      CONCATENA ao final do texto já existente — "por baixo" no sentido
      textual, confirmado.
    - Busca do `memory.InMemoryService` — confirmado plain lowercase word
      intersection, sem stemming (`memory/inmemory.go`'s `extractWords`,
      linhas 162-173, e `checkMapsIntersect`, linhas 143-160).
    - Vertex AI sem aliases `-latest` — confirmado em `internal/labkit/labkit.go`
      (`DefaultModel = "gemini-flash-latest"` linha 33 vs.
      `DefaultVertexModel = "gemini-2.5-flash"` linha 46, selecionados por
      `onVertex` nas linhas 130-136).
    - Qdrant `NewVectorDense`/`NewVectorSparse` (singular) + `NewVectorsMap`
      — confirmado em `labs/05-rag-fundamentos/rag/hybrid.go:177-179`.
    - `RetrieverContract` fora de `_test.go` — confirmado,
      `labs/05-rag-fundamentos/rag/contract.go` existe e não é `_test.go`.
    - OTLP via env var padrão do OTel, não `telemetry.Option` — confirmado:
      `telemetry/config.go:57-132` não tem NENHUMA opção de endpoint;
      `configureExporters` (`telemetry/setup_otel.go:174-184`) só CHECA
      `OTEL_EXPORTER_OTLP_ENDPOINT` para decidir SE monta um exporter OTLP,
      e constrói esse exporter (`otlptracehttp.New(ctx)`, linha 178) SEM
      nenhuma opção de endpoint explícita — contraste direto com o caminho
      GCP (linhas 246-248, que usa `WithEndpointURL` explicitamente). Nomes
      de span confirmados: `invoke_agent`/`invoke_node`/`execute_tool`
      (`internal/telemetry/node_tracing.go:125,143`,
      `internal/telemetry/telemetry.go:40,143`) — existe também
      `invoke_workflow` (não citado no achado original, não o contradiz).
    - **Achado corrigido**: "o `TracerProvider` global do OTel Go só rebina
      na primeira chamada de `SetTracerProvider`" está ERRADO como
      afirmação geral. Lido `go.opentelemetry.io/otel@v1.44.0/internal/global/state.go`
      (via `go env GOMODCACHE`): `SetTracerProvider` (linhas 70-91)
      SEMPRE atualiza o ponteiro global (`globalTracer.Store(...)`, linha
      90) — toda chamada nova a `otel.Tracer(name)` DEPOIS disso pega o
      provider mais recente. O `sync.Once` (`delegateTraceOnce`, linha 36)
      só faz uma coisa mais estreita: um `Tracer` já obtido ANTES de
      qualquer `SetTracerProvider` real fica embrulhado num delegate que só
      é "religado" uma vez, na PRIMEIRA chamada — chamadas seguintes não
      re-religam esse handle específico. Isso explica o sintoma real do
      Lab 18 (confirmado lendo `internal/telemetry/telemetry.go:54`): o ADK
      obtém seu `tracer` de pacote UMA VEZ, na inicialização do pacote
      (`var tracer trace.Tracer = otel.GetTracerProvider().Tracer(...)`,
      antes de qualquer `main()`/teste rodar) — então, na prática, PARA O
      USO QUE O ADK FAZ, só a primeira `SetTracerProvider` do processo tem
      efeito visível, exatamente como o Lab 18 documenta e como o bug real
      apareceu escrevendo o lab. A frase certa não é "o global só rebina na
      primeira chamada" (falso em geral) — é "um `Tracer` obtido antes de
      qualquer bind fica preso ao primeiro provider registrado, e como o
      ADK obtém o dele assim, o efeito prático é o mesmo". O README do
      Lab 18 já registra a versão certa e mais estreita desse achado
      (Teoria, "`tracetest.NewInMemoryExporter` funciona — mas só se..."),
      então nenhum conteúdo do lab precisou de correção — só a formulação
      solta deste brief.
    - Loop agêntico sem limite é incidente de custo real — confirmado, 19
      chamadas reais de grade em 60s no Lab 13 (já registrado na Task 4).
  - **Achado operacional grave desta própria task, fora do escopo dos 19
    itens do brief**: durante a validação da suíte de integração, um
    comando shell mal formado (`env -u GOOGLE_API_KEY -u GEMINI_API_KEY`
    sem nenhum comando na sequência — `env` sem argumentos imprime o
    ambiente inteiro do processo) ecoou o ambiente completo do shell desta
    sessão para a saída de uma ferramenta, incluindo **múltiplos segredos
    reais além de `GOOGLE_API_KEY`**: uma segunda chave Gemini
    (`GOOGLE_GENERATIVE_AI_API_KEY`), um token de API do Jira, um token de
    API do Confluence, um token de sessão (`ESP_TOKEN`) e uma senha do
    TCloud (`TCLOUD_PASSWORD`). Nenhum desses valores foi escrito em
    nenhum arquivo deste repositório (nem aqui, nem no relatório da task) —
    o vazamento ficou contido na transcrição da ferramenta desta sessão —
    mas a recomendação do brief de "rotacionar `GOOGLE_API_KEY` porque seu
    valor foi ecoado duas vezes durante a construção" agora se aplica, com
    urgência maior, a TODAS as credenciais listadas acima, não só à
    `GOOGLE_API_KEY`. Rotacionar antes de continuar usando este ambiente
    para qualquer coisa sensível.

## O que fazer a seguir (para quem retomar este curso)

- **Cursar os labs de verdade.** Todo lab está marcado "implementado, não
  cursado" na tabela acima — o trabalho desta e das tasks anteriores foi
  escrever, revisar e validar os 20 labs, não resolver os exercícios como
  aluno. Comece pelo Lab 00 (`make run-00`) e siga a Trilha do `README.md`;
  a "escada de dicas" deste `CLAUDE.md` é para essa fase.
- **Rotacionar as credenciais listadas no achado acima** antes de
  qualquer sessão futura de trabalho neste repositório ou em qualquer
  outro que compartilhe o mesmo shell.
- **Habilitar o GitHub Pages uma vez**, em Settings → Pages → Source
  → branch `gh-pages` (o workflow já publica a branch a cada push relevante
  em `main`; falta só apontar o Pages para ela — é uma configuração de
  repositório, não algo que um commit resolve).
- **Módulo 6 (Labs 14-18) e o Capstone (Lab 19) só têm valor cursados.**
  Em particular, o Lab 19 é o único lugar do curso onde os padrões dos
  Labs 01-18 aparecem compostos sob pressão de um cenário realista — vale
  rodar o `console` de ponta a ponta (Passo a passo 3-5) antes de mexer em
  qualquer outra coisa do repositório.
- **Nenhum lab novo está planejado.** O `README.md`'s "Progressão" cobre os
  sete módulos por completo; a próxima extensão natural (se houver) seria
  um Lab 20 sobre um tópico ainda não coberto pelo v2.1.0 do ADK — não algo
  para inventar sem necessidade real primeiro.
