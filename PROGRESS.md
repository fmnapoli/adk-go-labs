# Progresso

> Mantido pelo Claude Code a cada sessão. Ver `CLAUDE.md`.

## Estado atual

- **Lab atual:** 03 — Sessions e estado (próximo a implementar)
- **Último lab concluído:** 02 — Instructions e structured output (implementado e validado ponta a ponta contra a API real; ver Task 7 abaixo)
- **ADK:** `google.golang.org/adk/v2 v2.1.0` (referência em `reference/adk-go` @ `v2.1.0`)

## Labs

| Lab | Estado | Exercícios | Concluído em |
|---|---|---|---|
| 00 — Setup e quickstart | implementado, não cursado — run real passou os 4 critérios de sucesso do lab; achado de alucinação virou conteúdo do README (ver Decisões) | 0/4 | — |
| 01 — Tools | implementado, não cursado — run real contra a API confirmou tool call | 0/4 | — |
| 02 — Instructions e structured output | implementado, não cursado — run real (2 turnos) confirmou JSON válido | 0/4 | — |
| 03–19 | esqueleto | — | — |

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
  `tool/agenttool.New`. Lista completa das 8 divergências encontradas na
  Task 5 em `docs/superpowers/plans/2026-07-27-adk-go-labs-modulo-1.md`,
  seção "Notas de verificação".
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
