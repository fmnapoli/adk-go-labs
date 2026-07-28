# Lab 14 — Resiliência e reflexão

Diretório: `labs/14-resiliencia-reflexao/` · README: `labs/14-resiliencia-reflexao/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Qual a diferença estrutural entre o que `NodeConfig.RetryConfig` faz quando um nó falha e o que `retryandreflect` faz quando uma tool falha — quem 'sabe' que uma tentativa anterior deu errado em cada caso?"
2. "Por que usar `DefaultRetryConfig()` sem sobrescrever `ShouldRetry` é perigoso sobre um erro permanente — o que `MaxAttempts` decide e o que ele não decide?"
3. "Um nó com `RetryConfig` reexecuta a MESMA função do zero a cada tentativa — o que isso implica para um nó com efeito colateral, e quais são as duas formas independentes de corrigir isso?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/14-resiliencia-reflexao/solucao/`.
