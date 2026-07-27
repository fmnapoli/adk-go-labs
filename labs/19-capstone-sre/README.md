# Lab 19 — Capstone SRE

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Montar uma mini-fleet de triagem de incidentes que exercita o módulo
inteiro num grafo só: um `LlmAgent` router classifica o incidente e despacha
por `StringRoute` (Lab 08) para um fan-out de investigadores (Lab 09),
um deles usando o retriever de hybrid search do Lab 12; um `JoinNode`
converge os achados para um grader que roteia de volta para mais
investigação ou segue em frente (Lab 13); um guardrail (Lab 15) audita a
recomendação antes de um checkpoint HITL (Lab 11) aprovar a ação; um
executor com `RetryConfig` (Lab 14) aplica a correção; e um documentador
fecha o incidente com `OutputSchema` (Lab 02) escrevendo o relato tanto em
`memory.Service.AddSessionToMemory` (Lab 04) quanto reingerindo o resumo no
Qdrant (Lab 05/12) para a próxima triagem já nascer com esse precedente
pesquisável. Não há símbolo novo aqui — o objetivo é ver as peças dos Labs
03–18 funcionando juntas sob carga de um cenário real.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `workflowagent.New(cfg Config)` (fleet inteira como um agente) | `agent/workflowagent` | `reference/adk-go/agent/workflowagent/workflow.go` |
| `memory.Service.AddSessionToMemory` | `memory` | `reference/adk-go/memory/service.go` |
| `NodeConfig.RetryConfig`, `NodeConfig.Timeout` | `workflow` | `reference/adk-go/workflow/config.go` |

- Este lab não introduz pacote novo do ADK: cada peça já foi verificada nos
  labs anteriores (ver as tabelas de Conceitos de 02, 04, 05, 08, 09, 11,
  12, 13, 14, 15). O trabalho aqui é integração, não API nova.
- O critério de sucesso não é "compila" — é o grafo sobreviver a um restart
  do processo no meio do checkpoint HITL e terminar com o incidente
  documentado, na memória e reingerido, exatamente como se não tivesse
  havido interrupção nenhuma.

## Próximo lab

Não há. A partir daqui o próximo lab é o seu sistema em produção.
