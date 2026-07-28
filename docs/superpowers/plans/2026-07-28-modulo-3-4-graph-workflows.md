# Módulos 3 e 4 — Orquestração e graph workflows (Labs 06–11) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implementar o Lab 06 (workflow agents clássicos, a ponte do 1.x) e os Labs 07–11 (grafos: básico, routing, fan-out/fan-in, dynamic nodes, human-in-the-loop), que são o núcleo do ADK 2.0.

**Architecture:** O Lab 06 usa `agent/workflowagents/{sequentialagent,parallelagent,loopagent}` — a orquestração declarativa pré-2.0, onde a topologia é implícita na estrutura. Os Labs 07–11 usam `workflow` + `agent/workflowagent`, onde a topologia é um grafo explícito de `Node` e `Edge` e o grafo **é** um `agent.Agent`. A progressão é deliberada: 06 mostra o limite do modelo antigo, 07 mostra o novo, 08–11 acrescentam um recurso por lab.

**Tech Stack:** Go 1.26.5, `google.golang.org/adk/v2 v2.1.0`. Nenhuma dependência nova.

---

## Global Constraints

Herdadas dos Módulos 1 e 2, igualmente vinculantes.

- **Module path:** `github.com/fmnapoli/adk-go-labs`. **ADK pinado em `v2.1.0`**; clone de referência em `reference/adk-go` no tag `v2.1.0`.
- **Nunca inventar API.** Confirmar toda assinatura no clone antes de escrever. Citar **linha de declaração**, nunca doc comment.
- **Idioma, por intenção:** pt-BR para READMEs e blocos didáticos de `labs/NN-*/main.go`. Inglês para identificadores Go, nomes de nós/agentes/tools, e todo texto lido pelo LLM (`Instruction`, `Description`, tags `jsonschema`). Pacotes de biblioteca (`internal/`, `labs/05-*/rag/`) são inteiramente em inglês.
- **Todo README de lab tem exatamente estas oito seções, nesta ordem:** `## Objetivo`, `## Conceitos`, `## Teoria`, `## Passo a passo`, `## Exercícios`, `## Critérios de sucesso`, `## Troubleshooting`, `## Próximo lab`. Tabela de Conceitos no formato `| Símbolo | Onde |` com links relativos e âncora `#L`.
- **A partir do Lab 07, todo lab tem pelo menos um exercício "quebrado de propósito"** — código com bug conceitual a diagnosticar, com a solução em `solucao/`. Este plano especifica qual bug em cada lab.
- **Critérios de sucesso observáveis e determinísticos.** Nunca depender de exatidão factual do LLM. Grafos são uma dádiva aqui: a maior parte dos labs 07–11 roda **sem LLM nenhum**, então os critérios podem ser asserções de teste.
- **Soluções só em `labs/NN-nome/solucao/`.** Duplicação lá é intencional e aprovada pelo dono do repo; não fatorar.
- **`make test` tem de passar sem rede e sem infra.** Nada nestes labs precisa de Qdrant.
- **`golangci-lint run ./...` em 0 issues**, plain e `--build-tags=integration`. Falsos positivos de `misspell` em pt-BR: estender `ignore-rules` em `.golangci.yml`.
- **Não commitar** `.env`, `reference/`, `.superpowers/`, `*.db`, `/data/`.

## API de referência confirmada (v2.1.0)

Verificada no clone. Usar exatamente estas formas.

