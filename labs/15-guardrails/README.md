# Lab 15 — Guardrails

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Interceptar e vetar comportamento indesejado usando os oito callbacks que o
`llmagent.Config` expõe — `BeforeAgentCallback`/`AfterAgentCallback` em torno
do agente inteiro, `BeforeModelCallback`/`AfterModelCallback`/`OnModelErrorCallback`
em torno da chamada ao modelo, e `BeforeToolCallback`/`AfterToolCallback`/`OnToolErrorCallback`
em torno de cada tool call — e o sistema de `plugin`, que agrupa esses
callbacks (mais os de agente e de run) num componente reutilizável entre
agentes via `plugin.New(cfg)`. Dois exercícios concretos: bloquear PII na
entrada com um `BeforeModelCallback` que inspeciona o request antes de ir
para o provider, e usar `tool/toolconfirmation` para exigir aprovação
humana explícita antes de rodar uma tool destrutiva — o mesmo mecanismo de
`FunctionCallName = "adk_request_confirmation"` que qualquer frontend
precisa saber reconhecer.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `BeforeAgentCallback`, `AfterAgentCallback` (tipo) | `agent` | `reference/adk-go/agent/agent.go:129`, `:137` |
| `Config.BeforeAgentCallbacks`, `Config.AfterAgentCallbacks` (slice) | `agent/llmagent` | `reference/adk-go/agent/llmagent/llmagent.go:202`, `:209` |
| `BeforeModelCallback`, `AfterModelCallback`, `OnModelErrorCallback` | `agent/llmagent` | `reference/adk-go/agent/llmagent/llmagent.go` |
| `BeforeToolCallback`, `AfterToolCallback`, `OnToolErrorCallback` | `agent/llmagent` | `reference/adk-go/agent/llmagent/llmagent.go` |
| `plugin.New(cfg Config)` | `plugin` | `reference/adk-go/plugin/plugin.go` |
| `ToolConfirmation`, `FunctionCallName` | `tool/toolconfirmation` | `reference/adk-go/tool/toolconfirmation/tool_confirmation.go` |

- Os oito callbacks do `llmagent` podem ser passados direto no
  `llmagent.Config` de um agente específico, ou agrupados num
  `plugin.Config` para reaplicar o mesmo guardrail em vários agentes sem
  duplicar código.
- Os *tipos* `BeforeAgentCallback`/`AfterAgentCallback` são declarados no
  pacote `agent` (não `llmagent`), mas os slots `BeforeAgentCallbacks`/
  `AfterAgentCallbacks` existem tanto em `llmagent.Config` quanto em
  `plugin.Config`. Já `OnUserMessageCallback`/`OnEventCallback`/
  `BeforeRunCallback`/`AfterRunCallback` são exclusivos de `plugin.Config` —
  não existem em `llmagent.Config`. O guardrail de PII deste lab
  provavelmente entra em `OnUserMessageCallback` ou `BeforeModelCallback`,
  dependendo de quão cedo se quer barrar o conteúdo.
- `toolconfirmation.ToolConfirmation{Hint, Confirmed, Payload}` é o corpo do
  pedido de confirmação; `OriginalCallFrom` extrai a `FunctionCall` original
  que está sendo aprovada ou negada.

## Próximo lab

[Lab 16 — Modos de agente e multi-agente](../16-modos-multiagente/README.md)
