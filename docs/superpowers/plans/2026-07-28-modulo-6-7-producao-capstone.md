# Módulos 6 e 7 — Produção e capstone (Labs 14–19) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implementar os Labs 14 (resiliência e reflexão), 15 (guardrails), 16 (modos e multi-agente), 17 (MCP), 18 (telemetria) e 19 (capstone SRE), fechando o curso.

**Architecture:** O Módulo 6 acrescenta as camadas que separam um protótipo de um sistema: retry e timeout por nó, callbacks e plugins como pontos de interceptação, aprovação de tools sensíveis, composição multi-agente, tools externas via MCP e observabilidade. O Lab 19 não introduz conceito novo — ele obriga a usar todos juntos num só sistema.

**Tech Stack:** Go 1.26.5, `google.golang.org/adk/v2 v2.1.0`, mais o que os labs anteriores já trouxeram (`qdrant/go-client`, `genai`, `glebarez/sqlite`). Nenhuma dependência nova prevista; o Lab 17 pode precisar de um MCP server externo — ver a task.

---

## Global Constraints

- **Module path** `github.com/fmnapoli/adk-go-labs`; **ADK pinado em `v2.1.0`**; clone em `reference/adk-go` no tag `v2.1.0`.
- **Nunca inventar API.** Confirmar no clone antes de escrever; citar **linha de declaração**.
- **Idioma por intenção:** pt-BR nos READMEs e nos blocos didáticos de `labs/NN-*/main.go`; inglês em identificadores Go, nomes de nós/agentes/tools, no pacote `rag` (biblioteca) e em tudo que o LLM lê.
- **README: exatamente oito seções, nesta ordem** — `Objetivo`, `Conceitos`, `Teoria`, `Passo a passo`, `Exercícios`, `Critérios de sucesso`, `Troubleshooting`, `Próximo lab`. Tabela de Conceitos em `| Símbolo | Onde |` com links relativos e âncora `#L`, marcando o que **não** é do ADK.
- **Exercício quebrado de propósito obrigatório em cada lab.**
- **Critérios de sucesso observáveis e determinísticos.** Nunca "o LLM respondeu certo".
- **Soluções só em `labs/NN-nome/solucao/`;** duplicação lá é intencional e aprovada.
- **`make test` passa sem rede e sem infra.** Tudo que precisa de Qdrant, MCP server ou LLM fica atrás de `//go:build integration`.
- **`golangci-lint run ./...` em 0 issues**, plain e `--build-tags=integration`.
- **Não commitar** `.env`, `reference/`, `*.db`, `/data/`, nem binários soltos.
- **Nunca imprimir valor de variável que possa conter chave.** Testar por vazio sem ecoar.

## Estado herdado — reusar, não redescobrir

**Grafo (Módulo 4):**
- Só `NewEmittingFunctionNode` seta rotas; handler recebe `emit func(*session.Event) error`.
- **Visibilidade da saída depende do construtor:** `NewFunctionNode` devolvendo `string` preenche só `Event.Output`; `NewEmittingFunctionNode` também promove `string` a `Event.Content`. O console trava no primeiro evento com `Content` e só cai para `Output` se nenhum teve. **Nó terminal com o construtor errado fica invisível.**
- `workflow.StringRoute` é tipo; `workflow.Default` é var. Sem `Default`, rota não casada morre em **silêncio**.
- Validação de construção cobre **forma** apenas (fan-in sem `JoinNode` → `ErrUnsupportedFanIn`); tipo e cobertura de rota falham na execução.
- `AgentNode` com `OutputSchema` entrega `ev.Output` como `map[string]any`.
- `WithMaxConcurrency` é inalcançável via `workflowagent.Config`; desvio: `agent.New(agent.Config{Run: w.Run})`.
- Grafo em teste sem LLM: `runner.NewInMemory(app, agent)` + `(*Runner).Run(ctx, userID, sessionID, *genai.Content, agent.RunConfig{})`. `runner.New(runner.Config{...})` quando precisar injetar serviços.
- Colisão de `WithRunID` acontece **entre ativações** da mesma invocação, não dentro de uma.
- Chave `temp:` fixa **não** reseta entre invocações da mesma sessão — escopar por `ctx.InvocationID()`.

**Estado e RAG:** `ctx.State().Set` grava delta no evento; `[]string` volta como `[]any` do SQLite; console hardcoda `appName="console_app"`/`userID="console_user"`; `rag.Retriever`/`HybridStore`/`NewRerankingRetriever` prontos; score é sempre similaridade; vetores nomeados no Qdrant usam `NewVectorDense`/`NewVectorSparse` + `NewVectorsMap`.

