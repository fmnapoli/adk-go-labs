# Lab 10 — Dynamic nodes

## Objetivo

Sair do grafo estático (Labs 07–09, onde `[]workflow.Edge` é fixo em tempo
de compilação) para o caso em que a topologia só existe depois de olhar os
dados. Este lab constrói um playbook de resposta a incidente: `planSteps`
(`plan.go`) decide, a partir só de `Incident.ErrorRatePct`, **quantos** e
**quais** passos rodar — um incidente saudável roda 1 passo, um degradado
roda 2, um em outage roda 4, incluindo o MESMO passo de verificação
("check") chamado duas vezes, antes e depois do restart. Nenhum grafo com
arestas fixas — nem o fan-out de tamanho fixo do Lab 09 — expressa isso: o
número de nós que rodam é uma função do input, não uma constante do
programa.

`workflow.NewDynamicNode` resolve isso devolvendo um `Node` cujo corpo é
Go puro: um `for` comum sobre `planSteps(...)`, chamando
`workflow.RunNode[OUT]` uma vez por passo. "De fora" (as arestas que
`workflowagent.Config` declara, o console, um trace) este grafo tem só um
nó dinâmico de verdade — `responder`; a ramificação real está toda dentro
do seu corpo. Esse é exatamente o ponto que a seção Teoria discute como
custo: o que é decidido em Go não aparece no diagrama do grafo nem no
trace da mesma forma que uma aresta declarada apareceria — `RunNode`
existe, em parte, para que esse custo pelo menos fique **auditável** (cada
chamada abre seu próprio span, carimba seu próprio `NodeInfo.Path`), não
para eliminá-lo.

## Conceitos

