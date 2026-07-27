# Lab 03 — Sessions e estado

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Distinguir o que vive só num turno (o `agent.Context` da invocação atual) do
que vive numa conversa inteira (a `session.Session`, endereçada por session
ID) e do que é fato durável mesmo depois de a sessão terminar (assunto do
Lab 04). Trocar `session.InMemoryService()` — que morre com o processo — por
`session/database.NewSessionService`, backed por SQLite via GORM, e provar
que uma conversa sobrevive: matar o processo, subir de novo, retomar pelo
mesmo session ID e ver o histórico intacto. No caminho, ler a trilha de
`session.Event` que cada turno deixa para trás — é a mesma estrutura que
sustenta isolamento de branch (Lab 09) e HITL (Lab 11).

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `Service` (interface: `Create`/`Get`/`List`/`Delete`/`AppendEvent`) | `session` | `reference/adk-go/session/service.go` |
| `InMemoryService` | `session` | `reference/adk-go/session/service.go` |
| `NewSessionService(dialector gorm.Dialector, opts ...gorm.Option)` | `session/database` | `reference/adk-go/session/database/service.go` |
| `Event`, `NewEvent` | `session` | `reference/adk-go/session/session.go` |

- `session.Service` é só uma interface; `InMemoryService()` e
  `database.NewSessionService(...)` são as duas implementações que o lab
  troca sem tocar no resto do código do agente.
- `session/database` não é "o backend SQLite" — é genérico sobre
  `gorm.Dialector` (o teste do próprio SDK usa `glebarez/sqlite`, mas o mesmo
  código funciona com Postgres ou MySQL).
- `session.Event` carrega `Branch`, `IsolationScope` e `Actions` — campos que
  parecem irrelevantes aqui, mas que os grafos dos Módulos 3–4 usam para
  isolar histórico entre sub-agentes e branches paralelos.
- Retomar a sessão depois de matar o processo é o teste que realmente prova
  a diferença entre "estado na memória do processo" e "estado no serviço".

## Próximo lab

[Lab 04 — Memória de longo prazo](../04-memoria-longo-prazo/README.md)
