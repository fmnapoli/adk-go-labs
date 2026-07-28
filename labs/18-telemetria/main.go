// Lab 18 — Telemetria (Módulo 6, último lab antes do capstone): OpenTelemetry
// sobre um grafo real, e o trace usado para responder uma pergunta concreta.
//
// Os Labs 15 (guardrails) e 14 (resiliência) já mostraram como observar um
// agente por DENTRO — callbacks, plugins, retry — mas sempre olhando um
// evento de cada vez, na ordem em que o processo os produz. Telemetria é
// outra dimensão: em vez de "o que aconteceu, em ordem", um trace responde
// "quanto tempo cada pedaço levou, e o que rodou ao mesmo tempo com o quê" —
// exatamente a pergunta que fica invisível olhando só stdout.
//
// Este lab reaproveita o grafo de fan-out/fan-in do Lab 09
// (investigators.go, copiado verbatim de labs/09-fanout-fanin) porque é o
// único grafo dos labs anteriores cuja forma — um dispatch sequencial, três
// investigadores concorrentes, uma barreira (workflow.NewJoinNode), um
// consolidador — produz uma árvore de spans onde "o que rodou em paralelo"
// e "o que a barreira esperou" são perguntas com resposta observável, não
// hipotética. O Lab 09 já tinha medido isso no relógio de parede
// (investigators_test.go's TestFanOut_MaxConcurrencyTiming: 451ms em
// WithMaxConcurrency(1) contra 150ms em WithMaxConcurrency(3), três ramos
// de 150ms cada) — este lab produz a MESMA prova, mas olhando dentro do
// processo em vez de cronometrá-lo de fora: os spans dos três investigadores
// se sobrepõem no tempo quando maxConcurrency permite, e não se sobrepõem
// quando não permite (main_test.go, TestSpanTree_*).
//
// # O que reference/adk-go/telemetry realmente oferece — e o que não oferece
//
// A primeira pergunta que este lab pedia para verificar antes de escrever
// qualquer código: existe um jeito de ver esses spans localmente, sem GCP?
// Lendo reference/adk-go/telemetry/{telemetry,config,setup_otel}.go por
// completo, a resposta é SIM, mas não do jeito que os nomes das Option
// sugerem à primeira vista. telemetry.New (telemetry.go:114) só tem duas
// Option ligadas a exportação de verdade: WithOtelToCloud (config.go:68,
// Cloud Trace via credenciais GCP) e WithSpanProcessors/WithTracerProvider
// (config.go:108/124, para o chamador plugar o que quiser). NÃO existe uma
// WithOTLP nem uma WithStdout — mas configureExporters
// (setup_otel.go:170-206) monta um exportador OTLP HTTP
// (otlptracehttp.New(ctx), setup_otel.go:178) sempre que a variável de
// ambiente padrão do OpenTelemetry OTEL_EXPORTER_OTLP_ENDPOINT (ou
// OTEL_EXPORTER_OTLP_TRACES_ENDPOINT) estiver setada — LENDO O AMBIENTE
// DIRETAMENTE, sem depender de oTelToCloud nem de nenhuma outra Option. A
// prova mais direta disso é o próprio teste do ADK,
// reference/adk-go/telemetry/telemetry_test.go:470-476
// (TestConfigureExporters, caso "OTEL_EXPORTER_OTLP_ENDPOINT"): seta SÓ essa
// env var, sem nenhuma Option de GCP, e confirma exatamente 1 span
// processor. Ou seja: o caminho local existe e é real, só não é descoberto
// olhando os nomes das funções exportadas de telemetry — é descoberto lendo
// setup_otel.go inteiro. O que de fato NÃO existe é um exporter "stdout" ou
// "arquivo local" pronto — nenhuma opção do pacote imprime spans de forma
// legível por humanos. Este lab preenche essa lacuna com as próprias mãos:
// WithSpanProcessors(sdktrace.NewSimpleSpanProcessor(tracetest.NewInMemoryExporter()))
// abaixo roda em paralelo com o que a env var configurar — o exporter em
// memória sempre captura os spans (para renderSpanTree, spans.go, imprimir a
// árvore no terminal, sem depender de nada externo), e SE
// OTEL_EXPORTER_OTLP_ENDPOINT estiver setada, os MESMOS spans TAMBÉM vão
// para lá (o Jaeger subido por `make infra-up-jaeger`, ver README).
//
// # Os nomes de span reais, verificados na fonte
//
// internal/telemetry (não importável fora do módulo do ADK, mas é o que
// decide os nomes) emite, confirmado lendo node_tracing.go e telemetry.go
// por completo: "invoke_agent <nome>" para qualquer agent.Agent cujo Run
// passa por agent.go:164 (TODO agente, incluindo o construído via
// agent.New — não é exclusivo de llmagent); "invoke_node <nome>" para cada
// ativação de nó de workflow que não seja workflow.Start nem tenha
// NodeConfig.EmitsOwnSpan (workflow/node_span.go:39-45); "invoke_workflow
// <nome>" só quando o agente é reconhecido como workflow agent
// internamente (isWorkflowAgent, node_tracing.go:104-110) — o que este lab
// NÃO é, porque a raiz é construída via agent.New(agent.Config{Run: w.Run}),
// o mesmo contorno que o Lab 09 usa para alcançar WithMaxConcurrency, não
// via workflowagent.New. "execute_tool" também existe (telemetry.go:141)
// mas não aparece aqui — este grafo não chama nenhuma tool.
//
// # A forma da árvore, verificada em workflow/scheduler.go
//
// Uma suposição razoável seria que "invoke_node metrics" ficasse aninhado
// dentro de "invoke_node dispatch" (afinal dispatch produz o input dos
// investigadores). Lendo scheduler.go inteiro, isso é FALSO: todo
// perNodeCtx que o scheduler passa para runNode (scheduler.go:378-405)
// deriva de s.parentCtx — um único InvocationContext fixado uma vez em
// newScheduler (scheduler.go:249), o mesmo para TODOS os nós do grafo — e é
// esse mesmo s.parentCtx que carrega o span de "invoke_agent
// fanout_fanin_telemetria" (herdado do agent.go:164 que envolveu w.Run
// inteiro). Ou seja: os seis spans "invoke_node" (dispatch, metrics,
// deploys, dependencies, join, consolidate) são todos FILHOS DIRETOS do
// mesmo span raiz — irmãos entre si, não uma cadeia aninhada seguindo a
// forma do grafo. main_test.go's TestSpanTree_NamesAndHierarchy confirma
// isso offline, comparando o SpanID do pai de cada um contra o SpanID da
// raiz.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	semconv "go.opentelemetry.io/otel/semconv/v1.36.0"
	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/telemetry"
	"google.golang.org/adk/v2/workflow"
)

