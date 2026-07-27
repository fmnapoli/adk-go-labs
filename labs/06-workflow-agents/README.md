# Lab 06 — Workflow agents clássicos

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Conhecer `agent/workflowagents` — `sequentialagent`, `parallelagent` e
`loopagent` — como a orquestração pré-2.0 do ADK: composição fixa de
sub-agentes, decidida em código, sem grafo. É deliberadamente mais simples
(e mais limitada) do que o que vem no Módulo 4: não há routing condicional,
não há fan-out dinâmico, não há dynamic nodes. `loopagent` só sai do loop
quando um sub-agente chama `exitlooptool`, o que já antecipa o vocabulário
de controle de fluxo (rotas, condições de parada) que os grafos do Módulo 4
generalizam. Este lab é a ponte conceitual: dá para fazer bastante coisa
sem grafo, mas dá para ver exatamente onde essa abordagem começa a doer.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `sequentialagent.New(cfg Config)` | `agent/workflowagents/sequentialagent` | `reference/adk-go/agent/workflowagents/sequentialagent/agent.go` |
| `parallelagent.New(cfg Config)` | `agent/workflowagents/parallelagent` | `reference/adk-go/agent/workflowagents/parallelagent/agent.go` |
| `loopagent.New(cfg Config)` | `agent/workflowagents/loopagent` | `reference/adk-go/agent/workflowagents/loopagent/agent.go` |
| `exitlooptool.New()` | `tool/exitlooptool` | `reference/adk-go/tool/exitlooptool/tool.go` |

- As três variantes têm a mesma forma de construtor — `New(cfg Config)
  (agent.Agent, error)` — e cada uma devolve um `agent.Agent` comum, plugável
  como sub-agente de qualquer outro agente.
- `loopagent` não tem uma condição de parada declarativa: o loop roda até um
  sub-agente chamar a tool de `exitlooptool.New()`, que sinaliza o fim via
  `ctx.Actions()` (mesmo mecanismo interno usado por `transfer_to_agent`).
- Note o nome do pacote: `agent/workflowagents` (plural) aqui é distinto de
  `agent/workflowagent` (singular), que aparece no Módulo 4 para envelopar um
  grafo como agente — pacotes com propósitos diferentes apesar do nome
  parecido.

## Próximo lab

[Lab 07 — Graph workflow básico](../07-graph-basico/README.md)
