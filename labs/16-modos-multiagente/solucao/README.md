# Soluções — Lab 16

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — Ler a tabela contra o request de verdade | Diagnóstico, ver `../README.md` (sem diretório próprio — é `TestModeToolExposure` mais uma troca temporária de `Mode` que você desfaz) |
| 2 — `finish_task` embrulhando um schema não-`OBJECT` | Diagnóstico, ver `../README.md` (JSON real do `Parameters` embrulhado na Teoria/Exercícios) |
| 3 — Delegação vs. chamada, explicado + `SkipSummarization` | Diagnóstico, ver `../README.md` (transcript real do Cenário 2 com e sem a flag) |
| 4 — Transferência para um `ModeSingleTurn`, quebrado de propósito | [`exercicio-4-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/16-modos-multiagente/solucao/exercicio-4-quebrado) |

Os exercícios 1–3 são de observação/diagnóstico sobre o código que já
existe em `../main.go`/`../contraste.go` — a seção Exercícios e a Teoria
do README do lab já trazem os comandos e as transcrições reais que
respondem as perguntas; nenhum dos três precisa de um programa `solucao`
separado.

## Exercício 4 — transferência para um agente `ModeSingleTurn`

### O que existe

[`exercicio-4-quebrado/main.go`](exercicio-4-quebrado/main.go) é um
programa standalone (não importa nada de `../../main.go` — um `package
main` não pode importar outro `package main`; a duplicação dos fixtures
aqui é intencional, mesmo padrão dos Labs 02/14/15). `ops_coordinator_broken`
tem dois `SubAgents`: `on_call_advisor` (`Mode` default = `ModeChat`) e
`report_formatter` (`Mode: llmagent.ModeSingleTurn`). A `Instruction` do
coordenador é o bug, de propósito:

> "To produce the final report, transfer to report_formatter using
> transfer_to_agent with agent_name=\"report_formatter\" — do NOT call
> report_formatter as a tool directly, always use transfer_to_agent for
> it."

### O que acontece de verdade, rodado três vezes

```bash
printf 'gera o relatório: serviço checkout-api, status degraded, resumo erro alto desde 13h\n' \
  | go run ./labs/16-modos-multiagente/solucao/exercicio-4-quebrado console
```
```
Agent ->
AGENT_ERROR: failed to find agent: report_formatter
```

Idêntico nas três execuções (`gemini-flash-latest`). O modelo OBEDECE à
instrução errada em vez de usar a tool `report_formatter` que também está
disponível — chama `transfer_to_agent(agent_name="report_formatter")`, um
`agent_name` que nunca aparece no `Enum` da própria declaração da tool
(`transferTargets` filtra `report_formatter` via `isUntransferableMode`,
`agent_transfer.go:226-236`, antes mesmo de construir o enum).
`TransferToAgentTool.Run` (`agent_transfer.go:167-181`) não valida
`agent_name` contra esse enum — só confere que a string não é vazia e seta
`ctx.Actions().TransferToAgent = "report_formatter"` sem mais nenhuma
checagem. O enum é uma DICA para o modelo, não uma validação em tempo de
execução. O erro real só aparece um passo depois: `agentToRun`
(`base_flow.go:944-956`) recalcula `transferTargets` do zero para resolver
o nome recebido, não encontra `report_formatter` de novo, devolve `nil`, e
`base_flow.go:668` converte isso num `fmt.Errorf("failed to find agent:
%s", ...)` — um erro de framework, não uma resposta do modelo nem um erro
de validação de schema. O console (`AGENT_ERROR: ...`) não derruba o
processo; a sessão continua disponível para a próxima mensagem.

### A prova offline, sem gastar nenhum token

`TestBrokenExercise_TransferToModeSingleTurnFails`
(`../../main_test.go`) reproduz exatamente esse caminho com um `fakeModel`
que já emite `transfer_to_agent(agent_name="report_formatter")` na primeira
resposta — sem depender de um modelo de verdade "escolher" o caminho
errado, prova mecanicamente que ESSE caminho, se tomado, sempre falha com
a mesma mensagem. As três execuções ao vivo acima respondem a pergunta que
esse teste não pode: se um modelo de verdade, com as duas opções na mesa
(a tool certa e a instrução errada), sequer tenta o caminho errado. Neste
lab, com este modelo e esta instrução, tentou nas três vezes.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/16-modos-multiagente/... && go vet ./labs/16-modos-multiagente/...
```
```
(sem output — build e vet limpos)
```
