# Soluções — Lab 17

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — `tool.FilterToolset` escondendo uma tool | Diagnóstico, ver `../README.md` (sem diretório próprio — é uma linha em volta do `tool.Toolset` que você desfaz) |
| 2 — A descrição do servidor chega verbatim | Diagnóstico, ver `../README.md` (edite `Description` em `../mcpserver.go`, rode o teste, desfaça) |
| 3 — Troque `protectedService` | Diagnóstico, ver `../README.md` (edite a constante em `../main.go`, rode o teste, desfaça) |
| 4 — Servidor MCP mal-comportado, dois modos | [`exercicio-4-quebrado-mcp-server/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server) |

Os exercícios 1-3 editam temporariamente `../main.go`/`../mcpserver.go` e
rodam a suíte de testes já existente (`../main_test.go`) para observar o
efeito — nenhum dos três precisa de um programa `solucao` separado, e a
seção Exercícios do README do lab já traz os comandos e a saída real de
cada um.

## Exercício 4 — servidor MCP mal-comportado

[`exercicio-4-quebrado-mcp-server/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server) é um
programa standalone (não importa nada de `../../main.go` nem de
`../mcpserver.go` — um `package main` não pode importar outro `package
main`; a duplicação dos fixtures aqui é intencional, mesmo padrão dos Labs
02/14/15/16). Dois modos, selecionados por `ADK_LAB17_BROKEN_MODE`
("badschema", default, ou "crash") — o que cada um faz, onde exatamente
falha, e as transcrições reais de cada execução estão em `../README.md`,
Exercícios item 4.
