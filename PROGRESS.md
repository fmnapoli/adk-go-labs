# Progresso

> Mantido pelo Claude Code a cada sessão. Ver `CLAUDE.md`.

## Estado atual

- **Lab atual:** 03 — Sessions e estado (próximo a implementar)
- **Último lab concluído:** 02 — Instructions e structured output (implementado e validado ponta a ponta contra a API real; ver Task 7 abaixo)
- **ADK:** `google.golang.org/adk/v2 v2.1.0` (referência em `reference/adk-go` @ `v2.1.0`)

## Labs

| Lab | Estado | Exercícios | Concluído em |
|---|---|---|---|
| 00 — Setup e quickstart | implementado, não cursado — run real falhou o critério da Task 7 (ver Decisões) | 0/4 | — |
| 01 — Tools | implementado, não cursado — run real contra a API confirmou tool call | 0/4 | — |
| 02 — Instructions e structured output | implementado, não cursado — run real (2 turnos) confirmou JSON válido | 0/4 | — |
| 03–19 | esqueleto | — | — |

## Dúvidas em aberto

- **Lab 00 não tem como garantir uma resposta correta.** O agente do Lab 00 é
  um chat puro (nenhuma tool, nenhum acesso ao código-fonte do ADK) e a
  pergunta de smoke-test ("em que pacote fica o launcher de console do
  adk/v2?") depende só do conhecimento paramétrico do modelo sobre um layout
  de pacotes Go pouco divulgado. Na validação da Task 7 (2026-07-27) o
  modelo errou em 2/2 tentativas — ver "Decisões e descobertas". Não é um bug
  de código (não há o que consertar em `labs/00-setup/main.go`; ele só monta
  o agente e passa a pergunta do usuário adiante). Considerar para uma sessão
  futura: trocar a pergunta de smoke-test do README do Lab 00 por algo que
  não dependa de conhecimento factual não verificável (ex.: pedir para o
  agente explicar um conceito, não citar um caminho de pacote exato), ou
  aceitar e documentar que esta pergunta específica é conhecidamente
  não-confiável.

## Decisões e descobertas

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
    - **Lab 00 — FALHOU o critério, reproduzível em 2/2 tentativas.** A
      pergunta "Em que pacote fica o launcher de console do adk/v2?" deveria
      render uma resposta citando `cmd/launcher/console` (confirmado real:
      `reference/adk-go/cmd/launcher/console/console.go` declara
      `package console`). Nas duas execuções o modelo alucinou pacotes que
      não existem: tentativa 1 — `google.golang.org/adk/cmd/launcher` (sem
      `/v2`) com símbolos inventados `launcher.Run`/`launcher.RunConsole`;
      tentativa 2 — `google.golang.org/adk/runner` com
      `runner.RunConsole`/`runner.Console`. Nenhum dos dois existe no
      código-fonte do SDK. Não é bug do lab: `labs/00-setup/main.go` só
      passa a pergunta do usuário para um `llmagent` sem tools nem acesso ao
      código-fonte — é puro conhecimento paramétrico do modelo sobre um
      layout de pacotes obscuro, e ele erra. Conforme a orientação da
      própria Task 7 ("não ajustar o critério, não maquiar a falha"), isto
      **não foi corrigido**: nenhuma linha de código mudou fora deste
      `PROGRESS.md`. Ver "Dúvidas em aberto" para o encaminhamento sugerido.
  - Correção ao brief da Task 7: o Step 3 original assume as três respostas
    saem de uma única mensagem via `echo | go run ... console`. Isso é falso
    para o Lab 02 — o `console` do ADK lê stdin linha a linha em loop, então
    dois `printf` de linhas (`printf '%s\n%s\n' "..." "..." | go run
    ./labs/02-instructions-output console`) bastam para dirigir os dois
    turnos sem interatividade real; não foi necessário nenhum workaround
    além disso.
