# Lab 12 — Hybrid search, reranking e avaliação

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Evoluir o retrieval ingênuo do Lab 05 para hybrid search: fundir busca densa
(embeddings) e esparsa (BM25/keyword) via fusão RRF (Reciprocal Rank Fusion)
usando a Query API do Qdrant, e adicionar uma etapa de reranking por LLM
sobre os candidatos fundidos. A parte que faz este lab valer a pena é a
avaliação: montar um golden set de perguntas com respostas esperadas
conhecidas e medir hit rate@k e MRR (Mean Reciprocal Rank) em três
configurações — só denso, híbrido sem rerank, híbrido com rerank — para que
a conclusão sobre qual vale o custo extra venha dos números medidos, não de
achismo.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `functiontool.New` (reexposição do `Retriever` do Lab 05, agora híbrido) | `tool/functiontool` | `reference/adk-go/tool/functiontool/function.go` |
| Qdrant Query API (fusão RRF, `prefetch` denso+esparso) | biblioteca externa | não faz parte do `reference/adk-go`; ver docs oficiais do Qdrant |

- O ADK não entra nesta conta: nada aqui é um símbolo novo do SDK — o
  `Retriever` do Lab 05 continua sendo a única superfície exposta ao agente;
  o que muda é a implementação por trás dele.
- Hit rate@k mede se a resposta certa apareceu entre os top-k; MRR pesa
  *onde* ela apareceu — as duas métricas juntas evitam otimizar para "top-1
  perfeito" às custas de recall.
- Reranking por LLM tem custo (uma chamada extra, latência) que só se
  justifica se o golden set mostrar ganho de hit rate@k que compense — é
  exatamente essa comparação que o lab pede para rodar, não para assumir.

## Próximo lab

[Lab 13 — RAG agêntico como grafo](../13-rag-agentico-grafo/README.md)
