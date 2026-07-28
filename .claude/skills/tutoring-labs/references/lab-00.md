# Lab 00 — Setup e quickstart

Diretório: `labs/00-setup/` · README: `labs/00-setup/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Qual linha decide *o que* o agente é e qual decide *como* ele é servido?"
2. "Por que `NewModel` não falha com um nome de modelo inexistente?"

## Exercício quebrado de propósito

Este lab não tem. Os quatro exercícios são construtivos.

## Divergências de API que mordem aqui

- `geminiModelVersionRegex` (`^gemini-(\d+(\.\d+)?)`) não casa o alias `gemini-flash-latest` — `IsGemini2OrAbove` fica `false` para ele mesmo em Vertex AI.
- O modelo alucina o pacote do launcher com frequência. Isso é conteúdo do lab, não defeito: nenhum dos 4 critérios de sucesso exige exatidão factual.
