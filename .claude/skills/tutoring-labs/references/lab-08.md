# Lab 08 — Routing

Diretório: `labs/08-routing/` · README: `labs/08-routing/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Quem decide 'qual rota seguir' e quem decide 'o que essa decisão significa' — o nó classificador ou o grafo? Por que separar os dois é o ponto do lab?"
2. "O que acontece quando nenhuma rota casa e não há `Default`?"
3. "Por que `Default` nunca dispara no modo determinístico deste lab, mas dispara de verdade no modo LLM?"

## Exercício quebrado de propósito

**Exercício 2.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/08-routing/solucao/`.

## Divergências de API que mordem aqui

- `StringRoute`/`IntRoute`/`BoolRoute`/`MultiRoute[T]`/`Default` e a interface `Route` moram em `workflow/workflow.go`, **não** em `edgebuilder.go`. Os três primeiros são **tipos**, não funções; `Default` é `var Default Route`.
- `EdgeBuilder.AddRoutes(from, map[string]Node)` só constrói `StringRoute`. Para os outros é `AddRoute` (singular), aresta por aresta.
