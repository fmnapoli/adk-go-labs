# Lab 08 — Routing

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Introduzir despacho condicional no grafo: um nó tem várias edges de saída,
cada uma guardada por uma `workflow.Route`, e só a edge cujo `Route.Matches`
bate com o resultado do nó é seguida. O padrão central é LLM-as-router — um
`LlmAgent` (tipicamente em `ModeSingleTurn`) que só classifica a entrada, sem
executar a ação — e o grafo em volta dele decide deterministicamente qual
caminho seguir a partir dessa classificação. Isso separa "decidir" (o
modelo, caro e não determinístico) de "executar a decisão" (o grafo, barato
e auditável).

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `Route` (interface), `StringRoute`, `IntRoute`, `BoolRoute`, `Default` | `workflow` | `reference/adk-go/workflow/workflow.go` |
| `EdgeBuilder.AddRoute(from, to, route)` | `workflow` | `reference/adk-go/workflow/edgebuilder.go` |
| `EdgeBuilder.AddRoutes(from, routes map[string]Node)` | `workflow` | `reference/adk-go/workflow/edgebuilder.go` |

- `AddRoutes` é açúcar só para `StringRoute`: as chaves do `map[string]Node`
  viram `StringRoute(chave)` por baixo. Para rotear por `IntRoute` ou
  `BoolRoute`, usa-se `AddRoute` diretamente, uma edge por vez.
- `Default` é uma `Route` especial (`var Default Route = &defaultRoute{}`)
  que casa quando nenhuma outra rota da mesma origem bateu — o fallback
  explícito que evita um grafo travado sem edge de saída válida.
- O valor que a `Route` compara vem de `session.Event.Routes`, populado pelo
  nó que acabou de rodar — normalmente o `LlmAgent` classificador emitindo
  a categoria escolhida.

## Próximo lab

[Lab 09 — Fan-out/fan-in](../09-fanout-fanin/README.md)
