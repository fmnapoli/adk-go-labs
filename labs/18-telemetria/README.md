# Lab 18 — Telemetria

## Objetivo

Fechar o Módulo 6 provando a tese central de um lab de telemetria: **ligar
OpenTelemetry não é o exercício — ler o trace pra responder "onde foi o
tempo" é.** Um lab que só mostra `telemetry.New` seguido de um "funcionou!"
teria perdido o ponto.

Este lab reaproveita o grafo de fan-out/fan-in do
[Lab 09](../09-fanout-fanin/README.md) — `dispatch` sequencial, três
investigadores concorrentes (`metrics`, `deploys`, `dependencies`), a
barreira `workflow.NewJoinNode`, `consolidate` — porque é o único grafo dos
labs anteriores cuja FORMA já tem uma pergunta interessante embutida: o que
rodou em paralelo, e quanto a barreira esperou. O Lab 09 já tinha respondido
essa pergunta olhando o relógio de parede
(`investigators_test.go:433`, `TestFanOut_MaxConcurrencyTiming`):
`WithMaxConcurrency(1)` levou 451.897395ms contra 150.549305ms em
`WithMaxConcurrency(3)`, três ramos de 150ms cada. Este lab produz a MESMA
prova de dentro do processo — os spans dos três investigadores se sobrepõem
no tempo quando a concorrência permite, e não se sobrepõem quando não
permite — e depois vai um passo além: com um dos investigadores propositalmente
mais lento que os outros dois, o span raiz (`invoke_agent`) tem quase
exatamente a duração do investigador lento, não a soma dos três — a resposta
de verdade para "onde foi o tempo", extraída do trace, não estimada.

## Conceitos

