# Lab 18 — Telemetria

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Instrumentar uma execução de grafo com OpenTelemetry via `telemetry.New`,
que devolve um `*telemetry.Providers` configurável por `Option`s
(`WithOtelToCloud`, `WithSpanProcessors`, `WithTracerProvider`, entre
outras) e que se registra globalmente com `Providers.SetGlobalOtelProviders`.
O exercício real do lab é ler um trace de ponta a ponta depois de rodar um
grafo com fan-out (Lab 09) e responder "onde foi o tempo": qual nó, qual
tool call, qual chamada ao modelo dominou a latência — usando os spans que
o ADK emite automaticamente por baixo (`invoke_agent`/`invoke_workflow` por
nó, `execute_tool` por tool call) sem precisar instrumentar nada a mão.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `telemetry.New(ctx, opts ...Option) (*Providers, error)` | `telemetry` | `reference/adk-go/telemetry/telemetry.go` |
| `Providers.SetGlobalOtelProviders()`, `Providers.Shutdown(ctx)` | `telemetry` | `reference/adk-go/telemetry/telemetry.go` |
| `WithOtelToCloud`, `WithSpanProcessors`, `WithTracerProvider` | `telemetry` | `reference/adk-go/telemetry/config.go` |

- Os nomes de span (`invoke_agent`, `invoke_workflow`, `execute_tool`) não
  são constantes exportadas — vivem no pacote interno `internal/telemetry` —
  mas são o texto literal que aparece no exportador/console, e é isso que
  se procura ao ler um trace.
- `agent/workflowagent.New` marca o agente resultante para que a telemetria
  emita `invoke_workflow <name>` em vez de `invoke_agent <name>` nos spans
  desse nó — útil para diferenciar, num trace de grafo dentro de grafo,
  onde um `LlmAgent` comum termina e um sub-grafo começa.
- `Shutdown(ctx)` precisa rodar antes do processo sair (tipicamente num
  `defer`) para os exporters fazerem flush do que ainda está em buffer —
  sem isso, os últimos spans de uma execução curta podem nunca ser
  exportados.

## Próximo lab

[Lab 19 — Capstone SRE](../19-capstone-sre/README.md)