```go
// ---------- Lab 06: workflow agents clássicos ----------
// agent/workflowagents/{sequentialagent,parallelagent,loopagent}/agent.go:{46,45,45}
func New(cfg Config) (agent.Agent, error)
type Config struct {
    AgentConfig   agent.Config // Name, Description, SubAgents, callbacks
    MaxIterations uint         // SÓ no loopagent. 0 = roda até alguém escalar.
}
// tool/exitlooptool/tool.go:33 — note que devolve (tool.Tool, error), não só tool.Tool
func New() (tool.Tool, error)

// ---------- Labs 07–11: o grafo ----------
// workflow/function_node.go:61
func NewFunctionNode[IN, OUT any](name string, fn func(ctx agent.Context, input IN) (OUT, error), cfg NodeConfig) *FunctionNode
// workflow/function_node.go:91 — ESTE é o nó que emite rotas; assinatura de handler diferente
func NewEmittingFunctionNode[IN, OUT any](name string, fn EmittingFunctionFn[IN, OUT], cfg NodeConfig) *FunctionNode
// EmittingFunctionFn == func(ctx agent.Context, in IN, emit func(*session.Event) error) (OUT, error)

// workflow/agent_node.go:86 / :80
func NewAgentNode(a agent.Agent, cfg NodeConfig) (*AgentNode, error)
func NewAgentNodeTyped[Input, Output any](a agent.Agent, cfg NodeConfig) (*AgentNode, error)
// workflow/tool_node.go:90
func NewToolNode(t tool.Tool, cfg NodeConfig) (*ToolNode, error)
// workflow/join_node.go:42
func NewJoinNode(name string) *JoinNode
// workflow/dynamic_node.go:48
func NewDynamicNode[IN, OUT any](name string, fn DynamicFn[IN, OUT], cfg NodeConfig) Node
// DynamicFn[IN, OUT] == func(ctx agent.Context, in IN, emit func(*session.Event) error) (OUT, error)

// workflow/edgebuilder.go:{71,83,28,36,42,50,58,66}
func Chain(nodes ...Node) []Edge
func Concat(items ...any) []Edge
func (b *EdgeBuilder) Add(from, to Node) *EdgeBuilder
func (b *EdgeBuilder) AddRoute(from, to Node, route Route) *EdgeBuilder
func (b *EdgeBuilder) AddFanOut(from Node, to ...Node) *EdgeBuilder
func (b *EdgeBuilder) AddFanIn(to Node, from ...Node) *EdgeBuilder
func (b *EdgeBuilder) AddRoutes(from Node, routes map[string]Node) *EdgeBuilder // envolve só StringRoute
func (b *EdgeBuilder) Build() []Edge

// workflow/workflow.go:{60,74,81,88,95,109,116,124,198}
type Route interface{ Matches(event *session.Event) bool }
type StringRoute string      // tipo, não função: workflow.StringRoute("urgent")
type IntRoute int
type BoolRoute bool
type MultiRoute[T comparable] []T
var Default Route            // casa quando NENHUMA rota concreta casa
type Edge struct{ From, To Node; Route Route }
var Start Node               // sentinela de entrada
func WithMaxConcurrency(n int) Option   // opção do WORKFLOW, não do nó

// Um nó sinaliza rota escrevendo no evento que emite:
//   ev := session.NewEvent(ctx, ctx.InvocationID())
//   ev.Routes = []string{"urgent"}   // session/session.go:126, []string
//   ev.Output = payload              // vira o input tipado do sucessor
//   emit(ev)

// agent/workflowagent/workflow.go:{32,47}
func New(cfg Config) (agent.Agent, error)
type Config struct {
    Name, Description string
    SubAgents []agent.Agent
    BeforeAgentCallbacks []agent.BeforeAgentCallback
    AfterAgentCallbacks  []agent.AfterAgentCallback
    Edges []workflow.Edge
}

// ---------- Lab 10: dynamic ----------
// workflow/run_node.go:126 e opções em :45,61,69,84,91,99,111
func RunNode[OUT any](ctx agent.Context, child Node, input any, opts ...RunNodeOption) (OUT, error)
func WithRunID(id string) RunNodeOption
func WithUseSubBranch() RunNodeOption
func WithUseAsOutput() RunNodeOption
func WithOverrideBranch(branch string) RunNodeOption
func WithIsolationScope(scope string) RunNodeOption
func WithIsolationScopeFromNodePath() RunNodeOption
func WithRaiseOnWait() RunNodeOption

// ---------- Lab 11: HITL ----------
// workflow/request_input.go:{72,123}
func NewRequestInputEvent(ctx agent.InvocationContext, req session.RequestInput) *session.Event
func ResumeOrRequestInput(ctx agent.Context, emit func(*session.Event) error, req session.RequestInput) (any, error)
// workflow/resume.go:{34,43,73}
var ErrInvalidResumeResponse = errors.New("workflow: resume response does not match request schema")
var ErrNothingToResume       = errors.New("workflow: no waiting node matched the supplied responses")
func (w *Workflow) Resume(...)

// ---------- NodeConfig (usado em todos; RetryConfig é do Lab 14) ----------
// workflow/config.go:55
type NodeConfig struct {
    ParallelWorker bool    // roda o nó em paralelo por item de um input tipo lista
    RerunOnResume  *bool   // &true = re-entry; &false = handoff; nil = engine decide (hoje handoff)
    WaitForOutput  *bool
    // ... RetryConfig, Timeout e demais campos: LER A FONTE antes de usar
}
func DefaultRetryConfig() *RetryConfig
```

