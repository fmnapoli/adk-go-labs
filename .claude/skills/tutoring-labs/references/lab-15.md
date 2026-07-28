# Lab 15 — Guardrails

Diretório: `labs/15-guardrails/` · README: `labs/15-guardrails/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Por que o exercício quebrado (guardrail só em `Instruction`) não é o modelo 'desobedecendo' quando falha — o que ele revela sobre a diferença entre 'o modelo trapaceia' e 'a frase nunca cobriu aquele caso'?"
2. "Entre callback de agente e plugin, qual dos dois vê a chamada de modelo do agente ROOT antes de qualquer delegação — e por que isso importa para um guardrail de PII?"
3. "Por que `BeforeToolCallback` retornando um resultado não-nulo é uma defesa mais forte que `RequireConfirmation` sozinho?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/15-guardrails/solucao/`.
