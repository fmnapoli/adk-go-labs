# Lab 12 — Hybrid search, reranking e avaliação

Diretório: `labs/12-rag-hibrido-avaliacao/` · README: `labs/12-rag-hibrido-avaliacao/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "hit@3 e hit@5 saturam em 1.000 nas três configurações neste corpus — isso prova que hybrid search e reranking não valeram a pena? Que métrica conta a história real, e por que ela não satura aqui?"
2. "RRF funde por posição, não por score — o que isso te impede de fazer com o `Result.Score` que `HybridStore.Retrieve` devolve, e por que a fusão funciona mesmo com cosseno em `[-1,1]` de um lado e BM25 sem limite superior do outro?"
3. "No par-armadilha (`runbook-checkout-latency.md` × `runbook-postgres-connection-pool.md`), denso e híbrido já devolvem o documento certo entre os top-5 — então o que exatamente o reranker corrige, se não é 'o documento errado'?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/12-rag-hibrido-avaliacao/solucao/`.
