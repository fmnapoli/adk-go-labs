# Soluções — Lab 10

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — fan-out dinâmico sobre lista de tamanho variável | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — `WithIsolationScope` e o histórico visível | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 3 — o mesmo nó filho duas vezes sem `WithRunID` | [`exercicio-3-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/10-dynamic-nodes/solucao/exercicio-3-quebrado) |
| 4 — Lab 08 como dynamic node | Diagnóstico, ver `../README.md` (sem diretório próprio) |

Os exercícios 1, 2 e 4 são de diagnóstico/edição pequena sem um "programa
certo" à parte — a seção Exercícios do README do lab já traz o raciocínio.

## Exercício 3 — o mesmo nó filho duas vezes sem `WithRunID`

### O que existe

[`exercicio-3-quebrado/main.go`](exercicio-3-quebrado/main.go) é um
programa standalone (não reusa `plan.go` — cada solução deste lab roda
independente, duplicação intencional, mesma convenção dos Labs 07-09) com
um único dynamic node, `responder`, e um único filho, `restart`:

```go
responder := workflow.NewDynamicNode[string, string]("responder",
    func(ctx agent.Context, service string, _ func(*session.Event) error) (string, error) {
        act := atomic.AddInt32(&activation, 1)
        out, err := workflow.RunNode[string](ctx, restartNode, service) // sem WithRunID
        ...
        if act == 1 {
            return "", fmt.Errorf("simulated transient failure on activation #1")
        }
        return fmt.Sprintf("... activated %d ... executed for real %d ...", act, restartReal), nil
    },
    workflow.NodeConfig{RetryConfig: &workflow.RetryConfig{MaxAttempts: 2, ...}},
)
```

`restartNode` incrementa um contador atômico (`restartReal`) só quando o
corpo realmente executa — nunca num cache hit do
`dynamicSubScheduler`. `activation` conta quantas vezes o CORPO do
dynamic node rodou nesta invocation. `RetryConfig{MaxAttempts: 2}` força
exatamente duas ativações: a primeira sempre devolve um erro simulado
(imitando "algum outro passo do playbook real falhou de forma
transitória"), o que faz o motor chamar `Run()` de novo.

### Pergunta do exercício

Rode o mesmo nó filho (`restart`) duas vezes sem `workflow.WithRunID`. O
que colide, e o que se observa?

### A resposta ingênua — e por que ela está incompleta

A suposição natural é "a segunda chamada bate na primeira: mesmo runID,
erro, ou dado sobrescrito". Rodando de verdade **dentro de uma só
ativação** do dynamic node (chamar `RunNode(mesmoNó, ...)` duas vezes
seguidas, sem retry, sem HITL), essa suposição está **errada** — nada
colide.
[`dynamicSubScheduler.resolveRunID`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_scheduler.go#L457-L468)
mantém um contador automático por nome de filho (`runCountByChild`),
incrementado sob mutex a cada chamada: a primeira chamada recebe runID
`"1"`, a segunda `"2"` — `childPath` `"responder/restart@1"` e
`"responder/restart@2"`, dois eventos distintos, zero colisão. O
`../../main.go` deste lab prova isso na prática: `checkNode` roda duas
vezes por plano de outage, e
`TestGraph_WithRunID_SameChildTwiceDistinctIdentity`
(`../../plan_test.go`) confirma dois `NodeInfo.Path` diferentes — mesmo
sem depender do `RunTag` explícito, o contador automático já garantiria
essa unicidade.

### Onde a colisão acontece de verdade

A colisão real está em "a MESMA posição (mesmo nome de filho, MESMA
contagem de chamada) aparecer em DUAS ativações diferentes do dynamic
node, dentro da mesma invocation" — o caso deste exercício:
`RetryConfig` faz o motor chamar `Run()` do dynamic node de novo, do
zero, quando o corpo falha.
[`(*dynamicNode).Run`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_node.go#L100-L109)
cria um `dynamicSubScheduler` **novo** a cada chamada — o contador volta
a zero.
[`rehydrateCache`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_scheduler.go#L160-L182),
porém, escaneia o histórico da MESMA `invocation_id` e repovoa o cache de
resultados por `childPath`. Sem `WithRunID`, a segunda ativação recebe de
novo runID `"1"` para `restart` — o MESMO `childPath` que a primeira
ativação já preencheu com sucesso — e
[`dynamic_scheduler.go:251-254`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_scheduler.go#L251-L254)
("Cached (WithRunID replay): the child already ran") devolve o valor
antigo sem rodar `restartNode` de novo.

### Rodando de verdade

```bash
echo "auth-gateway" | go run ./labs/10-dynamic-nodes/solucao/exercicio-3-quebrado console
```

Saída real observada (stdout — o texto que o `Agent ->` mostra):

```
User -> 
Agent -> activation #1: RunNode(restart) fix=false devolveu "restart real-execution #1 for auth-gateway"
activation #2: RunNode(restart) fix=false devolveu "restart real-execution #1 for auth-gateway"
BROKEN: dynamic node activated 2 time(s) this invocation, "restart" only executed for real 1 time(s) — restart real-execution #1 for auth-gateway
User -> 
EOF detected, exiting...
```

(As duas primeiras linhas depois de `Agent ->` são, na verdade, `stderr`
do programa — o console as mistura na mesma sequência quando `stdout` e
`stderr` não são separados; rodando com `2>/dev/null` só a linha
`BROKEN: ...` aparece.)

O corpo do dynamic node rodou **duas** vezes (`activation #1`,
`activation #2` — o retry aconteceu). `restart` executou de verdade
**uma vez só**: as duas linhas de log mostram o MESMO texto
(`"real-execution #1"`), e a linha final confirma com números —
`activated 2 time(s)`, `executed for real 1 time(s)`. Não é um erro
(`err == nil`, o processo não travou nem saiu com status diferente de
zero), não é uma sobrescrita de dado (o valor devolvido é
consistentemente o da primeira execução) — é um **resultado perdido em
silêncio**: um operador lendo só "o dynamic node foi re-tentado"
concluiria, errado, que `restart` reiniciou o serviço duas vezes.