**Exemplos oficiais a consultar** (`reference/adk-go/examples/workflow/`): `basic`, `routing/{string,int,llm}`, `complex` (fan-out + join), `dynamic/{basic,hitl,llm}`, `hitl_simple`, `hitl_rerun`. O `README.md` de cada um traz diagrama e sessão de exemplo.

---

### Task 1: Lab 06 — Workflow agents clássicos (a ponte)

Mostra a orquestração declarativa do 1.x e, no fim, por que ela não bastou — motivando o grafo.

**Files:**
- Create: `labs/06-workflow-agents/main.go`
- Create: `labs/06-workflow-agents/checks.go`
- Create: `labs/06-workflow-agents/checks_test.go`
- Create: `labs/06-workflow-agents/README.md`
- Create: `labs/06-workflow-agents/solucao/README.md`
- Create: `labs/06-workflow-agents/solucao/exercicio-3-loop/main.go`

**Interfaces:**
- Consumes: `labkit.MustModel(ctx)`.
- Produces:
  - `type CheckResult struct { Name string; Passed bool; Detail string }`
  - `func runPreflightChecks(service string) []CheckResult` — função pura sobre um fixture, determinística
  - `func summarize(results []CheckResult) (passed, failed int, blocking bool)`

- [ ] **Step 1: Escrever `checks_test.go` (falha primeiro)**

Testar `runPreflightChecks` e `summarize` como funções puras: serviço conhecido devolve N checks; serviço desconhecido devolve um único check falho explicando; `summarize` conta certo e marca `blocking` quando um check crítico falha; `summarize` de slice vazio não entra em pânico e devolve `blocking=false`.

- [ ] **Step 2: Rodar → FAIL com `undefined:`**

- [ ] **Step 3: Escrever `checks.go`**

Fixture de pré-checagens de deploy para os serviços do `serviceFleet` do Lab 01 (`checkout-api`, `payments-worker`, `search-indexer`, `auth-gateway`). Consistente com o corpus do Lab 05 — ler `labs/05-rag-fundamentos/corpus/` antes e não contradizer.

- [ ] **Step 4: Rodar → PASS**

- [ ] **Step 5: Escrever `main.go`**

Três agentes LLM pequenos (`risk_assessor`, `rollout_planner`, `comms_drafter`) compostos de três formas, selecionadas por env `ADK_LAB_WORKFLOW` (`sequential` default, `parallel`, `loop`):

- `sequentialagent.New` — cada um vê a saída do anterior via `OutputKey` + template na `Instruction` (mecânica do Lab 03).
- `parallelagent.New` — os três rodam concorrentes sobre a mesma entrada; observar que **não** enxergam uns aos outros.
- `loopagent.New` com `MaxIterations` e `exitlooptool` — um agente crítico repete até aprovar ou estourar o teto.

**Confirmar na fonte antes de escrever:** `agent.Config` embutido em `workflowagents.Config` (campo `AgentConfig`) — quais campos são obrigatórios; e como `exitlooptool` sinaliza a saída do loop (ler `tool/exitlooptool/tool.go` e o teste ao lado). `exitlooptool.New()` devolve `(tool.Tool, error)` — tratar o erro.

- [ ] **Step 6: Rodar os três modos de ponta a ponta**

