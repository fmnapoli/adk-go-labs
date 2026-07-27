# Lab 14 — Resiliência e reflexão

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Endurecer o grafo contra falha de nó: `workflow.NodeConfig.RetryConfig`
(construído a partir de `DefaultRetryConfig()` e ajustado) e `NodeConfig.Timeout`
por nó, configurados individualmente em vez de um único policy global para
todo o grafo. Entender os dois erros de resume que o scheduler pode devolver
— `ErrInvalidResumeResponse`, quando a resposta não bate com o schema
esperado, e `ErrNothingToResume`, quando nenhum nó esperando corresponde às
respostas fornecidas — e como diferenciá-los no tratamento de erro. Fechar
com o plugin `retryandreflect`, que soma retry automático de tool call com
uma mensagem de reflexão devolvida ao modelo quando uma tool falha, para que
o próximo passo do agente já venha informado do erro em vez de repetir a
mesma chamada cegamente.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `NodeConfig.RetryConfig`, `NodeConfig.Timeout` | `workflow` | `reference/adk-go/workflow/config.go` |
| `DefaultRetryConfig()` | `workflow` | `reference/adk-go/workflow/config.go` |
| `ErrInvalidResumeResponse`, `ErrNothingToResume` | `workflow` | `reference/adk-go/workflow/resume.go` |
| `retryandreflect.New(opts ...PluginOption)` | `plugin/retryandreflect` | `reference/adk-go/plugin/retryandreflect/plugin.go` |
| `WithMaxRetries`, `WithErrorIfRetryExceeded`, `WithTrackingScope` | `plugin/retryandreflect` | `reference/adk-go/plugin/retryandreflect/plugin.go` |

- `RetryConfig` é por nó, não global: `DefaultRetryConfig()` devolve uma
  cópia da política padrão que cada `NodeConfig` pode sobrescrever, então
  nós diferentes do mesmo grafo podem ter tolerância a falha diferente.
- `Timeout`, quando > 0, limita uma única ativação do nó via
  `context.WithTimeout` — não é um timeout do grafo inteiro, é por
  ativação de nó.
- `retryandreflect` opera no nível de tool call (`afterTool`/`onToolError`
  do plugin), não no nível de nó do grafo — é um mecanismo complementar ao
  `RetryConfig`, não substituto.

## Próximo lab

[Lab 15 — Guardrails](../15-guardrails/README.md)
