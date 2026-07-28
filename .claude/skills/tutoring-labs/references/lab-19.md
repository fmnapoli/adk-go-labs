# Lab 19 — Capstone SRE

Diretório: `labs/19-capstone-sre/` · README: `labs/19-capstone-sre/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Por que `ctx.Session().State()` — a mecânica que o Lab 13 usa para o loop de retry — não é segura para um dado que precisa sobreviver a um checkpoint HITL entre dois turnos, e por que a correção foi trocar para re-entry em vez de tentar consertar a persistência do estado?"
2. "Por que os investigadores de runbook NÃO entram no mesmo fan-out que os investigadores de métricas e deploys?"
3. "O que fecha 'o ciclo' neste lab, literalmente — que dado sai do pipeline e volta a ser uma entrada possível da PRÓXIMA execução?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/19-capstone-sre/solucao/`.