## API confirmada (v2.1.0)

```go
// ---- Lab 14 ----
// workflow/config.go:{76,80,110,44}
type NodeConfig struct { RetryConfig *RetryConfig; Timeout time.Duration; /* ... */ }
type RetryConfig struct {
    MaxAttempts   int            // 0 ou 1 = sem retry; default 5
    InitialDelay  time.Duration  // default 1s
    MaxDelay      time.Duration  // default 60s
    BackoffFactor float64        // 1.0 = constante; 2.0 = exponencial clássico
    Jitter        float64        // [0,1]; delay amostrado em delay*(1 ± Jitter)
    ShouldRetry   func(error) bool
}
func DefaultRetryConfig() *RetryConfig
// plugin/retryandreflect/plugin.go:96
func New(opts ...PluginOption) (*plugin.Plugin, error)
// workflow/resume.go:{34,43}
var ErrInvalidResumeResponse, ErrNothingToResume error

// ---- Lab 15 ----
// plugin/plugin.go:{26,50} — um Plugin é o MESMO conjunto de callbacks do llmagent, só que global
type Config struct {
    Name string
    OnUserMessageCallback OnUserMessageCallback
    OnEventCallback       OnEventCallback
    BeforeRunCallback     BeforeRunCallback
    AfterRunCallback      AfterRunCallback
    BeforeAgentCallback   agent.BeforeAgentCallback
    AfterAgentCallback    agent.AfterAgentCallback
    BeforeModelCallback   llmagent.BeforeModelCallback
    AfterModelCallback    llmagent.AfterModelCallback
    OnModelErrorCallback  llmagent.OnModelErrorCallback
    BeforeToolCallback    llmagent.BeforeToolCallback
    AfterToolCallback     llmagent.AfterToolCallback
    OnToolErrorCallback   llmagent.OnToolErrorCallback
    CloseFunc             func() error
}
func New(cfg Config) (*Plugin, error)
// plugin/loggingplugin/logging_plugin.go:44
func New(name string) (*plugin.Plugin, error)
// runner/runner.go:61 — chega no launcher via launcher.Config.PluginConfig
type PluginConfig struct { Plugins []*plugin.Plugin; CloseTimeout time.Duration }
// tool/toolconfirmation/tool_confirmation.go:{50,86}
type ToolConfirmation struct{ /* ler a fonte */ }
func OriginalCallFrom(functionCall *genai.FunctionCall) (*genai.FunctionCall, error)
// functiontool.Config já tem RequireConfirmation bool e RequireConfirmationProvider any

// ---- Lab 16 ----
// agent/llmagent/llmagent.go:{336-360}
const ModeUnset, ModeChat, ModeTask, ModeSingleTurn
// tool/agenttool/agent_tool.go:{47,55}
func New(agent agent.Agent, cfg *Config) tool.Tool

// ---- Lab 17 ----
// tool/mcptoolset/set.go:{51,98}
func New(cfg Config) (tool.Toolset, error)
// llmagent.Config.Toolsets []tool.Toolset é onde entra

// ---- Lab 18 ----
// telemetry/telemetry.go:{114,53,37}
func New(ctx context.Context, opts ...Option) (*Providers, error)
func (t *Providers) SetGlobalOtelProviders()
func (t *Providers) Shutdown(ctx context.Context) error
// launcher.Config.TelemetryOptions []telemetry.Option
```

**A confirmar antes de escrever, em cada task:** as `PluginOption` de `retryandreflect`; a forma exata de `ToolConfirmation` e do fluxo de aprovação; `agenttool.Config`; `mcptoolset.Config`; e as `telemetry.Option` disponíveis. **A fonte vence este plano.**

---

### Task 1: Lab 14 — Resiliência e reflexão

**Files:** `labs/14-resiliencia-reflexao/{main.go,flaky.go,flaky_test.go,README.md}`, `solucao/{README.md,exercicio-3-quebrado/main.go}`

- [ ] **Steps 1–4 (TDD):** funções puras — um `flakyCall(attempt int) error` determinístico que falha as N primeiras vezes, e `classifyErr(err) bool` (o `ShouldRetry`: transitório sim, permanente não). Tabela cobrindo: erro transitório → retry; erro permanente (4xx-like) → **não** retry; `nil` → não retry; erro embrulhado (`fmt.Errorf("%w")`) → classifica pelo `errors.Is`.

  **Mais um teste que mede o backoff de verdade:** um nó que falha K vezes, com `InitialDelay` pequeno e `BackoffFactor: 2.0`, e asserção sobre o tempo de parede total e o número de tentativas. É o único jeito de provar que o backoff é exponencial e não constante. Use margens folgadas — o teste roda em máquina carregada.

