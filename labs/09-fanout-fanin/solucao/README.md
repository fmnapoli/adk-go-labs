# Soluções — Lab 09

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — quarto investigador | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — fan-out sem `JoinNode`, quantas vezes o consolidador roda | [`exercicio-2-sem-join/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/09-fanout-fanin/solucao/exercicio-2-sem-join) |
| 3 — `merge` dependente da ordem, saída variando entre execuções | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 4 — `WithMaxConcurrency(1)` vs `(3)`, evidência real de tempo | Diagnóstico via `TestFanOut_MaxConcurrencyTiming`, ver `../README.md` (sem diretório próprio) |

Os exercícios 1, 3 e 4 são de diagnóstico/edição pequena sem um "programa
certo" à parte — a seção Exercícios do README do lab já traz o
raciocínio e, para o 4, um teste (`../investigators_test.go`) que já
produz a evidência.

## Exercício 2 — fan-out sem `JoinNode`

### O que existe

[`exercicio-2-sem-join/main.go`](exercicio-2-sem-join/main.go) é uma cópia
standalone do grafo do lab, com o `join` removido de propósito: as três
arestas de saída de `metrics`/`deploys`/`dependencies` apontam direto para
`consolidate`, sem `workflow.NewJoinNode` no meio.

```
Start → dispatch ─┬─> metrics      ──┐
                   ├─> deploys      ──┼─> consolidate   (sem join!)
                   └─> dependencies ──┘
```

### Pergunta do exercício

Quantas vezes `consolidate` roda? Com o quê, em cada vez?

### A resposta óbvia — e por que ela está errada

Olhando só para `workflow/scheduler.go:988-996` (`appendSuccessor`), a
suposição razoável é: um alvo que não é `*JoinNode` é agendado uma vez por
predecessor concluído, sem acumulação — então `consolidate` deveria rodar
3 vezes, cada vez com um `Finding` só (nunca os três juntos).

Rodando de verdade, essa suposição nunca chega a ser testada, porque o
motor rejeita o grafo antes de qualquer nó rodar:

```bash
go run ./labs/09-fanout-fanin/solucao/exercicio-2-sem-join console
```

```
2026/07/28 01:42:12 workflowagent.New falhou: non-JoinNode fan-in is not yet supported: node "consolidate" has 3 unconditional incoming edges; use a JoinNode to converge branches
exit status 1
```

`consolidate` roda **zero** vezes. Não há `Agent -> ` nenhum no console —
o processo termina com `exit status 1` antes do launcher sequer existir.
`dispatch` também não roda; nem os três investigadores. A construção falha
como um todo.

### Onde isso está validado no motor

`validateFanIn` (`reference/adk-go/workflow/validation.go:369-386`)
percorre todo nó que não é `*JoinNode` no grafo e conta suas arestas de
entrada **incondicionais** (`Route == nil`):

```go
func validateFanIn(workflow *graph) error {
	for node, edges := range workflow.predecessors {
		if _, isJoin := node.(*JoinNode); isJoin {
			continue
		}
		unconditional := 0
		for _, edge := range edges {
			if edge.Route == nil {
				unconditional++
			}
		}
		if unconditional > 1 {
			return fmt.Errorf("%w: node %q has %d unconditional incoming edges; "+
				"use a JoinNode to converge branches", ErrUnsupportedFanIn, node.Name(), unconditional)
		}
	}
	return nil
}
```

`ErrUnsupportedFanIn` (`validation.go:61-65`) documenta o motivo: um nó
assim "would be activated once per predecessor, which the scheduler does
not yet serialize safely." Não é uma opinião de design sobre qual
semântica seria "certa" — é uma limitação real do scheduler hoje (as
ativações concorrentes do mesmo nome de nó misturariam outputs e cancel
funcs entre si), então o motor prefere recusar a construção com um erro
nomeado e acionável a deixar esse estado indefinido acontecer em
produção. `workflow.New` chama `validateFanIn` como parte de
`validateWorkflow`, então tanto `workflow.New` direto quanto
`workflowagent.New` (que chama `workflow.New` por baixo) recusam esse
grafo do mesmo jeito.

### Contraste com o Exercício 2 do Lab 08

Lab 08's `solucao/exercicio-2-sem-default` remove uma aresta e o
`Default` — o grafo constrói sem reclamar, e uma entrada sem rota casada
faz o grafo terminar **silenciosamente**, sem erro nenhum
(`workflow/scheduler.go:906-909` documenta isso como decisão deliberada,
não um erro). Este exercício é o oposto exato: um erro **alto e
imediato**, na construção, antes de qualquer execução. Duas formas bem
diferentes de "esqueci uma peça do grafo" — uma silenciosa em runtime,
outra ruidosa em build time — nos dois labs seguidos de propósito.

### Como consertar

Substituir as três arestas por um `workflow.NewJoinNode` e
`AddFanIn(joinNode, metricsNode, deploysNode, dependenciesNode)` —
exatamente o que [`../../main.go`](../main.go) faz. `join_node.go:27-31`
é o texto que diferencia os dois: um `JoinNode` "is activated exactly
once, after every predecessor declared by the graph edges has completed"
— é a única forma que o motor aceita para convergir mais de um
predecessor incondicional no mesmo nó.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/09-fanout-fanin/... && go vet ./labs/09-fanout-fanin/...
```
```
(sem output — build e vet limpos)
```
