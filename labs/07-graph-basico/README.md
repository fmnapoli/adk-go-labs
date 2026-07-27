# Lab 07 — Graph workflow básico

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Construir o primeiro grafo do Módulo 4: alguns `workflow.NewFunctionNode`
encadeados com `workflow.Chain`, virando uma lista de `workflow.Edge` que
`workflowagent.New` envelopa como um `agent.Agent` normal. O ponto central é
o princípio "um grafo é um agente" — `workflowagent.New` devolve exatamente
a mesma interface que `llmagent.New` ou `sequentialagent.New` (Lab 06)
devolvem — e por que isso importa na prática: um grafo pode ser sub-agente
de outro agente, ou de outro grafo, sem nenhum tratamento especial. É a
propriedade que torna os Labs 08–13 componíveis em vez de um monólito de
`if`s.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `NewFunctionNode[IN, OUT any]` | `workflow` | `reference/adk-go/workflow/function_node.go` |
| `Chain(nodes ...Node) []Edge` | `workflow` | `reference/adk-go/workflow/edgebuilder.go` |
| `workflowagent.New(cfg Config)` | `agent/workflowagent` | `reference/adk-go/agent/workflowagent/workflow.go` |
| `Edge` | `workflow` | `reference/adk-go/workflow/workflow.go` |

- `workflowagent.Config.Edges` é literalmente um `[]workflow.Edge` — não
  existe um tipo exportado `Graph`; o grafo é só a lista de edges que `New`
  passa para `workflow.New` internamente.
- `Chain(a, b, c)` é açúcar para as edges `a→b, b→c` — equivalente a montar
  cada `workflow.Edge` manualmente, mas sem repetir os nós nas duas pontas.
- `workflowagent.New` devolve um `agent.Agent`: o mesmo tipo que qualquer
  outro construtor de agente do SDK devolve. É esse contrato compartilhado
  que permite grafo dentro de grafo e grafo como sub-agente de um `LlmAgent`.
- Um único `*workflow.Workflow` (a struct por trás do agente) serve muitas
  invocações concorrentes — o estado de execução vive em `session.State`,
  não na struct do agente.

## Próximo lab

[Lab 08 — Routing](../08-routing/README.md)