```bash
for m in sequential parallel loop; do
  echo "== $m =="; ADK_LAB_WORKFLOW=$m sh -c 'echo "vamos fazer deploy do checkout-api" | make run-06'
done
```
Registrar a saída real dos três. No modo loop, confirmar que ele termina — por `exitlooptool` ou por `MaxIterations`, e dizer qual dos dois ocorreu.

- [ ] **Step 7: README (oito seções)**

- **Teoria** — a topologia aqui é **implícita**: sequential encadeia, parallel espalha, loop repete. Não há como expressar "se X então Y senão Z" sem aninhar agentes. Mermaid comparando as três formas, e um parágrafo final apontando o limite que o Lab 07 resolve.
- **Exercícios** (4): (1) trocar a ordem no sequential e observar o efeito do `OutputKey`; (2) provar que os sub-agentes do parallel não veem a saída um do outro; (3) *(quebrado de propósito, antecipado)* um loop **sem** `MaxIterations` e **sem** `exitlooptool` — descobrir o que acontece e por quê; (4) tentar expressar um condicional com estes três agentes e escrever por que não dá.
- **Critérios de sucesso** — testes passam; os três modos rodam; você consegue dizer qual das três formas não consegue expressar um `if`.
- **Próximo lab** — `[Lab 07 — Graph workflow básico](../07-graph-basico/README.md)`

- [ ] **Step 8: Solução do exercício 3 + commit**

```bash
go build ./labs/06-workflow-agents/... && go test ./labs/06-workflow-agents/
git add labs/06-workflow-agents/ && git commit -m "feat(lab06): workflow agents sequential, parallel e loop como ponte para grafos"
```

---

### Task 2: Lab 07 — Graph workflow básico

O princípio central do 2.0: **um grafo é um agente**. Sem LLM — o grafo inteiro roda com funções puras, o que o torna testável de verdade.

**Files:**
- Create: `labs/07-graph-basico/main.go`
- Create: `labs/07-graph-basico/nodes.go`
- Create: `labs/07-graph-basico/nodes_test.go`
- Create: `labs/07-graph-basico/README.md`
- Create: `labs/07-graph-basico/solucao/README.md`
- Create: `labs/07-graph-basico/solucao/exercicio-3-quebrado/main.go`

**Interfaces:**
- Produces:
  - `type Alert struct { Service, Message string; ErrorRatePct float64 }`
  - `type Enriched struct { Alert Alert; Severity string; Runbook string }`
  - `func parseAlert(raw string) (Alert, error)` — pura
  - `func enrich(a Alert) Enriched` — pura
  - `func render(e Enriched) string` — pura

- [ ] **Step 1: `nodes_test.go` (falha primeiro)**

As três funções puras em tabela: `parseAlert` aceita o formato do lab e rejeita malformados (campo faltando, taxa não numérica, taxa fora de [0,100]); `enrich` mapeia taxa→severidade nos limiares corretos, inclusive nas bordas exatas; `render` inclui serviço, severidade e runbook.

**Mais um teste do grafo inteiro, sem LLM:** montar o `workflowagent` e rodá-lo sobre uma entrada, asseverando a saída final. Isto exige descobrir como executar um `agent.Agent` programaticamente fora do launcher — **ler `reference/adk-go/runner/` e os testes em `workflow/workflow_test.go`** para o padrão real, e registrá-lo no relatório. Este padrão é reusado nos Labs 08–11, então vale investir nele aqui.

- [ ] **Step 2: → FAIL** — [ ] **Step 3: `nodes.go`** — [ ] **Step 4: → PASS**

- [ ] **Step 5: `main.go`**

```
Start → parse → enrich → render
```
com `workflow.NewFunctionNode` para cada um, `workflow.Chain(workflow.Start, parse, enrich, render)` e `workflowagent.New`. Cabeçalho didático em pt-BR explicando: o retorno de um nó vira o input tipado do próximo; o grafo resultante é um `agent.Agent` como qualquer outro, então pode virar sub-agente ou nó de outro grafo — é isso que "um grafo é um agente" compra.