- [ ] **Step 5: `main.go`** — grafo de três nós onde o do meio é flaky, com `NodeConfig{RetryConfig: ..., Timeout: ...}`. Modo por env: `ADK_LAB_RETRY` (`none`, `default`, `tuned`). Demonstrar `Timeout` com um nó que dorme mais que o limite. Depois, um segundo modo com o plugin `retryandreflect` num agente LLM, contrastando: retry de nó é **mecânico** (mesma entrada, de novo), reflexão é **guiada** (o modelo critica a própria saída e tenta diferente).

- [ ] **Step 6: rodar** os modos e colar as saídas, incluindo o timeout estourando.

- [ ] **Step 7: README.** Teoria: por que jitter existe (thundering herd), por que `ShouldRetry` importa mais que `MaxAttempts` (retry em erro permanente é só custo), e a diferença retry × reflexão. **Exercício quebrado:** `ShouldRetry` que devolve `true` sempre, sobre um erro permanente — medir o custo em tentativas e tempo.

---

### Task 2: Lab 15 — Guardrails

**Files:** `labs/15-guardrails/{main.go,guard.go,guard_test.go,README.md}`, `solucao/…`

- [ ] **Steps 1–4 (TDD):** `detectPII(text string) []PIIMatch` — puro, com tabela cobrindo CPF, e-mail, telefone e chave de API em formato reconhecível; e os **falsos positivos** que importam (um número de ticket que parece CPF, um endereço `service@cluster` que não é e-mail pessoal). Um detector que bloqueia tudo é inútil; o teste tem de exigir precisão, não só recall.

- [ ] **Step 5: `main.go`** — os oito callbacks do `llmagent` (`Before/After` × `Agent`/`Model`/`Tool`, mais `OnModelError`/`OnToolError`), cada um logando quando dispara, para o aluno **ver a ordem**. Depois: um `plugin.New` que aplica a mesma política globalmente, mostrando a diferença de escopo (callback = um agente; plugin = a árvore inteira). Mais `loggingplugin.New`. Mais uma tool destrutiva com `RequireConfirmation: true`.

  **Dois guardrails obrigatórios:** bloquear input com PII antes de chegar ao modelo (`BeforeModelCallback` devolvendo `*model.LLMResponse` não-nulo pula a chamada) e vetar a tool destrutiva (`BeforeToolCallback` devolvendo resultado pula a execução).

- [ ] **Step 6: rodar** e colar: input com PII bloqueado, tool destrutiva vetada, e a ordem real dos callbacks.

- [ ] **Step 7: README.** Teoria: callback × plugin (escopo e precedência), e **por que um guardrail no `BeforeTool` é mais confiável que uma instrução no prompt** — o Lab 04 já mostrou que `loadmemorytool` injeta instrução por baixo da sua, e o Lab 02 que o modelo ignora instrução quando quer. **Exercício quebrado:** guardrail implementado só como frase na `Instruction`, e uma entrada que o contorna.

---

### Task 3: Lab 16 — Modos de agente e multi-agente

**Files:** `labs/16-modos-multiagente/{main.go,README.md}`, `solucao/…` (+ teste do que for puro)

- [ ] **Step 1: descobrir e documentar** o que cada `Mode` muda no request, lendo `internal/llminternal/`. O Lab 02 já estabeleceu que `ModeTask` faz o `OutputSchema` sair pelos args de `finish_task` e que `ModeSingleTurn` **não** é alcançado por `transfer_to_agent` — vira tool via `installTaskTools`. Confirmar e completar o quadro para `ModeChat`.

- [ ] **Steps 2–5:** coordenador + sub-agentes nos três modos, e o mesmo sub-agente exposto via `agenttool.New` para contrastar **delegação** (transfer, o controle vai) com **chamada** (agenttool, o controle volta). Teste determinístico do que for testável sem LLM (a montagem da árvore, os nomes de tool auto-injetados).

- [ ] **Step 6–7:** rodar, README. **Exercício quebrado:** um `ModeSingleTurn` que o coordenador tenta alcançar por `transfer_to_agent` — reproduzir o que acontece de fato.

---

### Task 4: Lab 17 — MCP

**Files:** `labs/17-mcp/{main.go,README.md}`, `solucao/…`