### Como consertar — e a comparação lado a lado

`workflow.WithRunID` precisa de um identificador que **mude** entre
ativações quando a intenção é "refaça o efeito colateral a cada
tentativa" — não um `RunTag` fixo (esse é o padrão certo quando o id
representa uma posição LÓGICA fixa dentro de UM plano, como
`../../main.go` faz; ver a Teoria do README principal). Este arquivo
aceita `FIX=1` para aplicar exatamente esse conserto —
`workflow.WithRunID(fmt.Sprintf("attempt-%d", activation))` — sem
precisar de um segundo binário:

```bash
echo "auth-gateway" | FIX=1 go run ./labs/10-dynamic-nodes/solucao/exercicio-3-quebrado console
```

```
User -> 
Agent -> activation #1: RunNode(restart) fix=true devolveu "restart real-execution #1 for auth-gateway"
activation #2: RunNode(restart) fix=true devolveu "restart real-execution #2 for auth-gateway"
FIXED: dynamic node activated 2 time(s) this invocation, "restart" actually executed for real 2 time(s) — restart real-execution #2 for auth-gateway
User -> 
EOF detected, exiting...
```

Com `FIX=1`, cada tentativa ganha um `childPath` genuinamente novo
(`"responder/restart@attempt-1"`, `"responder/restart@attempt-2"`) — a
segunda linha muda de `"real-execution #1"` para `"real-execution #2"`,
e a linha final confirma `executed for real 2 time(s)`, batendo com
`activated 2 time(s)`.

| | Quebrado (padrão) | `FIX=1` |
|---|---|---|
| Ativações do dynamic node | 2 | 2 |
| Execuções reais de `restart` | **1** | **2** |
| Texto da 2ª ativação | `"real-execution #1"` (repetido) | `"real-execution #2"` (novo) |

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/10-dynamic-nodes/... && go vet ./labs/10-dynamic-nodes/...
```
```
(sem output — build e vet limpos)
```

```bash
golangci-lint run ./labs/10-dynamic-nodes/...
```
```
0 issues.
```