- [ ] **Step 6: Rodar** — `echo "checkout-api latency 4.2" | make run-07`, saída real no relatório.

- [ ] **Step 7: README**

- **Teoria** — nó, aresta, `Start`; tipagem entre nós; e por que a topologia explícita é melhor que a implícita do Lab 06. Mermaid do encadeamento.
- **Exercícios** (4): (1) inserir um quarto nó no meio sem tocar nos demais; (2) trocar `Chain` por `EdgeBuilder.Add` e obter o mesmo grafo; (3) *(quebrado de propósito)* **o tipo de saída de um nó não casa com o de entrada do seguinte** — rodar, ler o erro e explicar em que momento ele aparece (construção do grafo ou execução?); (4) embrulhar o grafo inteiro como sub-agente de um `llmagent` e provar que "um grafo é um agente".
- **Critérios de sucesso** — testes passam, incluindo o do grafo completo **sem LLM**; o exercício 3 te deu um erro que você sabe localizar.

- [ ] **Step 8: Solução + commit**

---

### Task 3: Lab 08 — Routing

Despacho condicional determinístico, e o padrão LLM-as-router.

**Files:** `labs/08-routing/{main.go,triage.go,triage_test.go,README.md}`, `solucao/{README.md,exercicio-2-sem-default/main.go,exercicio-4-llm-router/main.go}`

**Interfaces:**
- Produces: `func classify(a Alert) string` — pura, devolve `"page"|"ticket"|"ignore"`; e as constantes de rota.

- [ ] **Step 1–4: TDD sobre `classify`**

Tabela cobrindo os três destinos, as bordas exatas dos limiares, e entrada inesperada (serviço desconhecido → rota de fallback). O teste do grafo completo (padrão descoberto na Task 2) deve asseverar que cada classe **realmente** chega no nó certo, não só que `classify` devolve a string certa — é a diferença entre testar a função e testar o roteamento.

- [ ] **Step 5: `main.go`**

Nó classificador com `workflow.NewEmittingFunctionNode` que faz:
```go
ev := session.NewEvent(ctx, ctx.InvocationID())
ev.Routes = []string{classify(in)}
ev.Output = in
emit(ev)
```
e arestas com `EdgeBuilder.AddRoute(classifier, pageNode, workflow.StringRoute("page"))` etc., **mais uma aresta `workflow.Default`** para o caso de nenhuma rota casar.

Segundo modo (env `ADK_LAB_ROUTER=llm`): o classificador é um `llmagent` com `OutputSchema` restrito (Lab 02) exposto via `workflow.NewAgentNode`, mas **quem despacha continua sendo o grafo**. O ponto pedagógico: o LLM classifica, o grafo decide — o não-determinismo fica confinado a uma decisão auditável.

- [ ] **Step 6: Rodar os dois modos.**

- [ ] **Step 7: README**

- **Teoria** — `Routes []string` no evento, `StringRoute`/`IntRoute`/`BoolRoute`/`MultiRoute`, e `Default` como rede de segurança. Deixar explícito que `AddRoutes` (mapa) só constrói `StringRoute` — para `IntRoute`/`BoolRoute` é `AddRoute` um a um. Mermaid do fan de rotas.
- **Exercícios** (4): (1) acrescentar uma quarta classe; (2) *(quebrado de propósito)* **remover a aresta `Default`** e mandar uma entrada que não casa nenhuma rota — o que acontece com a execução? Ela erra, trava ou termina em silêncio? Diagnosticar e comparar com sua previsão; (3) trocar `StringRoute` por `IntRoute` sobre um score numérico; (4) implementar o LLM-as-router e medir: em quantas de 10 entradas ele classifica igual à função pura?
- **Critérios de sucesso** — determinísticos, via teste do grafo; para o modo LLM, o critério é "o grafo despachou para o nó que a rota emitida indicava", não "o LLM acertou".

---

### Task 4: Lab 09 — Fan-out / fan-in

Paralelismo com barreira, e isolamento de histórico entre ramos.