// defaultInvestigatorSleep mirrors labs/09-fanout-fanin/investigators_test.go's
// TestFanOut_MaxConcurrencyTiming (const sleep = 150 * time.Millisecond) — the
// same number the reader has already seen produce 451ms serial / 150ms
// concurrent on the wall clock, so the durations inside the trace below line
// up with a number from Lab 09, not a fresh one to take on faith.
const defaultInvestigatorSleep = 150 * time.Millisecond

// buildFanOutFanIn assembles the exact Lab 09 fan-out/fan-in graph — same
// nodes, same edges, same agent.New(agent.Config{Run: w.Run}) escape hatch
// for WithMaxConcurrency (labs/09-fanout-fanin/main.go's package comment
// explains why workflowagent.Config cannot carry it) — with one addition:
// each investigator sleeps for `sleep` before returning, the same technique
// labs/09-fanout-fanin/investigators_test.go's slow() helper uses to make
// concurrency measurable. investigateMetrics/Deploys/Dependencies
// (investigators.go) stay pure and instant; the delay lives here, in the
// FunctionNode body, not in the fixture.
func buildFanOutFanIn(maxConcurrency int, sleep time.Duration) (agent.Agent, error) {
	dispatchNode := workflow.NewFunctionNode("dispatch", func(_ agent.Context, raw string) (string, error) {
		return parseService(raw)
	}, workflow.NodeConfig{})

	slow := func(name string, investigate func(string) Finding) *workflow.FunctionNode {
		return workflow.NewFunctionNode(name, func(_ agent.Context, service string) (Finding, error) {
			time.Sleep(sleep)
			return investigate(service), nil
		}, workflow.NodeConfig{})
	}
	metricsNode := slow(investigatorMetrics, investigateMetrics)
	deploysNode := slow(investigatorDeploys, investigateDeploys)
	dependenciesNode := slow(investigatorDependencies, investigateDependencies)

	joinNode := workflow.NewJoinNode("join")

	consolidateNode := workflow.NewFunctionNode("consolidate", func(_ agent.Context, gathered map[string]any) (string, error) {
		return consolidate(gathered)
	}, workflow.NodeConfig{})

	eb := workflow.NewEdgeBuilder()
	eb.Add(workflow.Start, dispatchNode)
	eb.AddFanOut(dispatchNode, metricsNode, deploysNode, dependenciesNode)
	eb.AddFanIn(joinNode, metricsNode, deploysNode, dependenciesNode)
	eb.Add(joinNode, consolidateNode)

	w, err := workflow.New("fanout_fanin_telemetria", eb.Build(), workflow.WithMaxConcurrency(maxConcurrency))
	if err != nil {
		return nil, fmt.Errorf("building workflow: %w", err)
	}

	return agent.New(agent.Config{
		Name:        "fanout_fanin_telemetria",
		Description: "Same fan-out/fan-in investigation as Lab 09, instrumented for Lab 18's trace-reading exercises.",
		Run:         w.Run,
	})
}

