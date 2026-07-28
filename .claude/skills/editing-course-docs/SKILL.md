---
name: editing-course-docs
description: Regras de autoria do material do curso adk-go-labs, que é publicado como site MkDocs no GitHub Pages. Use ao editar qualquer README de lab, o índice do site, o mkdocs.yml ou o README raiz — cobre as oito seções obrigatórias de um README de lab, o formato de citação ao código-fonte do ADK, e por que um link relativo quebrado derruba o build inteiro.
---

# Editando o material do curso

Isto é sobre **autoria**, não sobre tutoria. Se o aluno está resolvendo um
exercício, a skill certa é `tutoring-labs`.

## O curso publica sozinho

O site em <https://fmnapoli.github.io/adk-go-labs/> é gerado por `mkdocs
build` a partir de `mkdocs.yml` + `docs/index.md`, e publicado na branch
`gh-pages` pelo workflow `.github/workflows/docs.yml`. Ele roda a cada push
em `main` que toque `docs/**`, `labs/**/README.md`,
`labs/**/solucao/README.md` ou `mkdocs.yml`.

**Os READMEs são a fonte de verdade.** `docs/labs/*` são **symlinks** para
`labs/*` (confira com `ls -la docs/`) — não existe conteúdo duplicado para
manter sincronizado. Editar `labs/NN-nome/README.md` já é editar o que o
site publica.

## O build é `--strict`: link quebrado falha tudo

O workflow roda `mkdocs build --strict`. Um link relativo quebrado — para
outro lab, para um arquivo `.go`, para uma âncora — **falha o build
inteiro**, não gera só um aviso. Rode `mkdocs build --strict` localmente
antes de considerar qualquer edição de README terminada.

## Citações ao ADK: URL absoluta pinada, sempre

Use `https://github.com/google/adk-go/blob/v2.1.0/...`, **nunca** um caminho
relativo para dentro de `reference/`.

`reference/` está no `.gitignore` — é um clone local recriado por `make
setup`. Um link tipo
`` [`llmagent.go:241`](../../reference/adk-go/agent/llmagent/llmagent.go#L241) ``
resolve certo neste clone e quebra em todo o resto: no GitHub (a pasta nunca
é commitada) e no site (o CI roda sem `reference/`). A URL absoluta pinada
em `v2.1.0` é a única forma que funciona nos três lugares ao mesmo tempo.

O mesmo vale para links a diretórios do próprio repo: apontar para a árvore
do GitHub (`https://github.com/fmnapoli/adk-go-labs/tree/main/...`), porque
o MkDocs não publica diretórios sem `README.md` como páginas.

## As oito seções de um README de lab

Nesta ordem, sem exceção: **Objetivo**, **Conceitos** (tabela símbolo →
arquivo de referência), **Teoria**, **Passo a passo**, **Exercícios**,
**Critérios de sucesso**, **Troubleshooting**, **Próximo lab**.

Todos os 20 labs (00–19) já estão implementados com as oito completas e
quatro exercícios cada. A partir do Lab 07, todo lab tem pelo menos um
exercício quebrado de propósito (o 02 e o 06 também têm).

## O que não fazer ao editar

- **Não refatore labs anteriores "de passagem".** A progressão é didática,
  não técnica: um lab anterior "melhorado" quebra a comparação que o lab
  atual depende dele fazer.
- **Um conceito novo por lab.** Resista a "aproveitar" e ensinar dois.
- **Não use API que um lab anterior ainda não ensinou**, mesmo que seja a
  forma mais correta de resolver o problema atual.
- **Não adicione página ao site sem acrescentar ao `nav`** do `mkdocs.yml` —
  o `nav` é explícito, não gerado.
