# Lab 10 — Dynamic nodes

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Sair do grafo estático (Labs 07–09, onde as edges são fixas em tempo de
compilação) para orquestração em Go puro com `workflow.NewDynamicNode` e
`workflow.RunNode[OUT]`, para os casos em que o "grafo" só é conhecido em
runtime — por exemplo, quantos investigadores rodar depende de quantos
serviços um incidente afetou, número que só existe depois de uma consulta.
Dentro de um `DynamicNode`, `RunNode` dispara filhos programaticamente, e as
opções `WithRunID`, `WithUseSubBranch` e `WithIsolationScope` controlam como
cada execução dinâmica se identifica e se isola das outras — o mesmo
problema de isolamento do Lab 09, mas resolvido em código em vez de em edges
declaradas.

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `NewDynamicNode[IN, OUT any](name, fn, cfg)` | `workflow` | `reference/adk-go/workflow/dynamic_node.go` |
| `RunNode[OUT any](ctx, child, input, opts ...RunNodeOption)` | `workflow` | `reference/adk-go/workflow/run_node.go` |
| `WithRunID(id string)` | `workflow` | `reference/adk-go/workflow/run_node.go` |
| `WithUseSubBranch()` | `workflow` | `reference/adk-go/workflow/run_node.go` |
| `WithIsolationScope(scope string)` | `workflow` | `reference/adk-go/workflow/run_node.go` |

- `DynamicFn[IN, OUT]` é uma função Go comum que roda dentro do nó e decide,
  em código, quais filhos chamar e quantas vezes — o grafo "visto de fora"
  tem um nó só; a ramificação real acontece dentro dele.
- `RunNode` é como se chama um `Node` qualquer (inclusive outro grafo,
  lembrando o Lab 07) de dentro de código imperativo, fora do mecanismo de
  edges.
- `WithRunID` fixa um identificador estável em vez do contador
  auto-gerado — necessário quando o dynamic node precisa ser determinístico
  entre re-execuções (retry, resume).
- `WithUseSubBranch` deriva um branch filho automaticamente (mesmo
  mecanismo do Lab 09); `WithIsolationScope` tagueia a execução e seus
  eventos com um escopo explícito quando o branch sozinho não basta.

## Próximo lab

[Lab 11 — Human-in-the-loop](../11-human-in-the-loop/README.md)
