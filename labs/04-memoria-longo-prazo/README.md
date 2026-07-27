# Lab 04 — Memória de longo prazo

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Separar `memory.Service` de `session.Service` (Lab 03) na prática: memória é
conhecimento que atravessa sessões — o que o usuário disse na conversa de
semana passada, disponível numa conversa nova — enquanto session é o estado
de uma conversa em andamento. Ingerir sessões encerradas com
`AddSessionToMemory` e comparar as duas formas de trazer esse conhecimento
de volta ao contexto do modelo: `loadmemorytool`, uma tool que o modelo
decide chamar (e paga uma rodada extra de latência por isso), contra
`preloadmemorytool`, que busca sempre, antes de cada turno, gastando tokens
mesmo quando a memória não é relevante. O lab termina medindo esse trade-off
com números, não intuição.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `Service` (interface: `AddSessionToMemory`, `SearchMemory`) | `memory` | `reference/adk-go/memory/service.go` |
| `InMemoryService` | `memory` | `reference/adk-go/memory/inmemory.go` |
| `loadmemorytool.New` | `tool/loadmemorytool` | `reference/adk-go/tool/loadmemorytool/tool.go` |
| `preloadmemorytool.New` | `tool/preloadmemorytool` | `reference/adk-go/tool/preloadmemorytool/tool.go` |

- `memory.Service` não compartilha tipos com `session.Service`: entra uma
  `session.Session` inteira em `AddSessionToMemory`, sai um `[]memory.Entry`
  de `SearchMemory(ctx, *SearchRequest)`.
- `loadmemorytool.New()` devolve uma `tool.Tool` comum — o modelo vê a
  declaração da função e decide se e quando chamá-la.
- `preloadmemorytool.New()` não aparece como tool call nenhuma: o resultado
  da busca é injetado no prompt antes do modelo ver o turno.
- O experimento do lab: mesma pergunta, duas configurações, comparar tokens
  gastos e se a resposta muda quando a memória relevante está a três
  conversas de distância.

## Próximo lab

[Lab 05 — RAG fundamentos](../05-rag-fundamentos/README.md)
