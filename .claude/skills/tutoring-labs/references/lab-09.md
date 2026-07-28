# Lab 09 — Fan-out/fan-in

Diretório: `labs/09-fanout-fanin/` · README: `labs/09-fanout-fanin/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Por que um fan-out sem `JoinNode` não faz o nó sucessor rodar mais de uma vez — o que realmente acontece quando você tenta construir esse grafo?"
2. "O `JoinNode.Run` recebe o quê como input, e quem monta esse valor?"
3. "`WithMaxConcurrency` é uma opção de `workflow.New` — por que `workflowagent.Config` não consegue repassá-la, e qual é o caminho alternativo?"

## Exercício quebrado de propósito

**Exercício 2.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/09-fanout-fanin/solucao/`.

## Divergências de API que mordem aqui

- `WithMaxConcurrency` mora em `workflow/workflow.go`, não em `config.go`.
