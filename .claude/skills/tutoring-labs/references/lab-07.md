# Lab 07 — Graph workflow básico

Diretório: `labs/07-graph-basico/` · README: `labs/07-graph-basico/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "O que significa 'um grafo é um agente' na prática — o que `workflowagent.New` devolve, e por que isso é o que permite usar um grafo como sub-agente de outro agente sem tratamento especial?"
2. "Por que um nó cujo output não bate com o input do próximo nó compila e constrói o grafo sem erro nenhum, e só quebra na primeira execução?"

## Exercício quebrado de propósito

**Exercício 3.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/07-graph-basico/solucao/`.

## Divergências de API que mordem aqui

- **Não existe tipo `Graph` exportado.** `workflowagent.Config.Edges` é `[]workflow.Edge` puro; `graph.go` só define o tipo interno não-exportado `graph`.
