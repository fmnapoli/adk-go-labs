# Lab 06 — Workflow agents clássicos

Diretório: `labs/06-workflow-agents/` · README: `labs/06-workflow-agents/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Por que nenhuma das três formas de `agent/workflowagents` (sequential/parallel/loop) consegue expressar um `if`?"
2. "Em `parallelagent`, por que um sub-agente nunca vê o que outro acabou de escrever no `session.State` via `OutputKey`, mesmo os dois rodando 'ao mesmo tempo'?"
3. "Com 3 sub-agentes e `MaxIterations: 3`, por que o `loopagent` pode chegar a 9 chamadas de modelo, não 3?"

## Exercício quebrado de propósito

**Exercício 3.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/06-workflow-agents/solucao/`.

## Divergências de API que mordem aqui

- `agent/workflowagent` (singular, envelopa `[]workflow.Edge`) e `agent/workflowagents` (plural, sequential/parallel/loop) são pacotes **diferentes**, ambos reais.
