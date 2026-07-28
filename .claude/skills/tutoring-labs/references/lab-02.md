# Lab 02 — Instructions e structured output

Diretório: `labs/02-instructions-output/` · README: `labs/02-instructions-output/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Dado um agente com `OutputSchema` e tools rodando contra a Gemini API, o que exatamente vai no request?"
2. "Se funciona, por que separar em dois agentes?"

## Exercício quebrado de propósito

**Exercício 2.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/02-instructions-output/solucao/`.

## Divergências de API que mordem aqui

- O comentário de `llmagent.Config.OutputSchema` ("cannot use any tools") é **contradito** pela implementação: `internal/llminternal/outputschema_processor.go` injeta a tool sintética `set_model_response`. O lab ensina o comportamento real, não o comentário.
- Sub-agentes `ModeSingleTurn` **não** são alcançados via `transfer_to_agent` — o ADK os instala como tools comuns.
