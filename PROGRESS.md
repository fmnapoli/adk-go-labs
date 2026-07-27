# Progresso

> Mantido pelo Claude Code a cada sessão. Ver `CLAUDE.md`.

## Estado atual

- **Lab atual:** 00 — Setup e quickstart
- **Último lab concluído:** nenhum
- **ADK:** `google.golang.org/adk/v2 v2.1.0` (referência em `reference/adk-go` @ `v2.1.0`)

## Labs

| Lab | Estado | Exercícios | Concluído em |
|---|---|---|---|
| 00 — Setup e quickstart | implementado, não cursado | 0/4 | — |
| 01 — Tools | implementado, não cursado | 0/4 | — |
| 02 — Instructions e structured output | implementado, não cursado | 0/4 | — |
| 03–19 | esqueleto | — | — |

## Dúvidas em aberto

_(nenhuma ainda)_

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
