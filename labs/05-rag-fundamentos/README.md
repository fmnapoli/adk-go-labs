# Lab 05 — RAG fundamentos (Qdrant)

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Entender, batendo de frente com o código, que o ADK Go não abstrai vector
store: não existe um pacote `rag` no SDK, nenhum `Retriever` embutido, nada
equivalente ao que outros frameworks chamam de "RAG integration". Este lab
constrói chunking, geração de embeddings, ingestão e retrieval à mão contra
um Qdrant local, expõe a busca ao modelo como uma tool comum via
`tool/functiontool.New` — atrás de uma interface `Retriever` que é do lab,
não do ADK — e fecha provando a agnosticidade real dessa escolha:
reimplementar o mesmo `Retriever` sobre pgvector sem mudar uma linha do
agente que o consome.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `Tool` (interface: `Name`/`Description`/`IsLongRunning`) | `tool` | `reference/adk-go/tool/tool.go` |
| `functiontool.New[TArgs, TResults]` | `tool/functiontool` | `reference/adk-go/tool/functiontool/function.go` |
| `functiontool.Config` | `tool/functiontool` | `reference/adk-go/tool/functiontool/function.go` |
| Qdrant Query API (busca vetorial) | biblioteca externa | não faz parte do `reference/adk-go`; ver docs oficiais do Qdrant |

- Toda a superfície ADK deste lab é uma única função: `functiontool.New`. O
  resto — cliente Qdrant, chunking, embeddings — é código de aplicação, não
  do framework.
- `Retriever` é uma interface que o lab define (`Search(ctx, query string) ([]Chunk, error)`
  ou equivalente), não um símbolo do ADK — o objetivo é a tool depender da
  interface, não do cliente concreto do Qdrant.
- A prova de agnosticidade é literal: trocar a implementação de `Retriever`
  por uma versão pgvector e rodar o mesmo agente sem tocar na declaração da
  tool.

## Próximo lab

[Lab 06 — Workflow agents clássicos](../06-workflow-agents/README.md)
