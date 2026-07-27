# Lab 16 — Modos de agente e multi-agente

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Distinguir os três modos de `LlmAgent` — `llmagent.ModeChat` (sub-agente
alcançável via `transfer_to_agent`, o default), `llmagent.ModeTask` (chat
com o usuário até completar uma tarefa, terminando com uma tool
`finish_task`) e `llmagent.ModeSingleTurn` (completa sem conversar, usado
pelos classificadores do Lab 08) — e montar um coordenador com sub-agentes
em modos diferentes. Observar, sem chamar diretamente, o mecanismo que o
próprio `llmagent` usa para instalar automaticamente as tools de
delegação: `finish_task` para o agente em si quando está em `ModeTask`, e
uma tool de despacho para cada sub-agente que estiver em `ModeTask` ou
`ModeSingleTurn`. Comparar isso com compor agentes explicitamente via
`agenttool.New`, que expõe qualquer `agent.Agent` como uma tool comum sem
depender do mecanismo de modos.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `ModeChat`, `ModeTask`, `ModeSingleTurn` | `agent/llmagent` | `reference/adk-go/agent/llmagent/llmagent.go` |
| `agenttool.New(agent agent.Agent, cfg *Config)` | `tool/agenttool` | `reference/adk-go/tool/agenttool/agent_tool.go` |
| `installTaskTools` (mecanismo interno de instalação automática) | `agent/llmagent` | `reference/adk-go/agent/llmagent/llmagent.go` |

- As tools automáticas de delegação (`finish_task` e a tool de despacho para
  sub-agentes em `ModeTask`) são construídas por funções do pacote interno
  `internal/workflowinternal` (`NewFinishTaskTool`, `NewSingleTurnTool`,
  `NewTaskAgentTool`) — não são símbolos públicos que o lab importa; elas
  aparecem sozinhas quando `installTaskTools` roda dentro de `llmagent.New`,
  disparado pelo `Mode` configurado.
- `agenttool.New` é o caminho público e explícito para o mesmo problema:
  `Name()` do tool devolve `agent.Name()`, e `Declaration()` gera a
  assinatura da função a partir do schema de entrada do agente — dá para
  compor agentes como tool sem depender de `Mode` nenhum.
- O nome de tool automática que o modelo vê para delegar a um sub-agente em
  `ModeChat` é `transfer_to_agent`, distinto de `finish_task` (que fecha um
  `ModeTask`) — os dois mecanismos coexistem quando um coordenador tem
  sub-agentes em modos diferentes.

## Próximo lab

[Lab 17 — MCP](../17-mcp/README.md)
