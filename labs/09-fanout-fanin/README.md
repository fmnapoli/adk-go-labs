# Lab 09 — Fan-out/fan-in

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Rodar vários nós em paralelo a partir de um único ponto do grafo com
`EdgeBuilder.AddFanOut`, convergir os resultados num `workflow.NewJoinNode`
com `AddFanIn`, e controlar quantos nós rodam ao mesmo tempo com
`workflow.WithMaxConcurrency`. O ponto que este lab precisa deixar claro na
prática, não só na teoria: cada branch paralelo recebe seu próprio
`session.Event.Branch`, então os branches não veem a conversa uns dos
outros até o join — sem isso, branches paralelos "vazariam" contexto entre
si e o resultado deixaria de ser determinístico.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `EdgeBuilder.AddFanOut(from, to ...Node)` | `workflow` | `reference/adk-go/workflow/edgebuilder.go` |
| `EdgeBuilder.AddFanIn(to, from ...Node)` | `workflow` | `reference/adk-go/workflow/edgebuilder.go` |
| `NewJoinNode(name string)` | `workflow` | `reference/adk-go/workflow/join_node.go` |
| `WithMaxConcurrency(n int)` | `workflow` | `reference/adk-go/workflow/workflow.go` |
| `Event.Branch` | `session` | `reference/adk-go/session/session.go` |

- `AddFanOut`/`AddFanIn` são açúcar de `Add` chamado em loop — a diferença
  real de comportamento fica nos nós, não no builder.
- `NewJoinNode` só espera todos os predecessores completarem antes de
  disparar; ele não agrega dados sozinho — agregar é responsabilidade do
  `FunctionNode` (ou similar) que vem depois dele no grafo.
- `Branch` segue o formato `agent_1.agent_2.agent_3`: cada branch paralelo
  ganha um sufixo próprio, e um sub-agente só enxerga eventos do seu próprio
  branch no histórico de prompt — por isso branches paralelos não
  interferem entre si mesmo compartilhando a mesma sessão.
- `WithMaxConcurrency` é uma opção do `workflow.New` (não do `JoinNode`):
  limita quantos nós ativos rodam ao mesmo tempo no grafo inteiro, não só
  neste fan-out.

## Próximo lab

[Lab 10 — Dynamic nodes](../10-dynamic-nodes/README.md)
