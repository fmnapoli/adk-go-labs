# Lab 09 — Fan-out / fan-in

## Objetivo

Introduzir paralelismo real no grafo, e a barreira que ele exige. Lab 08
mostrou "um nó, várias arestas de saída, só uma dispara" (`Route`
decidindo). Este lab mostra a outra forma: "um nó, várias arestas de
saída, TODAS disparam na mesma execução" — um `dispatch` que fan-out para
três investigadores independentes (`metrics`, `deploys`, `dependencies`),
cada um uma função Go pura sobre seu próprio fixture, rodando
concorrentemente sem ver o que os outros concluíram. A pergunta central do
lab é o que acontece depois: alguma coisa precisa esperar os três
terminarem antes de consolidar um resultado, e essa "alguma coisa" —
`workflow.NewJoinNode` — não é um detalhe de conveniência. Rodando o
Exercício 2 de verdade (fan-out sem essa barreira), o motor **recusa
construir o grafo** com um erro nomeado — não deixa o consolidador rodar
errado, e isso por si só é a demonstração mais direta de "fan-out não é
paralelismo grátis" que este lab tem para oferecer.

## Conceitos

| Símbolo | Onde |
|---|---|
| `(*EdgeBuilder).AddFanOut(from, to...)` | [`workflow/edgebuilder.go:42`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L42) |
| `(*EdgeBuilder).AddFanIn(to, from...)` | [`workflow/edgebuilder.go:50`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L50) |
| `JoinNode` (struct) | [`workflow/join_node.go:37`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go#L37) |
| `NewJoinNode(name)` | [`workflow/join_node.go:42`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go#L42) |
| `(*JoinNode).Run` — o `map[string]any` chaveado por nó predecessor | [`workflow/join_node.go:27-31`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go#L27-L31), [`:60`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go#L60) |
| `validateFanIn` — por que fan-out sem `JoinNode` nem chega a rodar | [`workflow/validation.go:369`](https://github.com/google/adk-go/blob/v2.1.0/workflow/validation.go#L369) |
| `ErrUnsupportedFanIn` | [`workflow/validation.go:61-65`](https://github.com/google/adk-go/blob/v2.1.0/workflow/validation.go#L61-L65) |
| `WithMaxConcurrency(n)` — `workflow.Option` | [`workflow/workflow.go:198`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L198) |
| `workflow.New(name, edges, opts...)` | [`workflow/workflow.go:230`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L230) |
| `(*Workflow).Run(agent.InvocationContext)` | [`workflow/workflow.go:281`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L281) |
| `agent.Config.Run` — mesma assinatura de `(*Workflow).Run` | [`agent/agent.go:99`](https://github.com/google/adk-go/blob/v2.1.0/agent/agent.go#L99) |
| `workflowagent.Config` — sem campo de `workflow.Option` | [`agent/workflowagent/workflow.go:32-39`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L32-L39) |
| `workflowagent.New` chamando `workflow.New` sem variádicos | [`agent/workflowagent/workflow.go:48`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L48) |
| `deriveSubBranch` / `commonBranchPrefix` | [`workflow/branch.go:39`](https://github.com/google/adk-go/blob/v2.1.0/workflow/branch.go#L39), [`:84`](https://github.com/google/adk-go/blob/v2.1.0/workflow/branch.go#L84) |
| `findSuccessors` — derivação de `Branch` no fan-out | [`workflow/scheduler.go:913-925`](https://github.com/google/adk-go/blob/v2.1.0/workflow/scheduler.go#L913-L925) |
| `Event.Branch` | [`session/session.go:110`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L110) |
| `Event.IsolationScope` / `Context.IsolationScope()` | [`session/session.go:115`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L115), [`agent/context.go:93`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L93) |
| `NodeConfig.ParallelWorker` — fan-out sobre uma lista em runtime (Lab 10, não usado aqui) | [`workflow/config.go:59`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L59) |
| `merge` / `investigateMetrics`/`Deploys`/`Dependencies` (fixture **deste lab**) | [`investigators.go`](investigators.go) |

- `AddFanOut`/`AddFanIn` são açúcar simétrico sobre `Add`: o primeiro
  itera `to` chamando `Add(from, t)`; o segundo itera `from` chamando
  `Add(f, to)` — nenhum dos dois sabe nada sobre `JoinNode`
  especificamente, é só quem está do lado `to` de `AddFanIn` que
  normalmente é um.
- `NodeConfig.ParallelWorker` parece relacionado ("roda o nó
  concorrentemente para cada item de uma entrada em lista") mas resolve um
  problema diferente: fan-out sobre uma lista cujo TAMANHO só existe em
  runtime (quantos itens tem a lista), não sobre um número fixo de
  investigadores conhecidos em tempo de compilação como este lab. É o
  Lab 10 (`NewDynamicNode`/`RunNode`) que cobre esse caso.

## Teoria

### O grafo deste lab

```mermaid
flowchart LR
    Start((Start)) --> dispatch[dispatch]
    dispatch --> metrics[metrics]
    dispatch --> deploys[deploys]
    dispatch --> dependencies[dependencies]
    metrics --> join{{join}}
    deploys --> join
    dependencies --> join
    join --> consolidate[consolidate]
```

`dispatch` valida o nome de um serviço (`parseService`,
[`investigators.go`](investigators.go)). As três arestas de saída de
`dispatch` são todas **incondicionais** (sem `Route`) — ao contrário do
Lab 08, onde só uma aresta de saída disparava por execução, aqui as três
disparam sempre, na mesma execução. `metrics`, `deploys` e `dependencies`
rodam concorrentemente, cada um uma chamada a uma das três funções
`investigate*` de [`investigators.go`](investigators.go) sobre seu próprio
fixture — nenhum vê o `Finding` dos outros dois (ver "Isolamento de
histórico entre ramos" abaixo).

### `JoinNode`: o que ele entrega ao sucessor, verificado na fonte

A pergunta que este lab pedia para verificar antes de escrever qualquer
código: qual é o tipo concreto do input agregado que o sucessor de um
`JoinNode` recebe? Lendo
[`join_node.go`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go) inteiro
(90 linhas) mais
[`examples/workflow/complex/main.go`](https://github.com/google/adk-go/blob/v2.1.0/examples/workflow/complex/main.go):
é sempre um **`map[string]any`, chaveado pelo nome do nó predecessor**. O
comentário de `JoinNode` (`join_node.go:27-31`) é explícito: "activated
exactly once, after every predecessor declared by the graph edges has
completed, and receives those predecessors' outputs as a single
`map[string]any` keyed by predecessor name." `(*JoinNode).Run`
(`join_node.go:60-66`) confirma: ele só copia `input` para
`event.Output` sem transformação — o `map[string]any` já vem montado pelo
scheduler (`appendSuccessor`/`aggregatePredecessorOutputs`,
`scheduler.go:977-1008`) antes de `Run` sequer ser chamado; `JoinNode` só
entrega esse mapa verbatim ao sucessor.

Este lab tira proveito direto disso nomeando cada investigador
IDENTICAMENTE ao seu `Finding.Investigator`
(`investigatorMetrics`/`Deploys`/`Dependencies`, constantes em
[`investigators.go`](investigators.go)) — o `map[string]any` que `join`
entrega já vem indexado pelas mesmas três strings que o `consolidate`
(`main.go`) precisa para montar `[]Finding`. Não existe uma tabela de
tradução "nome do nó" → "nome do investigador" em lugar nenhum: os dois
são o mesmo valor por construção.

### `WithMaxConcurrency`: alcançável, mas não via `workflowagent.Config`

A segunda pergunta que o lab pedia para verificar: `WithMaxConcurrency` é
um `workflow.Option`, consumido só por `workflow.New(name, edges,
opts...)` (`workflow.go:230`). `workflowagent.Config`
(`workflowagent.go:32-39`) não tem campo nenhum para opções — `New`
(`workflowagent.go:48`) chama `workflow.New(cfg.Name, cfg.Edges)` **sem
variádicos**. Não existe forma de `workflowagent.Config` repassar
`WithMaxConcurrency`; isso não é uma suposição, é o que o código faz.

Só que existe um caminho real, e ele já é usado em código do próprio ADK
(não uma invenção deste lab):
[`internal/configurable/configurable_workflow.go:101-112`](https://github.com/google/adk-go/blob/v2.1.0/internal/configurable/configurable_workflow.go#L101-L112)
constrói `workflow.New(cfg.Name, edges,
workflow.WithMaxConcurrency(cfg.MaxConcurrency))` diretamente e envelopa o
resultado com `agent.New(agent.Config{..., Run: wf.Run})` em vez de
`workflowagent.New`. Isso funciona porque `(*Workflow).Run`
(`workflow.go:281`) tem a assinatura exata que `agent.Config.Run`
(`agent.go:99`) espera —
`func(agent.InvocationContext) iter.Seq2[*session.Event, error]` — então
`w.Run` pode ser passado direto como o campo `Run`, sem closure
adaptadora. `buildFanOutFanIn` ([`main.go`](main.go)) faz exatamente
isso:

```go
w, err := workflow.New("fanout_fanin_investigation", eb.Build(),
    workflow.WithMaxConcurrency(maxConcurrency))
...
return agent.New(agent.Config{Name: ..., Run: w.Run})
```

O `agent.Agent` resultante é indistinguível, do lado de fora (`runner`,
console launcher), de um que `workflowagent.New` teria produzido — a
diferença é só qual das duas funções construiu o `*workflow.Workflow` por
baixo. `workflowagent.Config` continua sem exposição de
`WithMaxConcurrency` (isso é uma lacuna real da API pública, útil de saber
antes de precisar dela em produção); o que existe é este desvio, não uma
correção da lacuna.

### Fan-out sem barreira: o motor recusa, não deixa rodar errado

A suposição natural sobre "e se eu esquecer o `JoinNode`" é "o
consolidador roda uma vez por investigador, com um `Finding` cada vez" —
raciocínio razoável olhando só para
`workflow/scheduler.go:988-996` (`appendSuccessor`): um alvo que não é
`*JoinNode` é agendado a cada predecessor concluído, sem acumulação.
Rodando o Exercício 2 de verdade (abaixo), essa suposição está **errada**,
porque nunca chega a ficar relevante: `workflow.New` valida o fan-in na
construção. `validateFanIn` (`validation.go:369-386`) percorre todo nó que
não é `*JoinNode` e, se ele tem duas ou mais arestas de entrada
**incondicionais** (`Route == nil`), devolve `ErrUnsupportedFanIn`
(`validation.go:61-65`) em vez de construir o grafo. O comentário do erro
é explícito sobre o motivo: um nó assim "would be activated once per
predecessor, which the scheduler does not yet serialize safely" — não é
uma preferência de design, é uma limitação real do scheduler hoje (mistura
outputs e cancel funcs entre ativações concorrentes do mesmo nó). Fan-out
sem fan-in aqui não é um footgun de runtime; é um erro de construção,
nomeado, acionável — ver Exercício 2 para a transcrição completa.

### Isolamento de histórico entre ramos: `Branch` e `IsolationScope`

`Event.Branch` (`session.go:110`) existe para um motivo específico:
"multiple sub-agent shouldn't see their peer agents' conversation
history." Quando este lab fan-outa de `dispatch` para os três
investigadores, `findSuccessors` (`scheduler.go:913-925`) dá a cada
sucessor não-`Join` um sub-branch — `"<branch-pai>.<nome>@1"`, ou o valor
nu `"<nome>@1"` quando, como aqui, o branch-pai é a raiz (vazio).
Confirmado rodando `TestGraph_FanOutFanIn`
([`investigators_test.go`](investigators_test.go)): os três investigadores
saem com `Branch = "metrics@1"`, `"deploys@1"`, `"dependencies@1"` —
três valores distintos, um por ramo. `join` (um `*JoinNode`) recebe seu
próprio branch como o prefixo comum aos três (`commonBranchPrefix`,
`branch.go:84`) — a raiz, neste caso, já que os três branches dos
investigadores não compartilham segmento nenhum além dela.

Este lab não tem LLM em nenhum nó, então nada aqui lê `Branch` para
filtrar prompt history de verdade — mas o mecanismo que faria isso é
exatamente este: se `metrics` fosse um `llmagent` em vez de uma função
pura, seu prompt só incluiria eventos com `Branch = ""` (raiz, ancestral)
ou `Branch = "metrics@1"` (o próprio) — nunca `"deploys@1"`. É por isso
que um investigador "não deve ver o raciocínio do outro": não é uma
convenção que os nós precisam respeitar por conta própria, é o grafo
escopando a visibilidade estruturalmente, pela mesma stamp que
`TestGraph_FanOutFanIn` verifica. `IsolationScope` (`session.go:115`,
`context.go:93`) é o mecanismo irmão — mais amplo que `Branch`
(comparação exata em vez de prefixo), usado quando um nó dinâmico precisa
de um escopo próprio independente da árvore de branches; o Lab 10 volta a
esse mesmo problema ("qual filho vê o quê"), só que resolvido em código
(`WithUseSubBranch`/`WithIsolationScope`) em vez de por arestas
declaradas.

## Passo a passo

1. **Testes primeiro.**

   ```bash
   go test ./labs/09-fanout-fanin/ -v
   ```

   `TestInvestigateMetrics`/`Deploys`/`Dependencies` cobrem os quatro
   serviços do fixture (mesmos números de
   [`labs/01-tools/sre.go`](../01-tools/sre.go)) mais o fallback de
   serviço desconhecido. `TestMerge_DeterministicRegardlessOfOrder` é o
   teste que pega o bug clássico de fan-in: alimenta `merge` com as 6
   permutações completas de 3 `Finding`s e exige saída idêntica em todas.
   `TestGraph_FanOutFanIn` roda o grafo inteiro via `runner.NewInMemory`
   (offline, sem LLM) e confirma que `consolidate` produz exatamente um
   `REPORT:` por execução, com os três investigadores presentes, e que os
   três rodaram em branches distintos.
   `TestGraph_FanOutFanIn_ConsolidateCallCount` confirma a mesma
   propriedade "roda exatamente uma vez" de um jeito estruturalmente
   diferente — um contador atômico dentro do próprio nó `consolidate`, em
   vez de contar linhas `REPORT:` no texto.

   Prova real de que o teste pegaria uma barreira quebrada, feita ao
   construir este lab: removendo `metricsNode` de
   `AddFanIn(joinNode, metricsNode, deploysNode, dependenciesNode)` em
   `main.go` (deixando só `deploysNode, dependenciesNode`) e rodando de
   novo — o resultado real **não** foi "o join trava esperando para
   sempre", que seria a suposição óbvia. `join` só sabe esperar pelos
   predecessores que as arestas declaram; tirando `metricsNode` de
   `AddFanIn`, ele deixa de ser um predecessor que `join` reconhece, então
   `join` ativa normalmente depois de só 2 — e o guard de defesa
   `len(gathered) != 3` do próprio `consolidate` (`main.go`) disparou:

   ```
   --- FAIL: TestGraph_FanOutFanIn/serviço_com_incidente_conhecido_(auth-gateway) (0.00s)
       investigators_test.go:239: r.Run: consolidate: expected 3 findings from the join barrier, got 2
   ```

   Revertida a aresta, os 3 subtestes voltam a passar. `go test` também
   imprime a evidência de paralelismo real
   (`TestFanOut_MaxConcurrencyTiming`, ver Exercício 4 abaixo).

2. **Rodando o grafo completo.**

   ```bash
   echo "auth-gateway" | make run-09
   ```
   ```
   Agent -> REPORT: auth-gateway
   - dependencies: 2 downstream consumer(s): checkout-api, payments-worker
   - deploys: v2.9.1 deployed 2026-02-20 10:00 UTC (not incident-linked) — no deploy in the 2026-03-11 incident window — that outage was a stale JWKS cache, not a bad deploy
   - metrics: outage, 71.50% error rate (sa-east-1)
   ```

   Os três achados vêm de
   [`postmortem-2026-03-auth-outage.md`](../05-rag-fundamentos/corpus/postmortem-2026-03-auth-outage.md)
   (Lab 05): `auth-gateway` teve uma outage real por cache JWKS obsoleto,
   **não** um deploy ruim (por isso `deploys` diz explicitamente "not
   incident-linked... not a bad deploy" em vez de deixar isso implícito),
   e os dois consumidores downstream vêm direto da seção Symptoms do mesmo
   postmortem.

   ```bash
   echo "search-indexer" | make run-09
   ```
   ```
   Agent -> REPORT: search-indexer
   - dependencies: no known downstream consumers in this fixture
   - deploys: v3.0.5 deployed 2026-01-15 12:00 UTC (not incident-linked) — stable, no incident-linked deploy on record
   - metrics: healthy, 0.30% error rate (us-east-1)
   ```

   ```bash
   echo "shadow-billing" | make run-09
   ```
   ```
   Agent -> REPORT: shadow-billing
   - dependencies: unknown service — no dependency graph on record
   - deploys: unknown service — no deploy history on record
   - metrics: unknown service — no metrics on record
   ```

   `shadow-billing` não existe em nenhum dos três fixtures — cada
   investigador degrada graciosamente (o mesmo padrão `Found=false` de
   `labs/01-tools/sre.go:82-90`) em vez de o grafo travar por um erro de
   validação. As três linhas de `Findings` aparecem sempre na mesma ordem
   (`dependencies`, `deploys`, `metrics` — ordem alfabética de
   `Investigator`) em toda execução, para todo serviço: essa é a garantia
   que `merge` (`investigators.go`) existe para dar, e é isso que o
   Exercício 3 quebra de propósito.

## Exercícios

1. *(fácil)* Acrescente um quarto investigador — por exemplo `runbooks`,
   que devolva o nome do runbook mais relevante para o serviço (reusando
   os arquivos de
   [`labs/05-rag-fundamentos/corpus/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/05-rag-fundamentos/corpus), ex.:
   `runbook-checkout-latency.md` para `checkout-api`). Adicione a
   `investigateRunbooks` função pura e a constante `investigatorRunbooks`
   em `investigators.go`, o nó em `main.go`
   (`eb.AddFanOut(dispatchNode, metricsNode, deploysNode,
   dependenciesNode, runbooksNode)` e o equivalente em `AddFanIn`), e um
   caso de teste confirmando que `REPORT:` agora tem 4 linhas. Rode
   `TestMerge_DeterministicRegardlessOfOrder` de novo — ele só cobre 3!
   permutações fixas; para o quarto achado valer a mesma garantia, adicione
   um teste equivalente com 4 elementos (ou aceite que `merge` já
   generaliza — ela ordena por `Investigator` sobre um slice de qualquer
   tamanho, então o comportamento já é correto; só o teste exaustivo de
   permutações não escala além de poucos elementos).

2. *(quebrado de propósito)* Ver
   [`solucao/exercicio-2-sem-join/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/09-fanout-fanin/solucao/exercicio-2-sem-join). Os
   três investigadores convergem direto no `consolidate`, sem
   `workflow.NewJoinNode`. Antes de olhar a solução, responda: quantas
   vezes você espera que `consolidate` rode, e com o quê? A resposta óbvia
   ("três vezes, uma por investigador, cada vez com um `Finding` só") está
   **errada** — rodando de verdade, o resultado é:

   ```
   go run ./labs/09-fanout-fanin/solucao/exercicio-2-sem-join console
   ```
   ```
   2026/07/28 01:42:12 workflowagent.New falhou: non-JoinNode fan-in is
   not yet supported: node "consolidate" has 3 unconditional incoming
   edges; use a JoinNode to converge branches
   exit status 1
   ```

   `consolidate` roda **zero** vezes — o motor recusa construir o grafo
   antes de qualquer nó, incluindo `dispatch`, sequer executar.
   `workflow.New` valida isso na construção (`validateFanIn`,
   `validation.go:369-386`) e devolve `ErrUnsupportedFanIn` em vez de
   deixar o padrão "N arestas incondicionais convergindo num nó não-Join"
   rodar com semântica indefinida.

   Com este exercício você já tem os três pontos da régua, um por lab, e
   eles não são o mesmo ponto:

   | O que está errado no grafo | Quando aparece | Lab |
   |---|---|---|
   | Fan-in sem `JoinNode` | **construção** — `workflow.New` recusa | 09, este |
   | Tipo de saída ≠ tipo de entrada do sucessor | **execução**, na primeira ativação do nó receptor | [07, ex. 3](../07-graph-basico/README.md) |
   | Nenhuma rota casa e não há `Default` | **execução**, em silêncio — sem erro e sem hang | [08, ex. 2](../08-routing/README.md) |

   A conclusão que interessa: a validação de construção do motor cobre a
   **forma** do grafo, não a **compatibilidade de tipos** entre os nós nem
   a **cobertura** das rotas. Saber de qual lado dessa linha cai o erro que
   você acabou de escrever é o que decide se você vai descobri-lo em
   `workflow.New` ou às três da manhã. O Lab 07 mostra como puxar o caso do
   tipo para o lado da construção, com `NewFunctionNodeWithSchema`.

3. *(o exercício central)* Torne `merge` (`investigators.go`) dependente
   da ordem de chegada — por exemplo, trocando `sorted[0].Service` por
   `findings[0].Service` e removendo o `sort.Slice`, de forma que
   `Findings` saia na ordem em que o slice chegou, não em ordem
   alfabética. Rode `go test ./labs/09-fanout-fanin/ -v` —
   `TestMerge_DeterministicRegardlessOfOrder` deve falhar imediatamente
   (ele testa as 6 permutações exaustivamente, então pelo menos uma delas
   vai divergir da primeira). Rode `echo "auth-gateway" | go run
   ./labs/09-fanout-fanin console` várias vezes em seguida — como
   `main.go`'s `consolidate` **também** rangeia um `map[string]any` (a
   saída do `join`) em vez de usar uma lista de nomes fixa, e a ordem de
   iteração de mapas em Go é aleatória por especificação (não "arbitrária
   uma vez, estável depois" — literalmente sorteada a cada execução), você
   deve conseguir observar a ordem das três linhas de `REPORT:` mudando
   entre execuções, mesmo com a mesma entrada. Reverta a mudança em
   `merge` antes de seguir para os outros exercícios.

4. *(fácil, mas com evidência real)* Rode
   `TestFanOut_MaxConcurrencyTiming`
   (`go test ./labs/09-fanout-fanin/ -run TestFanOut_MaxConcurrencyTiming -v`)
   e leia o `t.Logf`. Resultado real, obtido rodando este lab:

   ```
   investigators_test.go:433: WithMaxConcurrency(1): 451.897395ms   WithMaxConcurrency(3): 150.549305ms   (3 branches x 150ms sleep each)
   ```

   Com 3 investigadores dormindo 150ms cada, `WithMaxConcurrency(1)` levou
   ~3x mais tempo que `WithMaxConcurrency(3)` — a prova de que os ramos
   realmente se sobrepõem sob o cap mais alto, e realmente não se
   sobrepõem sob o cap 1 (FIFO estrito, o mesmo comportamento que
   `reference/adk-go/workflow/max_concurrency_test.go`'s
   `TestMaxConcurrency_PendingDispatchedFIFO` documenta). Depois, rode
   `ADK_LAB_MAXCONCURRENCY=1 make run-09` (entrada `auth-gateway`) — a
   saída é idêntica à do cap ilimitado (os investigadores de produção não
   têm `time.Sleep`, só leitura de fixture, então o efeito não é
   observável a olho nu; é por isso que a evidência de verdade mora no
   teste, não no console). Explique, em uma frase: quando limitar
   concorrência é a escolha certa mesmo sabendo que ela vai deixar o
   pipeline mais lento? (Pista: pense em um investigador real que chama
   uma API externa com rate limit, não um fixture em memória.)

## Critérios de sucesso

- **(a)** `go test ./labs/09-fanout-fanin/ -v` passa, sem rede e sem
  infra — incluindo `TestMerge_DeterministicRegardlessOfOrder` (as 6
  permutações), `TestGraph_FanOutFanIn` (o `map[string]any` do join
  chegou com os 3 achados, uma vez só, em branches distintos) e
  `TestFanOut_MaxConcurrencyTiming` (paralelismo real medido, não
  alegado).
- **(b)** Você provou na prática que o teste de barreira pega uma quebra:
  removeu `metricsNode` de `AddFanIn` em `main.go`, rodou `go test`,
  confirmou a falha exata (`consolidate: expected 3 findings... got 2`,
  não um travamento), e reverteu. (Feito ao construir este lab — Passo a
  passo 1 tem a transcrição real.)
- **(c)** `make run-09` produz `REPORT:` com as três linhas na mesma
  ordem alfabética (`dependencies`, `deploys`, `metrics`) para qualquer
  serviço, em qualquer execução — determinístico apesar dos três
  investigadores rodarem em paralelo.
- **(d)** Você sabe explicar, sem abrir o README de novo, por que
  `workflowagent.Config` não consegue repassar `WithMaxConcurrency`, e
  qual é o caminho real que alcança (`agent.New` + `w.Run` direto,
  `main.go`'s `buildFanOutFanIn`).
- **(e)** Você rodou o Exercício 2 de verdade e sabe descrever, sem
  ambiguidade, o que acontece com um fan-out sem `JoinNode`: o motor
  recusa CONSTRUIR o grafo (`ErrUnsupportedFanIn`), `consolidate` roda
  zero vezes — não "roda três vezes com resultado errado", que é a
  suposição razoável mas incorreta.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `non-JoinNode fan-in is not yet supported: node "X" has N unconditional incoming edges` | Duas ou mais arestas sem `Route` convergindo no mesmo nó que não é `*JoinNode` — `validateFanIn` (`validation.go:369-386`) rejeita isso na construção. Troque as arestas por `workflow.NewJoinNode` + `AddFanIn`, como este lab faz — ver Exercício 2. |
| `consolidate: expected 3 findings from the join barrier, got N` | Um dos três investigadores não está em `AddFanIn(joinNode, ...)` — `join` só espera pelos predecessores que as arestas declaram; se um investigador não é um deles, `join` ativa cedo demais, sem ele. Não é um travamento — `join` simplesmente não sabe que deveria esperar mais alguém. |
| A ordem das linhas em `REPORT:` muda entre execuções | Comportamento esperado se você fez o Exercício 3 (removeu o `sort.Slice` de `merge`) e não reverteu — a saída do `join` é um `map[string]any`, cuja ordem de iteração em Go é aleatória por especificação. Reverta `merge`. |
| `ADK_LAB_MAXCONCURRENCY=1 make run-09` parece idêntico ao padrão | Esperado — os investigadores de produção (`investigateMetrics`/`Deploys`/`Dependencies`) não têm `time.Sleep`, então um cap de concorrência não é observável no tempo de parede com fixtures em memória. A evidência real está em `TestFanOut_MaxConcurrencyTiming` (Exercício 4), que usa investigadores artificialmente lentos de propósito. |
| `go run ./labs/09-fanout-fanin/solucao/exercicio-2-sem-join console` termina com `exit status 1` e nenhum `Agent -> ` | Comportamento CORRETO deste exercício — ver Exercício 2. `workflowagent.New` falha antes do launcher existir; não é um bug do arquivo. |
| `expected a service name, got empty input` | `parseService` (`investigators.go`) rejeita string vazia (após trim) — mesma convenção de validação de `parseAlert` nos Labs 07/08, mas aqui um serviço **desconhecido** não é erro (ver próxima linha). |
| Um serviço desconhecido (`shadow-billing`) não gera erro nenhum | Esperado — cada investigador trata serviço fora do fixture como um achado legítimo ("unknown service — no ... on record"), o mesmo padrão `Found=false` de `labs/01-tools/sre.go:82-90`, não como uma falha de validação. |

## Próximo lab

[Lab 10 — Dynamic nodes](../10-dynamic-nodes/README.md)