| Símbolo | Onde |
|---|---|
| `telemetry.New(ctx, opts...)` | [`telemetry/telemetry.go:114`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/telemetry.go#L114) |
| `(*Providers).SetGlobalOtelProviders` | [`telemetry.go:53`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/telemetry.go#L53) |
| `(*Providers).Shutdown` | [`telemetry.go:37`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/telemetry.go#L37) |
| `telemetry.WithResource` / `.WithSpanProcessors` / `.WithOtelToCloud` | [`config.go:92`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/config.go#L92) / [`:108`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/config.go#L108) / [`:68`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/config.go#L68) |
| `configureExporters` — por que `OTEL_EXPORTER_OTLP_ENDPOINT` sozinho já basta, sem nenhuma Option | [`setup_otel.go:170-185`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/setup_otel.go#L170-L185) |
| `TestConfigureExporters`, caso `"OTEL_EXPORTER_OTLP_ENDPOINT"` — a prova, no próprio teste do ADK, de que isso funciona sem GCP | [`telemetry_test.go:470-476`](https://github.com/google/adk-go/blob/v2.1.0/telemetry/telemetry_test.go#L470-L476) |
| `launcher.Config.TelemetryOptions` | [`cmd/launcher/launcher.go:65`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/launcher.go#L65) |
| `InitAndSetGlobalOtelProviders` + `defer Shutdown` — como o launcher `console` faz isso por baixo dos panos (este lab NÃO passa por aqui, de propósito — ver Teoria) | [`cmd/launcher/internal/telemetry/telemetry.go:26`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/internal/telemetry/telemetry.go#L26), [`cmd/launcher/console/console.go:74-82`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/console/console.go#L74-L82) |
| `StartNodeSpan` — decide `invoke_agent` vs `invoke_workflow` vs `invoke_node` | [`internal/telemetry/node_tracing.go:90`](https://github.com/google/adk-go/blob/v2.1.0/internal/telemetry/node_tracing.go#L90) |
| `isWorkflowAgent` — por que a raiz deste lab emite `invoke_agent`, não `invoke_workflow` | [`node_tracing.go:104-110`](https://github.com/google/adk-go/blob/v2.1.0/internal/telemetry/node_tracing.go#L104-L110) |
| `startInvokeAgentSpan` / `startInvokeWorkflowSpan` / `startInvokeNodeSpan` | [`node_tracing.go:124`](https://github.com/google/adk-go/blob/v2.1.0/internal/telemetry/node_tracing.go#L124) / [`:134`](https://github.com/google/adk-go/blob/v2.1.0/internal/telemetry/node_tracing.go#L134) / [`:142`](https://github.com/google/adk-go/blob/v2.1.0/internal/telemetry/node_tracing.go#L142) |
| `executeToolName` / `StartExecuteToolSpan` — existe, mas não aparece neste lab (grafo sem tool) | [`internal/telemetry/telemetry.go:40`](https://github.com/google/adk-go/blob/v2.1.0/internal/telemetry/telemetry.go#L40) / [`:141`](https://github.com/google/adk-go/blob/v2.1.0/internal/telemetry/telemetry.go#L141) |
| `(*agent).Run` — todo `agent.Agent`, não só `llmagent`, é envolvido em `StartNodeSpan` aqui | [`agent/agent.go:162-164`](https://github.com/google/adk-go/blob/v2.1.0/agent/agent.go#L162-L164) |
| `startNodeSpan` (pacote `workflow`) — pula `Start` e nós com `EmitsOwnSpan` | [`workflow/node_span.go:39-45`](https://github.com/google/adk-go/blob/v2.1.0/workflow/node_span.go#L39-L45) |
| `newScheduler` / `perNodeCtx` — por que todo `invoke_node` é filho DIRETO da raiz, não aninhado seguindo a forma do grafo | [`workflow/scheduler.go:249`](https://github.com/google/adk-go/blob/v2.1.0/workflow/scheduler.go#L249), [`:378`](https://github.com/google/adk-go/blob/v2.1.0/workflow/scheduler.go#L378) |
| `runNode` — onde `startNodeSpan` roda por ativação de nó | [`scheduler.go:405`](https://github.com/google/adk-go/blob/v2.1.0/workflow/scheduler.go#L405), [`:444`](https://github.com/google/adk-go/blob/v2.1.0/workflow/scheduler.go#L444) |
| `JoinNode` / `NewJoinNode` / "activated exactly once" | [`workflow/join_node.go:27`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go#L27), [`:42`](https://github.com/google/adk-go/blob/v2.1.0/workflow/join_node.go#L42) |
| `WithMaxConcurrency(n)` / `workflow.New` | [`workflow/workflow.go:198`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L198) / [`:230`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L230) |
| `(*EdgeBuilder).AddFanOut` / `.AddFanIn` | [`workflow/edgebuilder.go:42`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L42) / [`:50`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L50) |
| `sdktrace.NewSimpleSpanProcessor` / `sdktrace.NewBatchSpanProcessor` | **biblioteca externa**, `go.opentelemetry.io/otel/sdk/trace` v1.43.0 — não faz parte de `reference/adk-go` |
| `tracetest.NewInMemoryExporter` / `SpanStub` | **biblioteca externa**, `go.opentelemetry.io/otel/sdk/trace/tracetest` v1.43.0 |
| `otlptracehttp.New(ctx)` — lê `OTEL_EXPORTER_OTLP_ENDPOINT`/`_TRACES_ENDPOINT` sozinho | **biblioteca externa**, `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp` v1.43.0 |
| `buildFanOutFanIn`, `renderSpanTree`, `overlaps` — **deste lab** | [`main.go`](main.go), [`spans.go`](spans.go) |

- O grafo, os três investigadores e `consolidate` são cópia verbatim de
  [`labs/09-fanout-fanin`](../09-fanout-fanin/README.md) — só a duração de cada
  investigador muda (um `time.Sleep` no corpo do `FunctionNode`, não na
  função pura `investigate*`), o mesmo truque que
  `labs/09-fanout-fanin/investigators_test.go`'s `slow()` já usava para
  medir `WithMaxConcurrency`.
- `tracetest.SpanStub` (não `trace.ReadOnlySpan` do SDK "de produção") é o
  tipo que este lab usa em TODO lugar — `main.go` (impressão da árvore) e
  `main_test.go` (asserções offline) leem o MESMO tipo, porque ambos leem o
  mesmo exporter em memória.

## Teoria

### O que `reference/adk-go/telemetry` realmente oferece — e o que não oferece

A primeira coisa que este lab pedia para verificar antes de escrever
qualquer código: existe um jeito de ver spans localmente, sem GCP? Lendo
`telemetry.go`, `config.go` e `setup_otel.go` por completo, a resposta é
**sim, mas não do jeito que os nomes das `Option` sugerem à primeira vista**.
`telemetry.New` (`telemetry.go:114`) só tem duas `Option` ligadas a
exportação de verdade: `WithOtelToCloud` (`config.go:68` — Cloud Trace via
credenciais GCP) e `WithSpanProcessors`/`WithTracerProvider`
(`config.go:108`/`:124` — o chamador pluga o que quiser). **Não existe uma
`WithOTLP` nem uma `WithStdout`.**

Só que `configureExporters` (`setup_otel.go:170-206`) monta um exportador
OTLP HTTP de verdade (`otlptracehttp.New(ctx)`, `setup_otel.go:178`) sempre
que a variável de ambiente **padrão do OpenTelemetry**
`OTEL_EXPORTER_OTLP_ENDPOINT` (ou `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`)
estiver setada — **lendo o ambiente diretamente**, sem depender de
`oTelToCloud` nem de nenhuma outra `Option`. A prova mais direta disso não é
uma leitura de código deste lab — é o próprio teste do ADK,
`TestConfigureExporters`, caso `"OTEL_EXPORTER_OTLP_ENDPOINT"`
(`telemetry_test.go:470-476`): seta SÓ essa env var, sem nenhuma `Option` de
GCP, e confirma exatamente 1 `SpanProcessor` configurado. Ou seja: **o
caminho local existe e é real** — só não é descoberto olhando os nomes
exportados de `telemetry`, é descoberto lendo `setup_otel.go` inteiro (o que
este lab pedia para fazer antes de escrever qualquer coisa).

O que de fato **não existe** é um exporter "stdout" ou "arquivo local"
pronto — nenhuma opção do pacote imprime spans de forma legível por
humanos. Este lab preenche essa lacuna com as próprias mãos:
`WithSpanProcessors(sdktrace.NewSimpleSpanProcessor(tracetest.NewInMemoryExporter()))`
roda **sempre**, em paralelo com o que a env var configurar — o exporter em
memória sempre captura os spans (`spans.go`'s `renderSpanTree` imprime a
árvore no terminal a partir dele, sem depender de nada externo), e SE
`OTEL_EXPORTER_OTLP_ENDPOINT` estiver setada, os MESMOS spans TAMBÉM vão
para lá — o Jaeger subido por `make infra-up-jaeger` (ver Passo a passo).

### Os nomes de span reais, verificados na fonte

`internal/telemetry` não é importável fora do módulo do ADK, mas é o pacote
que decide os nomes — confirmado lendo `node_tracing.go` e `telemetry.go`
por completo:

- **`invoke_agent <nome>`** — para QUALQUER `agent.Agent`, não só
  `llmagent`. `(*agent).Run` (`agent/agent.go:162-164`) envolve TODO agente
  construído via `agent.New` em `telemetry.StartNodeSpan` — é por isso que a
  raiz deste lab, construída via `agent.New(agent.Config{Run: w.Run})`
  (o mesmo contorno do Lab 09 para alcançar `WithMaxConcurrency`,
  não `workflowagent.New`), emite `invoke_agent fanout_fanin_telemetria`.
- **`invoke_workflow <nome>`** — só quando `isWorkflowAgent`
  (`node_tracing.go:104-110`) reconhece o agente como workflow agent
  internamente (`agentinternal.TypeWorkflowAgent`). Este lab **não** passa
  nesse teste, pelo mesmo motivo do Lab 09: a raiz é `agent.New`, não
  `workflowagent.New`.
- **`invoke_node <nome>`** — para cada ativação de nó de workflow que não
  seja `workflow.Start` nem tenha `NodeConfig.EmitsOwnSpan`
  (`workflow/node_span.go:39-45`).
- **`execute_tool <nome>`** — existe (`internal/telemetry/telemetry.go:40,141`)
  mas não aparece neste lab: o grafo não chama nenhuma tool.

### A forma da árvore — por que os seis `invoke_node` são IRMÃOS, não aninhados

Uma suposição razoável seria `invoke_node metrics` ficar aninhado dentro de
`invoke_node dispatch` — afinal `dispatch` produz o input dos
investigadores. Lendo `workflow/scheduler.go` por completo, isso é
**falso**: todo `perNodeCtx` que o scheduler passa para `runNode`
(`scheduler.go:378-405`) deriva de `s.parentCtx` — um único
`InvocationContext` fixado UMA VEZ em `newScheduler` (`scheduler.go:249`), o
MESMO para TODOS os nós do grafo, e é esse mesmo `s.parentCtx` que carrega o
span de `invoke_agent fanout_fanin_telemetria` (herdado de
`agent.go:162-164`, que envolveu `w.Run` inteiro). Ou seja: os seis spans
`invoke_node` (`dispatch`, `metrics`, `deploys`, `dependencies`, `join`,
`consolidate`) são todos **filhos diretos do mesmo span raiz** — irmãos
entre si, não uma cadeia aninhada seguindo a forma visual do grafo.
`main_test.go`'s `TestSpanTree_NamesAndHierarchy` confirma isso offline,
comparando o `SpanID` do pai de cada um contra o `SpanID` da raiz.

Isso não é um detalhe cosmético — é o que torna a árvore fácil de ler: em
vez de escavar níveis de aninhamento para achar os três investigadores, eles
aparecem lado a lado, na ordem em que começaram, com um marcador
`(concurrent)` quando se sobrepõem ao irmão anterior (`spans.go`'s
`renderSpanTree`).

### Por que este lab NÃO usa o launcher `console` (diferente de todo lab anterior)

Todo lab de 00 a 17 monta `full.NewLauncher()` + `l.Execute` e deixa o
launcher `console` cuidar do ciclo de vida — inclusive telemetria: o
launcher `console` já chama `telemetry.InitAndSetGlobalOtelProviders`
(`cmd/launcher/internal/telemetry/telemetry.go:26`) e agenda
`defer telemetry.Shutdown(shutdownCtx)`
(`cmd/launcher/console/console.go:74-82`) automaticamente, usando
`launcher.Config.TelemetryOptions` (`cmd/launcher/launcher.go:65`). Isso é
ótimo para não esquecer o `Shutdown` — e exatamente por isso este lab NÃO
passa por ali: se o ciclo de vida de telemetria vivesse dentro do launcher,
o Exercício 4 (esquecer o `Shutdown`) seria impossível de demonstrar sem
reescrever a própria máquina do launcher. `main.go` chama `telemetry.New`,
`SetGlobalOtelProviders` e `defer Shutdown` NA MÃO, e roda o grafo uma vez
via `runner.NewInMemory` — a mesma técnica offline que Lab 09 e Lab 15 usam
em teste, aqui promovida para o programa principal porque o ponto do lab é
examinar UM trace de UMA execução, não conversar em loop.

### `tracetest.NewInMemoryExporter` funciona — mas só se o `TracerProvider` for compartilhado no processo de teste

Escrevendo `main_test.go`, a primeira versão chamava `telemetry.New` +
`SetGlobalOtelProviders` **dentro de cada função de teste** (uma
`TracerProvider` nova por teste, isolamento aparentemente óbvio). O primeiro
teste passou; TODOS os testes depois dele viram zero spans — não um span a
menos, **zero** (saída real, capturada rodando isto antes de corrigir):

```
=== RUN   TestSpanTree_NamesAndHierarchy
--- PASS: TestSpanTree_NamesAndHierarchy (0.01s)
=== RUN   TestSpanTree_InvestigatorsOverlapAtConcurrency3
    main_test.go:130: no span named "invoke_node metrics", have: []
--- FAIL: TestSpanTree_InvestigatorsOverlapAtConcurrency3 (0.04s)
```

A causa não é nada deste lab — é `go.opentelemetry.io/otel`'s mecanismo de
registro global. `otel.SetTracerProvider` (`internal/global/state.go:70-91`
do módulo `go.opentelemetry.io/otel`) propaga o novo provider para
`Tracer`s JÁ EMITIDOS por trás de um `sync.Once`
(`delegateTraceOnce.Do(...)`, `state.go:85`) — ou seja, **só a PRIMEIRA
chamada a `SetTracerProvider` no processo inteiro realmente rebina os
`Tracer`s que já existem**. O `tracer` de pacote do ADK
(`internal/telemetry/telemetry.go:54`,
`otel.GetTracerProvider().Tracer(...)`) é resolvido uma vez, no primeiro
teste, e fica preso a esse primeiro `TracerProvider` (por essa altura já
`Shutdown`) para sempre — chamadas posteriores a `SetTracerProvider`
"funcionam" (não retornam erro) mas não têm efeito nenhum sobre esse
`Tracer` específico. A correção (`main_test.go`'s `TestMain`) inicializa
telemetria **uma única vez para o binário de teste inteiro**, com um
exporter em memória compartilhado que `runTraced` reseta e relê a cada
chamada — nunca uma segunda chamada a `SetGlobalOtelProviders`. Isso não é
peculiaridade deste lab: é a forma correta de testar QUALQUER coisa em Go
que dependa do registro global do OpenTelemetry — `TestMain`, não
`t.Cleanup` + provider novo por teste.

## Passo a passo

Todos os comandos usam `env -u GOOGLE_API_KEY -u GEMINI_API_KEY` só por
segurança de hábito — nenhum comando deste lab de fato chama um modelo (o
grafo é puro Go, como o Lab 09).

1. **Testes offline primeiro — vermelho, depois verde, com um bug real do
   OTel Go no meio.** Ver Teoria, "`tracetest.NewInMemoryExporter` funciona —
   mas só se o `TracerProvider` for compartilhado", para a saída de FALHA
   real. Depois de mover a inicialização para `TestMain`:

   ```bash
   go test ./labs/18-telemetria/ -v -race -count=3 -shuffle=on
   ```
   ```
   === RUN   TestSpanTree_NamesAndHierarchy
   --- PASS: TestSpanTree_NamesAndHierarchy (0.01s)
   === RUN   TestSpanTree_InvestigatorsOverlapAtConcurrency3
   --- PASS: TestSpanTree_InvestigatorsOverlapAtConcurrency3 (0.04s)
   === RUN   TestSpanTree_InvestigatorsSequentialAtConcurrency1
   --- PASS: TestSpanTree_InvestigatorsSequentialAtConcurrency1 (0.05s)
   === RUN   TestSpanTree_JoinWaitsForSlowestInvestigator
   --- PASS: TestSpanTree_JoinWaitsForSlowestInvestigator (0.02s)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/18-telemetria	1.387s
   ```

   `-count=3 -shuffle=on` roda a suíte três vezes em ordem embaralhada —
   confirma que os testes não dependem de rodar em uma ordem específica
   nem de estado deixado por um teste anterior (o `Reset()` do exporter
   compartilhado, em `runTraced`, é o que garante isso).

2. **Rodar de verdade, sem coletor nenhum — só a árvore em memória:**

   ```bash
   go run ./labs/18-telemetria auth-gateway
   ```
   ```
   → OTEL_EXPORTER_OTLP_ENDPOINT not set: only the in-memory span tree below; no collector received anything.
   → investigating "auth-gateway" (ADK_LAB_MAXCONCURRENCY=0, ADK_LAB_SLEEP=150ms)

   REPORT: auth-gateway
   - dependencies: 2 downstream consumer(s): checkout-api, payments-worker
   - deploys: v2.9.1 deployed 2026-02-20 10:00 UTC (not incident-linked) — no deploy in the 2026-03-11 incident window — that outage was a stale JWKS cache, not a bad deploy
   - metrics: outage, 71.50% error rate (sa-east-1)

   --- span tree (from the in-memory exporter) ---
   invoke_agent fanout_fanin_telemetria start=+0s           dur=150.92ms
     invoke_node dispatch         start=+96µs         dur=16µs
     invoke_node dependencies     start=+142µs        dur=150.46ms
     invoke_node metrics          start=+158µs        dur=150.553ms   (concurrent)
     invoke_node deploys          start=+223µs        dur=150.292ms   (concurrent)
     invoke_node join             start=+150.84ms     dur=12µs
     invoke_node consolidate      start=+150.871ms    dur=40µs
   ```

   Lendo esta árvore de cima para baixo: `dispatch` roda e termina em 16µs;
   os três investigadores começam quase juntos (dentro de ~230µs um do
   outro) e ficam marcados `(concurrent)` — a prova visual de que o fan-out
   aconteceu; `join` só começa em `+150.84ms`, DEPOIS que o mais lento dos
   três (`metrics`, terminando em `158µs+150.553ms ≈ 150.71ms`) já tinha
   acabado — a barreira funcionando exatamente como `join_node.go:27`
   descreve ("activated exactly once, after every predecessor"); e a
   duração total do span raiz (150.92ms) bate, dentro da margem de erro do
   scheduler, com o número que o Lab 09 já tinha medido no relógio de
   parede para `WithMaxConcurrency(3)` (150.549305ms).

3. **A mesma pergunta, `WithMaxConcurrency(1)` — a prova complementar:**

   ```bash
   ADK_LAB_MAXCONCURRENCY=1 go run ./labs/18-telemetria auth-gateway
   ```
   ```
   --- span tree (from the in-memory exporter) ---
   invoke_agent fanout_fanin_telemetria start=+0s           dur=451.634ms
     invoke_node dispatch         start=+113µs        dur=20µs
     invoke_node metrics          start=+163µs        dur=150.522ms
     invoke_node deploys          start=+150.758ms    dur=150.343ms
     invoke_node dependencies     start=+301.152ms    dur=150.303ms
     invoke_node join             start=+451.543ms    dur=9µs
     invoke_node consolidate      start=+451.569ms    dur=56µs
   ```

   Nenhum `(concurrent)` aparece — `deploys` só começa depois que `metrics`
   termina (`150.758ms` ≈ `163µs + 150.522ms`), e `dependencies` só começa
   depois de `deploys` — puramente sequencial. 451.634ms bate quase exato
   com os 451.897395ms que o Lab 09 mediu no relógio de parede para o mesmo
   `WithMaxConcurrency(1)`. Duas ferramentas diferentes (um cronômetro de
   fora, um trace de dentro), a mesma resposta.

4. **Subir o Jaeger e exportar via OTLP de verdade:**

   ```bash
   make infra-up-jaeger
   # espera o healthcheck (make infra-up-jaeger já imprime as portas):
   OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 go run ./labs/18-telemetria auth-gateway
   ```
   ```
   → also exporting via OTLP to http://localhost:4318 (e.g. Jaeger — see README/make infra-up-jaeger)
   [... mesma árvore do item 2 ...]
   ```

   Verificando via a API HTTP do próprio Jaeger (a mesma consulta que a UI
   em http://localhost:16686 faz por baixo):

   ```bash
   curl -s 'http://localhost:16686/api/traces?service=adk-lab-18-telemetria&limit=5' \
     | python3 -c 'import json,sys; d=json.load(sys.stdin); print("traces:", len(d["data"])); [print(" spans:", len(t["spans"])) for t in d["data"]]'
   ```
   ```
   traces: 1
    spans: 7
   ```

   Uma trace, sete spans — os mesmos sete de sempre, agora persistidos num
   coletor de verdade, navegáveis na UI.

5. **"Onde foi o tempo": um investigador de propósito mais lento que os
   outros dois.** Editando temporariamente `deploysNode` em `main.go`
   (`slow(investigatorDeploys, investigateDeploys)`) para dormir 3x mais
   (`450ms` em vez de `150ms`) e rodando de novo:

   ```
   --- span tree (from the in-memory exporter) ---
   invoke_agent fanout_fanin_telemetria start=+0s           dur=451.368ms
     invoke_node dispatch         start=+133µs        dur=20µs
     invoke_node dependencies     start=+191µs        dur=150.391ms
     invoke_node metrics          start=+214µs        dur=150.385ms   (concurrent)
     invoke_node deploys          start=+288µs        dur=450.846ms   (concurrent)
     invoke_node join             start=+451.281ms    dur=11µs
     invoke_node consolidate      start=+451.31ms     dur=48µs
   ```

   A resposta está ali, sem precisar adivinhar: a duração total
   (451.368ms) é essencialmente IDÊNTICA à duração de `deploys`
   (450.846ms) — não a soma dos três (150+150+450=750ms, o que aconteceria
   se fossem sequenciais), porque `metrics` e `dependencies` terminaram
   muito antes e ficaram esperando `deploys` na barreira. "Onde foi o
   tempo" = no ramo `deploys`; o custo da barreira em si (o intervalo entre
   `metrics`/`dependencies` terminarem e `join` começar) é a diferença
   entre `join`'s `start=+451.281ms` e o fim do investigador mais rápido —
   dezenas de milissegundos de espera pura, gastos por dois ramos que já
   tinham a resposta pronta.

## Exercícios

1. *(fácil)* **Um investigador mais lento que os outros dois.** Repita o
   Passo a passo item 5: troque `slow(investigatorDeploys,
   investigateDeploys)` por um `workflow.NewFunctionNode` que dorme
   `sleep*3` (ou edite `defaultInvestigatorSleep` só para `deploys`) e rode
   `go run ./labs/18-telemetria`. Confirme: a duração do span raiz
   (`invoke_agent`) fica perto da duração do investigador lento, não da
   soma dos três — e os OUTROS dois investigadores mostram um span
   terminado bem antes de `join` começar, a evidência visual do tempo que
   eles passaram esperando na barreira.

2. *(médio)* **`ADK_LAB_MAXCONCURRENCY=1` contra `=3`, provado no trace, não
   só no relógio.** Rode `go test ./labs/18-telemetria/ -run
   TestSpanTree_InvestigatorsOverlapAtConcurrency3 -v` e depois `-run
   TestSpanTree_InvestigatorsSequentialAtConcurrency1 -v` separadamente,
   lendo `overlaps` (`spans.go`) antes. Depois comente temporariamente a
   chamada a `overlaps` dentro de
   `TestSpanTree_InvestigatorsOverlapAtConcurrency3` e faça-a sempre
   retornar `false` — confirme que o teste agora FALHA, e que a mensagem de
   erro (`main_test.go`) imprime os `StartTime`/`EndTime` reais que
   provariam a sobreposição, mesmo com a checagem quebrada. Isso mostra a
   diferença entre "o teste passa" e "o teste realmente verifica o que diz
   verificar".

3. *(central)* **Leia o trace do item 4 do Passo a passo (Jaeger) e responda
   por escrito, com números, as três perguntas que abrem este lab:** (a)
   quanto tempo o ramo mais lento levou; (b) quanto tempo a barreira
   (`join`) esperou depois que o ramo mais rápido já tinha terminado; (c)
   se você pudesse otimizar UM investigador, qual mudaria a duração total do
   grafo, e qual não mudaria nada (porque não está no caminho crítico)? Use
   a UI do Jaeger (http://localhost:16686 → service
   `adk-lab-18-telemetria` → a trace mais recente) para conferir visualmente
   o Gantt antes de responder — o texto da árvore no terminal já tem os
   mesmos números, mas o Gantt torna "caminho crítico" imediatamente visual.

4. *(quebrado de propósito)* **Telemetria configurada, `Shutdown` nunca
   chamado.** Ver
   [`solucao/exercicio-4-sem-shutdown/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/18-telemetria/solucao/exercicio-4-sem-shutdown) —
   o MESMO grafo, a MESMA configuração de telemetria, com uma única linha
   removida (`defer providers.Shutdown(...)`).

   Antes de rodar: você acha que a árvore de spans impressa no terminal vai
   aparecer completa ou incompleta?

   ```bash
   make infra-up-jaeger   # se ainda não estiver no ar
   curl -s 'http://localhost:16686/api/traces?service=adk-lab-18-telemetria&limit=50' \
     | python3 -c 'import json,sys; print(len(json.load(sys.stdin)["data"]), "traces antes")'
   ```
   ```
   1 traces antes
   ```

   (esse `1` é o trace da versão CORRETA, rodada no Passo a passo item 4.)
   Agora, cinco execuções seguidas da versão QUEBRADA:

   ```bash
   for i in 1 2 3 4 5; do
     OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 \
       go run ./labs/18-telemetria/solucao/exercicio-4-sem-shutdown auth-gateway
   done
   ```
   ```
   → also exporting via OTLP to http://localhost:4318 — but Shutdown is never called, see package comment
   REPORT: got 3 findings
   - dependencies: 2 downstream consumer(s): checkout-api, payments-worker
   - metrics: outage, 71.50% error rate (sa-east-1)
   - deploys: v2.9.1 deployed 2026-02-20 10:00 UTC (not incident-linked) — no deploy in the 2026-03-11 incident window — that outage was a stale JWKS cache, not a bad deploy

   --- span tree (from the in-memory exporter — this one is fine, see package comment) ---
   invoke_node dispatch  dur=12µs
   invoke_node deploys  dur=150.329ms
   invoke_node metrics  dur=150.375ms
   invoke_node dependencies  dur=150.438ms
   invoke_node join  dur=15µs
   invoke_node consolidate  dur=57µs
   invoke_agent fanout_fanin_telemetria  dur=150.83ms
   ```

   **A árvore no terminal aparece PERFEITA, nas cinco execuções** — sete
   spans, os mesmos de sempre, com durações plausíveis. Essa é a pegadinha
   real: esse exporter (em memória, `SimpleSpanProcessor` — síncrono,
   exporta a cada `span.End()`) nunca dependeu de `Shutdown` pra funcionar.
   Verificando o Jaeger DEPOIS das cinco execuções:

   ```bash
   curl -s 'http://localhost:16686/api/traces?service=adk-lab-18-telemetria&limit=50' \
     | python3 -c 'import json,sys; print(len(json.load(sys.stdin)["data"]), "traces depois")'
   ```
   ```
   1 traces depois
   ```

   **Ainda `1`.** Cinco execuções, sete spans cada, 35 spans que deveriam
   ter saído — **zero chegaram ao Jaeger.** A causa:
   `configureExporters` usa `sdktrace.NewBatchSpanProcessor` para o
   exporter que `OTEL_EXPORTER_OTLP_ENDPOINT` configura
   (`setup_otel.go:182`) — o mesmo tipo de processor que o Cloud Trace usa
   em produção (`setup_otel.go:191`). `BatchSpanProcessor` acumula spans num
   buffer e só exporta quando o buffer enche, um timer periódico dispara
   (5s por padrão no SDK do Go — MUITO mais que os ~150ms que este grafo
   leva pra rodar inteiro) ou alguém chama `ForceFlush`/`Shutdown`. Sem
   nenhum dos três, `main()` retorna, o processo termina, e o goroutine em
   background do processor morre com o buffer cheio e não exportado.

   **A lição real não é "esqueci o Shutdown, os spans somem"** — isso já
   seria óbvio de um jeito ou de outro. A lição é que **o sinal que você
   provavelmente está olhando (o terminal) continua parecendo perfeito**,
   porque o exporter em memória (síncrono) e o exporter OTLP (em lote) têm
   garantias de entrega completamente diferentes, e nada no terminal avisa
   qual dos dois é o que seu time de operação realmente depende. Só olhando
   o coletor — não o `stdout` do processo — revela o bug.

## Critérios de sucesso

- **(a)** `go test ./labs/18-telemetria/ -v -race -count=3 -shuffle=on`
  passa por completo: `TestSpanTree_NamesAndHierarchy` (sete spans exatos,
  todos filhos diretos da raiz),
  `TestSpanTree_InvestigatorsOverlapAtConcurrency3` (os três investigadores
  se sobrepõem em `[start,end)`), `TestSpanTree_InvestigatorsSequentialAtConcurrency1`
  (não se sobrepõem), `TestSpanTree_JoinWaitsForSlowestInvestigator` (`join`
  nunca começa antes do investigador mais lento terminar) — tudo offline,
  sem rede, sem LLM, sem coletor.
- **(b)** O grafo rodou ao vivo, sem coletor (Passo a passo item 2) E com
  Jaeger via OTLP (item 4), com a árvore de spans real colada neste README
  nos dois casos, e a contagem de spans no Jaeger (`curl`
  `/api/traces?service=...`) confirmada em 1 trace / 7 spans.
- **(c)** `WithMaxConcurrency(1)` e `(3)` (ou `0`, ilimitado) foram rodados
  ao vivo e as durações totais (451.634ms / 150.92ms) batem, dentro de
  margem de erro, com os números que o Lab 09 já tinha medido no relógio de
  parede (451.897395ms / 150.549305ms) — a mesma conclusão, duas fontes de
  evidência independentes.
- **(d)** O exercício "um investigador mais lento" (Passo a passo item 5 /
  Exercícios item 1) mostrou, com números reais, que a duração total do
  grafo segue o ramo MAIS LENTO, não a soma dos ramos — a resposta concreta
  a "onde foi o tempo".
- **(e)** O exercício quebrado (Exercícios item 4) foi rodado de verdade,
  cinco vezes, com contagem de spans no Jaeger ANTES (1 trace) e DEPOIS (1
  trace — inalterado) — 35 spans que deveriam ter saído e não saíram — e o
  terminal, nas cinco execuções, mostrou a árvore completa e correta (o
  exporter em memória nunca depende de `Shutdown`), a pegadinha central do
  exercício.
- **(f)** `go build ./...`, `go vet ./...` / `go vet -tags=integration
  ./...`, `golangci-lint run ./...` / `golangci-lint run
  --build-tags=integration ./...` (0 issues nos dois modos) passam para o
  módulo inteiro.
- **(g)** `make test` passa sem nenhuma infra no ar — nenhum teste deste lab
  toca rede, Jaeger, Qdrant ou LLM; o `TracerProvider` compartilhado
  (`TestMain`) usa só o exporter em memória.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `no span named "invoke_node metrics", have: []` num teste que NÃO é o primeiro do arquivo a rodar | Ver Teoria, "`tracetest.NewInMemoryExporter` funciona — mas só se o `TracerProvider` for compartilhado": `otel.SetTracerProvider` só rebina `Tracer`s já emitidos na PRIMEIRA chamada do processo (`sync.Once` em `internal/global/state.go:85` do `go.opentelemetry.io/otel`). Se você adicionar um teste novo neste arquivo, use `runTraced` (que lê o `sharedExporter` de `TestMain`) — não chame `telemetry.New`/`SetGlobalOtelProviders` de novo dentro do teste. |
| A árvore de spans no terminal está perfeita, mas o Jaeger não recebeu nada | Não é bug — é o Exercício 4 (Exercícios, item 4) acontecendo: o exporter em memória é síncrono (`SimpleSpanProcessor`), o exporter OTLP é em lote (`BatchSpanProcessor`) e depende de `Shutdown`/`ForceFlush`/timer. Confira se o programa que você rodou tem o `defer providers.Shutdown(...)` (`main.go` tem; `solucao/exercicio-4-sem-shutdown/main.go` não tem, de propósito). |
| `curl http://localhost:16686/api/traces?...` devolve `{"data":null,...}` mesmo depois de rodar o lab com `OTEL_EXPORTER_OTLP_ENDPOINT` setada | Confira `docker ps --filter name=adk-labs-jaeger` — se não estiver `healthy`, rode `make infra-up-jaeger` e espere ~10s (healthcheck de 5s × 12 tentativas). Confira também se a env var aponta pro host certo: `http://localhost:4318`, não `http://jaeger:4318` (esse último só resolve DE DENTRO de outro container na mesma rede compose). |
| `ADK_LAB_MAXCONCURRENCY=1` não muda nada visível na árvore | Confira se você está olhando os `start=` de `metrics`/`deploys`/`dependencies` e não só a duração total — com `sleep` baixo (menos que alguns milissegundos), o overhead do scheduler pode dominar o número total mesmo sem sobreposição real. Use o `sleep` default (`ADK_LAB_SLEEP=150ms`, ou não setado) para ver a diferença clara, como no Passo a passo. |
| `docker compose --profile otel up -d` também sobe o Qdrant | Esperado — Qdrant não tem `profiles:` no `docker-compose.yml`, então sobe sempre que QUALQUER profile é ativado (mesmo comportamento de `make infra-up-pgvector`, que também traz o Qdrant junto). Não afeta este lab. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` setada sem querer, num lab ANTERIOR (00-17) muda o comportamento dele | Não deveria — nenhum lab anterior a este chama `telemetry.New` nem usa `launcher.Config.TelemetryOptions`, então essa env var fica sem efeito para eles. Se notar comportamento diferente, confira se algum `.zshrc`/sessão de shell exportou a variável globalmente por engano; `unset OTEL_EXPORTER_OTLP_ENDPOINT` limpa. |

## Próximo lab

[Lab 19 — Capstone SRE](../19-capstone-sre/README.md)
