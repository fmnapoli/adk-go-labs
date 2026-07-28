# Lab 03 — Sessions e estado

Diretório: `labs/03-sessions-estado/` · README: `labs/03-sessions-estado/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "O que exatamente é gravado quando `ctx.State().Set` roda — o valor ou um delta, e onde esse delta fica pendurado até o turno acabar?"
2. "Por que o mesmo `incidents_seen` volta como `[]string` do `InMemoryService` e como `[]any` do `session/database`?"
3. "Por que trocar `InMemoryService` por `database.NewSessionService` não exige mudar nada no agente, só na linha que constrói o `session.Service`?"

## Exercício quebrado de propósito

Este lab não tem. Os quatro exercícios são construtivos.

## Divergências de API que mordem aqui

- `session/inmemory` **não é pacote importável**. O construtor é `session.InMemoryService()`, em `session/service.go`.
- `session/database` **não é "o backend SQLite"** — é genérico sobre `gorm.Dialector`.