// consolidate mirrors labs/09-fanout-fanin/main.go's consolidate verbatim.
func consolidate(gathered map[string]any) (string, error) {
	if len(gathered) != 3 {
		return "", fmt.Errorf("consolidate: expected 3 findings from the join barrier, got %d", len(gathered))
	}
	findings := make([]Finding, 0, len(gathered))
	for name, v := range gathered {
		f, ok := v.(Finding)
		if !ok {
			return "", fmt.Errorf("consolidate: investigator %q produced %T, want Finding", name, v)
		}
		findings = append(findings, f)
	}
	return renderReport(merge(findings)), nil
}

func main() {
	ctx := context.Background()

	maxConcurrency := 0 // 0 = unlimited, workflow.go:152 — same default as Lab 09
	if raw := os.Getenv("ADK_LAB_MAXCONCURRENCY"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			log.Fatalf("ADK_LAB_MAXCONCURRENCY=%q is not an integer: %v", raw, err)
		}
		maxConcurrency = n
	}

	sleep := defaultInvestigatorSleep
	if raw := os.Getenv("ADK_LAB_SLEEP"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			log.Fatalf("ADK_LAB_SLEEP=%q is not a duration (e.g. 150ms): %v", raw, err)
		}
		sleep = d
	}

	service := "auth-gateway"
	if len(os.Args) > 1 {
		service = os.Args[1]
	}

	root, err := buildFanOutFanIn(maxConcurrency, sleep)
	if err != nil {
		log.Fatalf("failed to build fan-out/fan-in workflow: %v", err)
	}

	res, err := resource.New(ctx, resource.WithAttributes(
		semconv.ServiceName("adk-lab-18-telemetria"),
	))
	if err != nil {
		log.Fatalf("failed to build otel resource: %v", err)
	}

	// The in-memory exporter always runs, wired via a SimpleSpanProcessor
	// (synchronous — it exports at span.End() time, no batching, no
	// background goroutine to forget about). It is what renderSpanTree below
	// reads. If OTEL_EXPORTER_OTLP_ENDPOINT is set, telemetry.New ALSO wires
	// a second, batched OTLP processor purely from that env var — see the
	// package comment above for why that happens with no Option here.
	memExporter := tracetest.NewInMemoryExporter()
	providers, err := telemetry.New(ctx,
		telemetry.WithResource(res),
		telemetry.WithSpanProcessors(sdktrace.NewSimpleSpanProcessor(memExporter)),
	)
	if err != nil {
		log.Fatalf("failed to init telemetry: %v", err)
	}
	providers.SetGlobalOtelProviders()

	// THIS defer is exactly what solucao/exercicio-4-sem-shutdown/main.go
	// removes. Without it, a BatchSpanProcessor-backed exporter (the OTLP one
	// wired above, if OTEL_EXPORTER_OTLP_ENDPOINT is set) buffers spans in
	// memory and only flushes on its own periodic timer or on
	// Shutdown/ForceFlush — see README Exercícios for the real span counts
	// with and without this line.
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := providers.Shutdown(shutdownCtx); err != nil {
			log.Printf("telemetry shutdown failed: %v", err)
		}
	}()

	if endpoint, ok := os.LookupEnv("OTEL_EXPORTER_OTLP_ENDPOINT"); ok {
		fmt.Printf("→ also exporting via OTLP to %s (e.g. Jaeger — see README/make infra-up-jaeger)\n", endpoint)
	} else {
		fmt.Println("→ OTEL_EXPORTER_OTLP_ENDPOINT not set: only the in-memory span tree below; no collector received anything.")
	}

	r, err := runner.NewInMemory("lab18-telemetria-app", root)
	if err != nil {
		log.Fatalf("runner.NewInMemory: %v", err)
	}
	msg := &genai.Content{Parts: []*genai.Part{{Text: service}}}

	fmt.Printf("→ investigating %q (ADK_LAB_MAXCONCURRENCY=%d, ADK_LAB_SLEEP=%s)\n\n", service, maxConcurrency, sleep)
	for event, err := range r.Run(ctx, "lab18-user", "lab18-session", msg, agent.RunConfig{}) {
		if err != nil {
			log.Fatalf("run failed: %v", err)
		}
		// consolidate is a plain workflow.NewFunctionNode, so its return
		// value lands only in Event.Output, never Event.Content — the same
		// distinction labs/09-fanout-fanin/investigators_test.go checks via
		// event.Output.(string) with a "REPORT:" prefix. dispatch ALSO
		// fills Event.Output (its own bare-string return, the parsed
		// service name) — the prefix check is what tells the two apart,
		// same as Lab 09's test.
		if s, ok := event.Output.(string); ok && strings.HasPrefix(s, "REPORT:") {
			fmt.Println(s)
		}
	}

	fmt.Println("\n--- span tree (from the in-memory exporter) ---")
	renderSpanTree(os.Stdout, memExporter.GetSpans())
}
