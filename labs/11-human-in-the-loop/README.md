# Lab 11 — Human-in-the-loop

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Pausar um grafo no meio da execução para esperar uma resposta humana, com
`workflow.NewRequestInputEvent` e `session.RequestInput` — cuja `InterruptID`
correlaciona o pedido de input com a resposta que volta depois, possivelmente
num processo diferente. O lab cobre as duas formas de retomar: handoff
(um `FunctionResponse` do usuário mirando o `InterruptID`, processado como
qualquer outro turno) e re-entry (o nó é reativado e lê a resposta via
`ctx.ResumedInput(interruptID)`, sem esperar um turno de conversa novo). A
prova de durabilidade real: matar o processo com o grafo pausado, subir de
novo, retomar pelo `InterruptID` e o nó continuar exatamente de onde parou —
sem isso, HITL seria só um `select` bloqueante, não algo que sobrevive a um
restart.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `NewRequestInputEvent(ctx, req)` | `workflow` | `reference/adk-go/workflow/request_input.go` |
| `ResumeOrRequestInput(ctx, emit, req)` | `workflow` | `reference/adk-go/workflow/request_input.go` |
| `RequestInput`, `InterruptID` | `session` | `reference/adk-go/session/session.go` |
| `Context.ResumedInput(interruptID string) (any, bool)` | `agent` | `reference/adk-go/agent/context.go` |
| `Workflow.Resume(...)` | `workflow` | `reference/adk-go/workflow/resume.go` |

- `ResumeOrRequestInput` já encapsula o padrão comum: se
  `ctx.ResumedInput(req.InterruptID)` tiver algo (re-entry), usa direto; caso
  contrário, emite o `RequestInputEvent` e pausa.
- Handoff e re-entry não são dois mecanismos separados — são duas formas de
  entregar a mesma resposta ao nó pausado; `ResumedInputs` (plural, em
  `workflow/state.go`) é onde o scheduler acumula essas respostas entre
  reativações.
- Durabilidade vem do par sessão + workflow state persistidos juntos: o
  `InterruptID` sozinho não ajuda se o `session.Service` em uso for
  `InMemoryService()` (Lab 03) — este lab só faz sentido rodando sobre
  `session/database`.

## Próximo lab

[Lab 12 — Hybrid search, reranking e avaliação](../12-rag-hibrido-avaliacao/README.md)