**Files:** `labs/09-fanout-fanin/{main.go,investigators.go,investigators_test.go,README.md}`, `solucao/{README.md,exercicio-2-sem-join/main.go}`

- [ ] **Steps 1–4: TDD**

Funções puras dos três investigadores (métricas, deploys, dependências) sobre fixtures, mais um consolidador `merge(findings []Finding) Report` que **precisa ser determinístico independentemente da ordem de chegada** — testar com as entradas embaralhadas e exigir a mesma saída. Este é o teste que pega o bug clássico de fan-in.

- [ ] **Step 5: `main.go`**

`EdgeBuilder.AddFanOut(dispatch, m, d, dep)` → três nós → `AddFanIn(join, m, d, dep)` com `workflow.NewJoinNode("join")` → nó consolidador. `WithMaxConcurrency` aplicado no workflow.

**Verificar na fonte antes de escrever:** como o `JoinNode` entrega as saídas dos ramos ao sucessor (qual o tipo do input agregado) e como `WithMaxConcurrency` é passado — é `Option` do workflow, e `workflowagent.Config` não tem campo de options, então descobrir o caminho real (`workflow.New`? outro construtor?) e registrar. Ler `examples/workflow/complex/`.

- [ ] **Step 6: Rodar; medir o efeito de `WithMaxConcurrency(1)` vs `(3)` no tempo de parede** com nós que dormem — evidência real de paralelismo, não alegação.

- [ ] **Step 7: README**

- **Teoria** — fan-out não é paralelismo grátis: precisa de barreira, e a barreira é o `JoinNode`. Isolamento de histórico entre ramos (`Branch`, `IsolationScope`) — por que um investigador não deve ver o raciocínio do outro. Mermaid.
- **Exercícios** (4): (1) acrescentar um quarto investigador; (2) *(quebrado de propósito)* **fan-out sem fan-in** — os ramos convergem direto no consolidador sem `JoinNode`. Quantas vezes o consolidador roda? Por quê?; (3) tornar `merge` dependente da ordem e observar a saída variar entre execuções; (4) `WithMaxConcurrency(1)` e explicar quando limitar concorrência é a escolha certa.

---

### Task 5: Lab 10 — Dynamic nodes

Quando a topologia só é conhecida em runtime, orquestra-se em Go puro.

**Files:** `labs/10-dynamic-nodes/{main.go,plan.go,plan_test.go,README.md}`, `solucao/{README.md,exercicio-3-quebrado/main.go}`

- [ ] **Steps 1–4: TDD** sobre `func planSteps(incident Incident) []Step` — pura, decide dinamicamente quantos e quais passos rodar.

- [ ] **Step 5: `main.go`**

`workflow.NewDynamicNode` cujo corpo faz um `for` sobre `planSteps(...)` chamando `workflow.RunNode[T](ctx, child, input, opts...)`. Demonstrar as três opções que o lab ensina: `WithRunID` (executar o **mesmo** nó várias vezes com identidades distintas), `WithUseSubBranch` e `WithIsolationScope`.

**Ler `examples/workflow/dynamic/{basic,llm}` antes.** `RunNode` é genérico no tipo de saída — a inferência importa. E `NewDynamicNode` devolve `Node`, não `*DynamicNode`.

- [ ] **Step 6: Rodar** com dois incidentes que produzem planos de tamanhos diferentes, provando que a topologia varia.

- [ ] **Step 7: README**

- **Teoria** — a linha divisória: grafo estático quando a topologia é conhecida e você quer auditá-la; dynamic quando ela depende dos dados. O custo: o que é dinâmico não aparece no diagrama nem no trace da mesma forma. Explicar para que serve cada opção, com o sintoma de esquecê-la (`WithRunID` ausente ao rodar o mesmo nó duas vezes é o caso a destacar).
- **Exercícios** (4): (1) fan-out dinâmico sobre lista de tamanho variável; (2) usar `WithIsolationScope` e observar a mudança no histórico visível; (3) *(quebrado de propósito)* **rodar o mesmo nó duas vezes sem `WithRunID`** — o que colide, e o que se observa?; (4) reescrever um grafo estático do Lab 08 como dynamic e argumentar qual versão você manteria.

