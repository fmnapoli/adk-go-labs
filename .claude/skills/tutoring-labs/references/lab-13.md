# Lab 13 — RAG agêntico como grafo

Diretório: `labs/13-rag-agentico-grafo/` · README: `labs/13-rag-agentico-grafo/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Por que o nó `grade` não pode devolver a query nem os chunks recuperados no `Event.Output`, e de onde o nó `route` tira esses dois valores?"
2. "A chave de `session.State` do contador de iteração inclui `ctx.InvocationID()` em vez de ser fixa com prefixo `temp:` — que comportamento real de `trimTempDeltaState` isso evita?"
3. "`retry` e `rewrite` reagem de formas diferentes a uma evidência insuficiente — qual muda o `topK` e qual muda a query, e por que um corretor que só soubesse fazer um dos dois erraria metade dos casos?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/13-rag-agentico-grafo/solucao/`.