- [ ] **Step 1: decidir o MCP server** e registrar a decisão. Preferir um que **não** exija instalação extra nem rede externa — o ideal é um server MCP mínimo escrito em Go no próprio lab (o ADK depende de `github.com/modelcontextprotocol/go-sdk`, então o SDK já está disponível), servindo duas ou três tools sobre o corpus/fixtures do repo. Se isso não for viável, use um server oficial via `npx` e **documente que o lab precisa de Node**, deixando o teste atrás de `//go:build integration`.

- [ ] **Steps 2–5:** `mcptoolset.New(Config)` conectado ao server, tools entrando via `llmagent.Config.Toolsets`. Mostrar o que muda quando as tools **não são código seu**: você não controla schema, descrição, latência nem falha.

- [ ] **Step 6–7:** rodar, README. Teoria: quando MCP compensa (reuso entre agentes e linguagens; ferramentas de terceiros) e o que ele custa (um processo a mais, versionamento do protocolo, superfície de confiança — um MCP server vê os argumentos que você manda). **Exercício quebrado:** server que devolve schema inválido ou que morre no meio — ver como o agente se comporta.

---

### Task 5: Lab 18 — Telemetria

**Files:** `labs/18-telemetria/{main.go,README.md}`, `solucao/…`

- [ ] **Step 1: confirmar** as `telemetry.Option` disponíveis e como exportar **localmente** sem depender de GCP. Procurar exporter OTLP ou stdout; se só houver GCP, dizer isso e usar um exporter OTLP configurado à mão, documentando o caminho real.

- [ ] **Steps 2–5:** instrumentar um grafo dos labs anteriores (o do Lab 09, com fan-out, dá o trace mais interessante) e **ler o trace para responder uma pergunta concreta**: onde foi o tempo. Se subir um Jaeger no `docker-compose` for necessário, acrescentar como serviço com profile próprio, seguindo o padrão do `pgvector`.

- [ ] **Step 6–7:** rodar, colar o trace (ou a saída do exporter). README com o Mermaid da hierarquia de spans. **Exercício quebrado:** telemetria configurada mas sem `Shutdown` — spans perdidos no fim do processo, que é o erro clássico.

---

### Task 6: Lab 19 — Capstone SRE

**Files:** `labs/19-capstone-sre/{main.go,…,README.md}`, `solucao/…`

O capstone **não introduz conceito novo**. Ele obriga a compor:

```
alerta → router LLM (Lab 08) → fan-out de investigadores (Lab 09)
       → um deles usa hybrid search + rerank sobre os runbooks (Lab 12)
       → join → grader decide se a evidência basta ou re-busca (Lab 13)
       → guardrail veta ação proibida (Lab 15)
       → HITL aprova a ação (Lab 11)
       → executor com retry (Lab 14)
       → documentador com OutputSchema (Lab 02), grava na memória (Lab 04)
         e reingere o postmortem no Qdrant (Lab 05) — fechando o ciclo
```

- [ ] **Step 1: mapear** cada etapa ao lab que a ensinou e ao símbolo do ADK, e pôr essa tabela no README. É o que transforma o capstone em revisão em vez de projeto novo.
- [ ] **Steps 2–5:** implementar em fatias verificáveis, com testes determinísticos em cada função pura e um teste de grafo com grader e router **falsos**, sem LLM, provando o roteamento e a topologia.
- [ ] **Step 6:** rodar de ponta a ponta com Qdrant real e colar o postmortem gerado, **provando o fechamento do ciclo**: o postmortem gerado é reingerido e passa a ser recuperável por uma busca subsequente. Esse é o critério de sucesso mais forte do curso.
- [ ] **Step 7: README** com o diagrama completo e o **exercício quebrado**: reingestão sem ID determinístico, que duplica o postmortem a cada execução (o Lab 05 provou que UUIDv5 sobre `Chunk.ID` é o que evita isso).

---

### Task 7: Fechamento do curso

- [ ] `README.md` — todos os 20 labs implementados; remover qualquer marca de esqueleto.
- [ ] `CLAUDE.md` — perguntas de verificação dos Labs 14–19.
- [ ] `PROGRESS.md` — estado final, achados, e o que um aluno deveria fazer a seguir.
- [ ] **Validação final do curso inteiro:** build, vet (ambos os modos), test, lint (ambos), `make test` sem infra, suíte de integração com infra, links, higiene do git, e `main.go` presente em todos os 20 labs.
- [ ] commit.

---

## Notas de verificação

_(vazio até a Task 1 rodar)_