---

### Task 6: Lab 11 — Human-in-the-loop

Pausar durável, retomar por handoff ou re-entry, sobreviver a restart do processo.

**Files:** `labs/11-human-in-the-loop/{main.go,approval.go,approval_test.go,README.md}`, `solucao/{README.md,exercicio-3-reentry/main.go,exercicio-4-quebrado/main.go}`

- [ ] **Steps 1–4: TDD** sobre a validação da resposta humana: `func parseApproval(raw any) (Approval, error)` — aceita a forma do schema, rejeita ausente/malformada/valor fora do enum. É o que protege contra `ErrInvalidResumeResponse`.

- [ ] **Step 5: `main.go`**

Grafo: `plan → approve (HITL) → execute`. O nó `approve` emite `workflow.NewRequestInputEvent` com um `session.RequestInput` que carrega schema de resposta. Modo por env `ADK_LAB_HITL` (`handoff` default, `reentry`) alternando `NodeConfig.RerunOnResume`.

**Ler `examples/workflow/hitl_simple` e `hitl_rerun`, e `workflow/request_input.go` + `resume.go` inteiros antes de escrever.** Esta é a API mais sutil do módulo. Determinar e documentar: o que é o InterruptID e de onde vem; como o console launcher entrega a resposta (`cmd/launcher/console/hitl.go` existe — lê-lo); e o que exatamente `ctx.ResumedInput` devolve no modo re-entry.

- [ ] **Step 6: Provar durabilidade de verdade**

Com `session/database` (SQLite, Lab 03): iniciar, pausar no `approve`, **matar o processo**, subir de novo, retomar e concluir. Se o console launcher não permitir isso diretamente, usar o modo `resume <id>` que o Lab 03 implementou, ou escrever o driver mínimo — e documentar o mecanismo real. Colar a saída.

- [ ] **Step 7: README**

- **Teoria** — a tabela handoff vs re-entry (o que roda de novo, o que o nó recebe, quando escolher cada um), o InterruptID, e por que HITL durável exige `session.Service` persistente. Mermaid com a pausa e as duas formas de retomada.
- **Exercícios** (4): (1) mudar o schema de resposta e observar `ErrInvalidResumeResponse`; (2) provocar `ErrNothingToResume`; (3) migrar de handoff para re-entry e descrever a diferença observada; (4) *(quebrado de propósito)* **resume não idempotente** — o nó de execução tem efeito colateral e o modo re-entry o repete. Detectar e propor a correção.

---

### Task 7: Fechamento dos Módulos 3 e 4

- [ ] **Step 1:** `README.md` — marcar 06–11 como implementados.
- [ ] **Step 2:** `CLAUDE.md` — perguntas de verificação dos Labs 06–11, conceituais. Sugestões: "por que o Lab 06 não consegue expressar um `if`?"; "onde vive o estado de uma execução de grafo — no agente ou na sessão?"; "o que acontece quando nenhuma rota casa e não há `Default`?"; "por que um fan-out sem `JoinNode` roda o sucessor mais de uma vez?"; "quando `WithRunID` deixa de ser opcional?"; "qual a diferença observável entre handoff e re-entry?"
- [ ] **Step 3:** `PROGRESS.md` — labs 06–11, achados e divergências de API.
- [ ] **Step 4: Validação**

```bash
go build ./... && go vet ./... && go test ./... && golangci-lint run ./...
git status --porcelain && git ls-files | grep -E '^\.env$|^reference/|\.db$'
```
Todo link relativo em `labs/*/README.md` e no README raiz resolve.

- [ ] **Step 5:** commit.

---

## Notas de verificação

Registrar divergências entre o assumido aqui e a fonte. Os Módulos 5–7 herdam estas notas.

_(vazio até a Task 1 rodar)_

## Fora do escopo

- `RetryConfig`/`Timeout` por nó e o plugin `retryandreflect` — Lab 14.
- Callbacks, plugins e `toolconfirmation` — Lab 15.
- Modos de agente e `agenttool` — Lab 16.