| Símbolo | Onde |
|---|---|
| `NewDynamicNode[IN, OUT any](name, fn, cfg) Node` | [`workflow/dynamic_node.go:48`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_node.go#L48) |
| `DynamicFn[IN, OUT]` | [`workflow/dynamic_node.go:34`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_node.go#L34) |
| `RunNode[OUT any](ctx, child, input, opts...) (OUT, error)` | [`workflow/run_node.go:126`](https://github.com/google/adk-go/blob/v2.1.0/workflow/run_node.go#L126) |
| `WithRunID(id string)` | [`workflow/run_node.go:45`](https://github.com/google/adk-go/blob/v2.1.0/workflow/run_node.go#L45) |
| `WithUseSubBranch()` | [`workflow/run_node.go:61`](https://github.com/google/adk-go/blob/v2.1.0/workflow/run_node.go#L61) |
| `WithIsolationScope(scope string)` | [`workflow/run_node.go:91`](https://github.com/google/adk-go/blob/v2.1.0/workflow/run_node.go#L91) |
| `WithOverrideBranch` / `WithUseAsOutput` / `WithRaiseOnWait` (não usadas neste lab) | [`run_node.go:84`](https://github.com/google/adk-go/blob/v2.1.0/workflow/run_node.go#L84) / [`:69`](https://github.com/google/adk-go/blob/v2.1.0/workflow/run_node.go#L69) / [`:111`](https://github.com/google/adk-go/blob/v2.1.0/workflow/run_node.go#L111) |
| `(*dynamicSubScheduler).resolveRunID` — o contador automático por nome de filho | [`workflow/dynamic_scheduler.go:457`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_scheduler.go#L457) |
| `(*dynamicSubScheduler).rehydrateCache` — por que um retry pode colidir | [`workflow/dynamic_scheduler.go:160`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_scheduler.go#L160) |
| `deriveChildBranch` / `deriveSubBranch` | [`workflow/branch.go:60`](https://github.com/google/adk-go/blob/v2.1.0/workflow/branch.go#L60) / [`:39`](https://github.com/google/adk-go/blob/v2.1.0/workflow/branch.go#L39) |
| `Event.IsolationScope` / `Context.IsolationScope()` | [`session/session.go:115`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L115), [`agent/context.go:93`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L93) |
| `NodeConfig.RetryConfig` | [`workflow/config.go:78`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L78) |
| `planSteps` / `Step` / `StepResult` (fixture **deste lab**) | [`plan.go`](plan.go) |

- `NewDynamicNode` devolve `Node` — uma interface — não `*dynamicNode`; o
  tipo concreto nem é exportado. É por isso que `buildResponder`
  (`main.go`) guarda o retorno como `workflow.Node` genérico, igual a
  qualquer outro nó.
- `RunNode` é genérico só no tipo de **saída** (`RunNode[OUT any]`); o tipo
  de entrada é `any`. A inferência de `OUT` importa na prática: escrever
  `workflow.RunNode[StepResult](ctx, checkNode, incident, ...)` deixa o
  compilador checar que `checkNode` (um `*FunctionNode` cujo `OUT` também é
  `StepResult`) e a variável que recebe o retorno concordam — errar o tipo
  aqui não é um erro de compilação (a assinatura de `RunNode` aceita
  qualquer `OUT`), é um `fmt.Errorf` em runtime na primeira chamada
  (`run_node.go:148-149`, "output type %T does not satisfy expected %T").
- O contador automático de `resolveRunID` (linha citada acima) é o motivo
  pelo qual chamar o MESMO filho duas vezes na MESMA ativação do dynamic
  node nunca colide sozinho — ver Teoria. `WithRunID` existe para um
  problema diferente: manter o MESMO id estável **entre** ativações
  (retry, resume) quando isso é o que você quer, e para permitir ids
  legíveis (`"pre"`/`"post"`) em vez de `"1"`/`"2"`.

## Teoria

### O grafo deste lab, visto de fora e visto de dentro

De fora — o que `workflowagent.Config.Edges` declara — este grafo tem dois
nós: `Start → parse_incident → responder`. `parse_incident` é um
`FunctionNode` comum, igual aos parsers dos Labs 07/08. `responder` é o
`NewDynamicNode` inteiro deste lab: um `Node` só, uma aresta de entrada,
uma de saída — nenhuma bifurcação visível na lista de `workflow.Edge`.

De dentro, o corpo de `responder` (`main.go`) é:

```go
steps := planSteps(incident)
for _, step := range steps {
    switch step.Kind {
    case StepCheck:
        res, err = workflow.RunNode[StepResult](ctx, checkNode, incident, workflow.WithRunID(step.RunTag))
    case StepRestart:
        res, err = workflow.RunNode[StepResult](ctx, restartNode, incident,
            workflow.WithRunID(step.RunTag), workflow.WithIsolationScope(incident.Service))
    case StepNotify:
        res, err = workflow.RunNode[StepResult](ctx, notifyNode, incident,
            workflow.WithRunID(step.RunTag), workflow.WithUseSubBranch())
    }
    ...
}
```

`planSteps` (`plan.go`) é a função pura que decide o plano — três formas
possíveis, testadas em `TestPlanSteps`:

| `severityTier` | Plano | Tamanho |
|---|---|---|
| `healthy` (< 1.0%) | `[check]` | 1 |
| `degraded` (1.0%–19.9%) | `[check, notify]` | 2 |
| `outage` (≥ 20.0%) | `[check, restart, check, notify]` | 4 |

Os dois limiares são os mesmos do Lab 08's `classify`
(`thresholdTicket=1.0`, `thresholdPage=20.0`,
[`triage.go:57-58`](../08-routing/triage.go#L57-L58)), só renomeados para o
vocabulário deste lab. `TestGraph_TopologyVariesWithData`
(`plan_test.go`) roda o grafo inteiro — não só `planSteps` isolada — para
os três casos e confirma que o número de eventos `StepResult` realmente
muda: 1, 2, 4. Essa é a prova de que a topologia varia com o dado, não só
uma alegação.

### `WithRunID` ausente: o que REALMENTE colide (Exercício 3)

A intuição natural sobre "rodar o mesmo filho duas vezes sem `WithRunID`"
é que a segunda chamada bate na primeira — mesmo id, algum tipo de erro ou
sobrescrita. Rodando de verdade, essa intuição está **incompleta**, e a
forma como está errada é instrutiva.

**Dentro de uma única ativação do dynamic node** (o caso mais comum: um
`for` chamando `RunNode` várias vezes seguidas, sem retry, sem HITL) nada
colide. `resolveRunID` (`dynamic_scheduler.go:457-468`) mantém um contador
automático por **nome de filho**, incrementado sob mutex a cada chamada: a
primeira chamada a `RunNode(checkNode, ...)` recebe runID `"1"`, a segunda
recebe `"2"` — `childPath` `"responder/check@1"` e `"responder/check@2"`,
dois eventos distintos, zero colisão. Este lab prova isso na prática: o
plano de outage chama `checkNode` duas vezes (com `RunTag` `"pre"`/`"post"`,
mas seriam distintos mesmo sem eles), e
`TestGraph_WithRunID_SameChildTwiceDistinctIdentity` confirma dois
`NodeInfo.Path` diferentes.

**A colisão real** acontece quando a MESMA posição (mesmo nome de filho,
MESMA contagem de chamada) aparece em **duas ativações diferentes** do
dynamic node, dentro da mesma invocation — o caso mais comum na prática é
`NodeConfig.RetryConfig`: se o corpo do `DynamicFn` falhar (por qualquer
motivo, nem precisa ser o `RunNode` em si), o motor chama `Run()` de novo,
do zero. `(*dynamicNode).Run` (`dynamic_node.go:100-109`) cria um
`dynamicSubScheduler` **novo** a cada chamada — o contador volta a zero.
`rehydrateCache` (`dynamic_scheduler.go:160-182`), porém, escaneia o
histórico da MESMA `invocation_id` e repovoa o cache de resultados por
`childPath`. Sem `WithRunID`, a segunda ativação recebe de novo runID
`"1"` para o mesmo nome de filho — o MESMO `childPath` que a primeira
ativação já preencheu — e
[`dynamic_scheduler.go:251-254`](https://github.com/google/adk-go/blob/v2.1.0/workflow/dynamic_scheduler.go#L251-L254)
("Cached (WithRunID replay): the child already ran, so publish its
output for the delegation immediately") devolve o valor antigo **sem
rodar o filho de novo**.

Verificado rodando de verdade
([`solucao/exercicio-3-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/10-dynamic-nodes/solucao/exercicio-3-quebrado), transcrição
completa em [`solucao/README.md`](solucao/README.md)): um dynamic node com
`RetryConfig{MaxAttempts: 2}` cujo corpo chama `RunNode(restartNode, ...)`
sem `WithRunID` e simula uma falha transitória só na primeira ativação
(forçando exatamente 2 ativações). Saída real:

```
activation #1: RunNode(restart) fix=false devolveu "restart real-execution #1 for auth-gateway"
activation #2: RunNode(restart) fix=false devolveu "restart real-execution #1 for auth-gateway"
BROKEN: dynamic node activated 2 time(s) this invocation, "restart" only executed for real 1 time(s) — restart real-execution #1 for auth-gateway
```

O corpo do dynamic node rodou duas vezes (o retry aconteceu). `restartNode`
rodou de verdade **uma vez só** — a segunda ativação recebeu o resultado
em cache da primeira, silenciosamente. Não é um erro, não é um travamento,
não é uma sobrescrita — é um **resultado perdido**: um operador lendo só
"o playbook foi re-tentado" concluiria, errado, que o restart físico
aconteceu duas vezes. `WithRunID` amarrado ao número da tentativa
(`workflow.WithRunID(fmt.Sprintf("attempt-%d", activation))`) resolve —
`FIX=1` no mesmo binário confirma:

```
activation #1: RunNode(restart) fix=true devolveu "restart real-execution #1 for auth-gateway"
activation #2: RunNode(restart) fix=true devolveu "restart real-execution #2 for auth-gateway"
FIXED: dynamic node activated 2 time(s) this invocation, "restart" actually executed for real 2 time(s) — restart real-execution #2 for auth-gateway
```

Isso também explica por que `main.go` deste lab usa `RunTag` **fixo**
(`"pre"`, `"post"`, `"restart"`, `"notify"`) em vez de algo ligado a uma
tentativa: aqui cada `RunTag` é uma posição lógica FIXA dentro de UM
plano, não uma tentativa de retry — `responder` não tem `RetryConfig`
configurado, então esse cenário nunca surge no caminho feliz deste lab.
Se um dia ele precisasse de retry, o id precisaria mudar de acordo — a
mesma lição do Exercício 3.

### `WithUseSubBranch` × `WithIsolationScope`: dois mecanismos, não dois nomes do mesmo

Os dois resolvem "quem vê o quê" (o mesmo problema que o Lab 09 resolveu
com arestas de fan-out — seção "Isolamento de histórico entre ramos" de
[`09-fanout-fanin/README.md`](../09-fanout-fanin/README.md)), mas
produzem valores de forma diferente — `TestGraph_BranchAndScope`
(`plan_test.go`) roda o plano de outage e faz cada filho relatar o que ele
mesmo observou via `ctx.Branch()`/`ctx.IsolationScope()`, em vez de só
confiar no godoc:

| Chamada (`main.go`) | Opções | `Branch` observado | `Scope` observado |
|---|---|---|---|
| `check` (`"pre"`) | só `WithRunID` | `""` (herda o branch do `responder`, que é raiz) | `""` |
| `restart` | `WithRunID` + `WithIsolationScope(incident.Service)` | `""` (inalterado) | `"auth-gateway"` |
| `notify` | `WithRunID` + `WithUseSubBranch()` | `"notify@notify"` (novo, derivado) | `""` (inalterado) |

`WithUseSubBranch` deriva um **novo** `Branch` —
`deriveChildBranch`/`deriveSubBranch` (`branch.go:39-69`) compõem
`"<branch-pai>.<nome>@<runID>"` (ou o valor nu quando o pai é raiz, como
aqui: `"notify@notify"`). `Branch` é comparado por **prefixo** — o
mecanismo que o Lab 09 já usava para dar a cada investigador um
sub-branch próprio.

`WithIsolationScope` não deriva nada — atribui o valor **literal** que
você passar (`"auth-gateway"`, o nome do serviço), comparado por
**igualdade exata** ([`Event.IsolationScope`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L111-L115):
"restricts which agent contexts include this event in LLM prompt
history: an event is visible only when event.IsolationScope equals the
agent's isolation scope (exact match; empty sees only empty)" — ao
contrário de `Branch`, que casa por prefixo). Os dois são independentes: dá
para combinar os dois na mesma chamada (`main.go` não combina, de
propósito, para manter os efeitos separados e testáveis), e nenhum dos
dois altera o outro — a tabela acima confirma: `restart.Branch` continua
`""` mesmo com `WithIsolationScope` setado; `notify.Scope` continua `""`
mesmo com `WithUseSubBranch` setado. A última asserção de
`TestGraph_BranchAndScope` (`restart.Scope != notify.Branch`) existe só
para tornar concreto que os dois produzem formas de valor diferentes —
uma string plana contra um caminho pontilhado derivado de nome+runID —
não porque exista qualquer risco real de colisão entre eles.

Em termos de uso: `WithIsolationScope` é a ferramenta certa quando você
quer isolar um filho por uma dimensão que já existe no seu domínio (aqui,
o serviço) e que independe de branch; `WithUseSubBranch` é a certa quando
você só quer "este filho não deve ver nem ser visto pelos irmãos", sem
outro identificador natural em mãos.

### O custo: grafo estático + rota (Lab 08) × dynamic node

Um grafo estático com `Route` (Lab 08) tem uma propriedade que este lab
abre mão: a lista completa de destinos possíveis está em
`workflowagent.Config.Edges`, visível sem rodar nada — `AddRoutes`/
`AddRoute` são dados, não código. Um dynamic node não tem essa lista:
"quais filhos este nó pode chamar" só existe lendo o corpo do `DynamicFn`
(ou rodando com um trace instrumentado). O Lab 08 pagou um preço
diferente por essa visibilidade — rotas não cobertas caem em silêncio
sem `Default` (`08-routing/README.md`, Exercício 2); este lab não tem
esse problema porque `planSteps` é `switch` total sobre `severityTier`,
que por sua vez é total sobre `float64` — mas essa totalidade é uma
propriedade do Go que você tem que garantir você mesmo, não algo que
`workflow.New` valida na construção como faz com fan-in
(`ErrUnsupportedFanIn`, Lab 09).

A régua prática: use grafo estático + `Route` quando o conjunto de
destinos é conhecido e pequeno, e auditabilidade externa (alguém lendo só
`Config.Edges` entende o fluxo) importa — onboarding, compliance, um
gráfico gerado automaticamente do grafo. Use um dynamic node quando o
NÚMERO de passos depende dos dados de um jeito que nenhuma lista fixa de
arestas — nem com `Route`, nem com fan-out fixo — consegue expressar, como
aqui: 1, 2 ou 4 passos, decidido em runtime. As duas formas não competem
pelo mesmo problema; a régua é "a topologia varia em CONTAGEM, não só em
QUAL DESTINO" — Lab 08 resolve o segundo caso, este lab resolve o
primeiro.

## Passo a passo

1. **Testes primeiro — TDD real sobre `planSteps`.**

   Antes da implementação real, `planSteps` foi deixada devolvendo sempre
   `[]Step{{Kind: StepCheck, RunTag: "pre"}}` — um plano de 1 passo
   ignorando a severidade — e os testes rodaram assim:

   ```
   go test ./labs/10-dynamic-nodes/ -run 'TestPlanSteps$' -v
   ```
   ```
   === RUN   TestPlanSteps
   === RUN   TestPlanSteps/healthy:_só_check
   === RUN   TestPlanSteps/degraded:_check_+_notify
       plan_test.go:113: planSteps({Service:checkout-api ErrorRatePct:4.2}) = [{Kind:check RunTag:pre}], want [{Kind:check RunTag:pre} {Kind:notify RunTag:notify}]
   === RUN   TestPlanSteps/outage:_check,_restart,_check,_notify
       plan_test.go:113: planSteps({Service:auth-gateway ErrorRatePct:71.5}) = [{Kind:check RunTag:pre}], want [{Kind:check RunTag:pre} {Kind:restart RunTag:restart} {Kind:check RunTag:post} {Kind:notify RunTag:notify}]
   --- FAIL: TestPlanSteps (0.00s)
       --- PASS: TestPlanSteps/healthy:_só_check (0.00s)
       --- FAIL: TestPlanSteps/degraded:_check_+_notify (0.00s)
       --- FAIL: TestPlanSteps/outage:_check,_restart,_check,_notify (0.00s)
   FAIL
   ```

   `healthy` já passava por acidente (1 passo é o próprio stub). Com a
   implementação real (o `switch` sobre `severityTier` em `plan.go`), os
   três voltam a passar:

   ```
   go test ./labs/10-dynamic-nodes/ -v
   ```
   ```
   ok  	github.com/fmnapoli/adk-go-labs/labs/10-dynamic-nodes	0.002s
   ```

   O pacote completo cobre `severityTier` (as bordas exatas 1.0/20.0),
   `parseIncident` (as mesmas classes de erro de `parseAlert`, Lab 07/08),
   `planSteps` (as três formas de plano) e, no nível do grafo,
   `TestGraph_TopologyVariesWithData`, `TestGraph_WithRunID_SameChildTwiceDistinctIdentity`
   e `TestGraph_BranchAndScope` — os três citados na Teoria acima.

2. **Dois incidentes, dois tamanhos de plano.**

   ```bash
   echo "auth-gateway 71.5" | make run-10
   ```
   ```
   Agent -> PLAYBOOK: auth-gateway (71.5% error rate, 4 step(s))
   - check: auth-gateway at 71.5% error rate (outage)
   - restart: restart issued for auth-gateway
   - check: auth-gateway at 71.5% error rate (outage)
   - notify: paged on-call for auth-gateway (outage, 71.5% error rate)
   ```

   ```bash
   echo "checkout-api 4.2" | make run-10
   ```
   ```
   Agent -> PLAYBOOK: checkout-api (4.2% error rate, 2 step(s))
   - check: checkout-api at 4.2% error rate (degraded)
   - notify: ticket opened for checkout-api (degraded, 4.2% error rate)
   ```

   4 passos contra 2 — o mesmo `responder`, dois números de `RunNode`
   diferentes, decidido só pelo `ErrorRatePct` de entrada. Um terceiro,
   para completude (`search-indexer`, saudável, o caso de 1 passo):

   ```bash
   echo "search-indexer 0.3" | make run-10
   ```
   ```
   Agent -> PLAYBOOK: search-indexer (0.3% error rate, 1 step(s))
   - check: search-indexer at 0.3% error rate (healthy)
   ```

3. **Exercício 3, de verdade.** Ver
   [`solucao/exercicio-3-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/10-dynamic-nodes/solucao/exercicio-3-quebrado) e a
   transcrição completa em [`solucao/README.md`](solucao/README.md) — o
   resumo está na seção Teoria acima ("`WithRunID` ausente: o que
   REALMENTE colide").

## Exercícios

1. *(fácil)* **Fan-out dinâmico sobre lista de tamanho variável.** Troque
   `Incident.Service string` por `Incident.Services []string` (um
   incidente pode afetar mais de um serviço — mude `parseIncident` para
   aceitar uma lista separada por vírgula, ex.:
   `"auth-gateway,checkout-api 71.5"`) e, no corpo de `responder`, rode o
   plano inteiro (o `for` sobre `planSteps`) uma vez POR serviço afetado.
   O tamanho dessa lista só existe depois de fazer `strings.Split` no
   input — um fan-out cujo grau nenhuma `[]workflow.Edge` estática (nem o
   fan-out de 3 investigadores fixos do Lab 09) conseguiria expressar.

   **Cuidado com o RunID aqui, e é o ponto do exercício.** A tentação é
   `workflow.WithRunID(service)`. Não faça: um plano SEV1 chama `check`
   duas vezes (`"pre"` e `"post"`), e com um RunID explícito você desliga
   o contador automático — as duas chamadas passam a ter o mesmo
   `childPath`, e a segunda recebe o resultado cacheado da primeira em
   vez de rodar. É exatamente a colisão do Exercício 3, reintroduzida por
   você. O identificador precisa ser único por **execução**, não por
   serviço:

   ```go
   workflow.WithRunID(service + "-" + step.RunTag)
   ```

   Escreva um teste que rode com 1, 2 e 3 serviços e confirme que o número
   de eventos `StepResult` cresce proporcionalmente — e faça-o falhar de
   propósito uma vez, usando `WithRunID(service)`, para ver a contagem
   ficar menor que a esperada.

2. *(fácil)* **`WithIsolationScope` e o histórico visível.** Adicione
   `workflow.WithIsolationScope("diagnostics")` às duas chamadas de
   `checkNode` (hoje sem scope nenhum) e rode `TestGraph_BranchAndScope`
   de novo — ele vai falhar, porque agora espera `checkPre.Scope == ""`.
   Ajuste a asserção para `"diagnostics"` e observe: `restart` continua
   com `Scope == incident.Service` (`"auth-gateway"`), diferente de
   `"diagnostics"` — dois filhos no MESMO branch (nenhum dos dois usa
   `WithUseSubBranch`), mas com escopos diferentes. Se algum deles fosse
   um `llmagent`, sua prompt history filtraria por
   `Event.IsolationScope == "diagnostics"` OU `== "auth-gateway"`,
   dependendo de qual dos dois estivesse rodando — nunca os dois ao mesmo
   tempo, mesmo os dois compartilhando `Branch`. Isso é o que "restringir
   por escopo, independente do branch" significa na prática, não só no
   godoc.

3. *(quebrado de propósito)* Ver
   [`solucao/exercicio-3-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/10-dynamic-nodes/solucao/exercicio-3-quebrado). Antes
   de olhar a solução, responda: rodar o mesmo nó filho duas vezes sem
   `workflow.WithRunID` — o que colide, e o que se observa? A resposta
   ingênua ("a segunda chamada bate na primeira") está incompleta — ver a
   seção Teoria acima ("`WithRunID` ausente") para a resposta real,
   confirmada rodando o exercício duas vezes (quebrado e com `FIX=1`).

4. *(o exercício central)* Pegue o grafo do Lab 08
   ([`08-routing/triage.go`](../08-routing/triage.go),
   [`08-routing/main.go`](../08-routing/main.go)) — `Start → classify →
   {page, ticket, ignore}`, `Route` decidindo qual das três dispara — e
   reescreva-o como um `NewDynamicNode` cujo corpo chama `classify(a)`
   direto (Go puro, sem `Route`) e despacha para `pageNode`/`ticketNode`/
   `ignoreNode` via `RunNode` num `switch`, sem `Default` nenhum (o
   `switch` sobre `string` já é total, ou você adiciona um `case` default
   que devolve erro). Rode os dois lados a lado com os três alertas do
   Passo a passo 2 do Lab 08 e confirme que o texto final é idêntico.
   Depois argumente, por escrito, em duas ou três frases: qual versão
   você manteria em produção, e por quê? (Pista: o Lab 08 mostrou que
   `Default` é uma rede de segurança que `workflow.New` não valida
   sozinha — mas pelo menos a LISTA de destinos possíveis é visível em
   `Config.Edges` sem rodar nada; a versão dynamic não tem essa
   propriedade, mesmo sendo estritamente menos código.)

## Critérios de sucesso

- **(a)** `go test ./labs/10-dynamic-nodes/ -v` passa, sem rede e sem
  infra — incluindo `TestGraph_TopologyVariesWithData` (o número de
  `RunNode` realmente muda: 1, 2, 4), `TestGraph_WithRunID_SameChildTwiceDistinctIdentity`
  (dois `NodeInfo.Path` distintos para o mesmo filho, mesma ativação) e
  `TestGraph_BranchAndScope` (a tabela Branch/Scope da Teoria, observada,
  não alegada).
- **(b)** Você viu o teste de `planSteps` falhar antes de implementar a
  função de verdade — Passo a passo 1 tem a transcrição real (stub de 1
  passo sempre, 2 dos 3 subtestes falhando) e a transcrição passando
  depois.
- **(c)** `go build ./...`, `go vet ./...` e `golangci-lint run ./...`
  (0 issues) passam para o módulo inteiro, não só este lab.
- **(d)** `make run-10` com dois incidentes de severidade diferente
  produz `PLAYBOOK:` com contagens de passo diferentes (4 para outage, 2
  para degraded) — Passo a passo 2 tem as duas transcrições completas.
- **(e)** Você rodou o Exercício 3 de verdade (não só leu a Teoria) e sabe
  descrever sem ambiguidade: (1) por que chamar o mesmo filho duas vezes
  NUMA SÓ ativação não colide (contador automático por nome), e (2) onde a
  colisão realmente acontece (retry re-ativa o dynamic node, o contador
  reinicia, `rehydrateCache` serve o resultado em cache da ativação
  anterior) — com os números reais (`restart real-execution #1` nas duas
  ativações, quebrado; `#1` depois `#2`, com `FIX=1`).

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `expected format "service errorRatePct" (2 fields), got N field(s)` | `parseIncident` (`plan.go`) espera exatamente dois campos — diferente de `parseAlert` (Lab 07/08), que espera três (`Incident` não tem `Message`). |
| `responder: unknown step kind "X"` | O `switch step.Kind` em `main.go` não cobre um `StepKind` novo — só acontece se você editar `plan.go` para introduzir um quarto `StepKind` sem adicionar o `case` correspondente em `main.go`; `planSteps` sozinha nunca produz isso, porque só usa os três `StepKind` declarados. |
| `workflow.RunNode: child "X" output type %T does not satisfy expected %T` | O tipo genérico passado para `RunNode[OUT]` não bate com o `OUT` do `*FunctionNode` de verdade — erro de runtime, não de compilação, porque a assinatura de `RunNode` aceita qualquer `OUT` (ver Conceitos). Confira que o `*workflow.FunctionNode` foi construído com o mesmo tipo de saída que a chamada `RunNode[...]` declara. |
| `go run ./labs/10-dynamic-nodes/solucao/exercicio-3-quebrado console` sempre imprime `BROKEN:`, nunca `FIXED:` | Esperado sem `FIX=1` — ver a seção Teoria/`solucao/README.md`. Rode com `FIX=1 go run ...` para ver a versão consertada. |
| `restart real-execution #1` aparece duas vezes seguidas no exercício 3 quebrado | Comportamento CORRETO do exercício, não um bug — é exatamente a colisão que o Exercício 3 pede para observar (ver Teoria). |
| `misspell: "colateral" is a misspelling of "collateral"` no `golangci-lint` | Falso positivo do `misspell` (só conhece inglês) contra a palavra em português "colateral" — adicionada a `ignore-rules` em `.golangci.yml`, mesmo padrão das outras palavras pt-BR já ignoradas ali. |

## Próximo lab

[Lab 11 — Human-in-the-loop](../11-human-in-the-loop/README.md)
