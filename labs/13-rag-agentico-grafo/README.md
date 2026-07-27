# Lab 13 — RAG agêntico como grafo

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Montar corrective/self-RAG usando só as primitivas do Módulo 4: query
rewriting (`NewFunctionNode`) → retrieval (o `Retriever` dos Labs 05/12) →
um grader que avalia os chunks recuperados e emite uma rota (`StringRoute`)
→ uma edge de volta para o rewriting se a rota for "insuficiente", fechando
um loop com limite de iterações contado em `session.State`, e uma
`Default` de fallback para não travar se o grader nunca ficar satisfeito.
A implementação em si fica para depois: este lab também cobre, só na
teoria por enquanto, GraphRAG, contextual retrieval e multi-query — o
suficiente para reconhecer esses padrões quando aparecerem, mesmo sem
implementá-los aqui.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `NewFunctionNode`, `AddRoute`/`AddRoutes` | `workflow` | `reference/adk-go/workflow/function_node.go`, `reference/adk-go/workflow/edgebuilder.go` |
| `StringRoute`, `Default` | `workflow` | `reference/adk-go/workflow/workflow.go` |
| `NodeConfig.RetryConfig` (limite de iterações do loop) | `workflow` | `reference/adk-go/workflow/config.go` |

- O "loop com limite de iterações" não é uma primitiva própria do
  ADK — é uma edge de um nó de volta para si mesmo (ou para um nó anterior)
  guardada por `StringRoute`, com o contador de tentativas vivendo no
  input/output do próprio `FunctionNode`, não num campo do framework.
- `Default` fecha o loop com segurança: sem uma rota de fallback, um grafo
  onde o grader nunca aprova o resultado trava esperando uma rota que nunca
  vem.
- GraphRAG (grafos de conhecimento como índice), contextual retrieval
  (prefixar chunks com contexto do documento antes de embeddar) e
  multi-query (gerar variações da pergunta e fundir os resultados) entram
  como teoria — este lab não implementa nenhum dos três, só localiza onde
  cada um encaixaria no grafo acima.

## Próximo lab

[Lab 14 — Resiliência e reflexão](../14-resiliencia-reflexao/README.md)
