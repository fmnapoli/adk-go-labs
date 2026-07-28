// Exercício 4 (quebrado de propósito) — telemetria configurada, Shutdown
// nunca chamado.
//
// Este programa é ../../main.go com UMA linha removida: o `defer
// providers.Shutdown(...)`. Tudo mais — o grafo, o exporter em memória, a
// exportação OTLP condicional a OTEL_EXPORTER_OTLP_ENDPOINT — é idêntico.
//
// # O que quebra, e por que "funciona localmente" engana
//
// telemetry.New (reference/adk-go/telemetry/setup_otel.go:170-206) usa
// sdktrace.NewBatchSpanProcessor para QUALQUER exporter que a env var
// OTEL_EXPORTER_OTLP_ENDPOINT configura (setup_otel.go:182) — o mesmo
// processor que o Cloud Trace usa (setup_otel.go:191). BatchSpanProcessor
// não exporta span por span: ele acumula num buffer e só manda o lote
// quando (a) o buffer enche, (b) o timer periódico dispara (5s por padrão
// no SDK do Go — muito mais que os ~150ms que este grafo leva pra rodar
// inteiro), ou (c) alguém chama ForceFlush/Shutdown explicitamente. Um
// processo que roda o grafo e sai (return de main, sem (c) acontecer) mata o
// goroutine em background do processor no meio do caminho — o lote nunca
// sai.
//
// A pegadinha real, a que faz esse bug sobreviver em produção sem ninguém
// notar: este programa TAMBÉM mantém o exporter em memória
// (tracetest.NewInMemoryExporter, via um SimpleSpanProcessor SÍNCRONO —
// exporta a cada span.End(), sem buffer nenhum). A árvore de spans impressa
// no terminal abaixo vai aparecer PERFEITA, com os mesmos sete spans de
// sempre — porque esse caminho nunca dependeu de Shutdown. É o caminho que
// vai pro Jaeger (ou Cloud Trace, em produção) que fica vazio. Rodar este
// programa e só olhar o terminal não mostra o bug; é preciso olhar o
// COLETOR.
//
// # Como comparar de verdade
//
//	docker compose --profile otel up -d   # ou: make infra-up-jaeger
//	# roda a versão CORRETA (../../main.go) primeiro, pra ter uma baseline:
//	OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 go run ../.. auth-gateway
//	curl -s 'http://localhost:16686/api/traces?service=adk-lab-18-telemetria' | \
//	  python3 -c 'import json,sys; d=json.load(sys.stdin); print(len(d["data"][-1]["spans"]), "spans")'
//	# --> 7 spans (ver README, Exercícios)
//
//	# agora a versão QUEBRADA:
//	OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 go run . auth-gateway
//	curl -s 'http://localhost:16686/api/traces?service=adk-lab-18-telemetria' | \
//	  python3 -c 'import json,sys; d=json.load(sys.stdin); print(len(d["data"]), "traces total (should be unchanged: no new trace arrived)")'
//	# --> a contagem de traces não muda: a nova invocação nunca chegou ao Jaeger
//
// O README (Exercícios, item 4) documenta a contagem real observada rodando
// isto.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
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

const defaultInvestigatorSleep = 150 * time.Millisecond

// --- everything below to buildFanOutFanIn/consolidate is copied verbatim
// from ../../main.go and ../../investigators.go (duplication approved for
// solucao/ — see labs/18-telemetria/README.md). The only edit in this whole
// file relative to ../../main.go is the missing defer Shutdown in main().

const (
	investigatorMetrics      = "metrics"
	investigatorDeploys      = "deploys"
	investigatorDependencies = "dependencies"
)

type Finding struct {
	Investigator string
	Service      string
	Detail       string
}

func parseService(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("expected a service name, got empty input")
	}
	return s, nil
}

var metricsFixture = map[string]struct {
	Status       string
	Region       string
	ErrorRatePct float64
}{
	"auth-gateway": {Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5},
}

func investigateMetrics(service string) Finding {
	m, ok := metricsFixture[service]
	if !ok {
		return Finding{Investigator: investigatorMetrics, Service: service, Detail: "unknown service — no metrics on record"}
	}
	return Finding{Investigator: investigatorMetrics, Service: service, Detail: fmt.Sprintf("%s, %.2f%% error rate (%s)", m.Status, m.ErrorRatePct, m.Region)}
}

var deployFixture = map[string]struct {
	Version        string
	DeployedAt     string
	IncidentLinked bool
	Note           string
}{
	"auth-gateway": {Version: "v2.9.1", DeployedAt: "2026-02-20 10:00 UTC", IncidentLinked: false, Note: "no deploy in the 2026-03-11 incident window — that outage was a stale JWKS cache, not a bad deploy"},
}

func investigateDeploys(service string) Finding {
	d, ok := deployFixture[service]
	if !ok {
		return Finding{Investigator: investigatorDeploys, Service: service, Detail: "unknown service — no deploy history on record"}
	}
	incident := "not incident-linked"
	if d.IncidentLinked {
		incident = "INCIDENT-LINKED"
	}
	return Finding{Investigator: investigatorDeploys, Service: service, Detail: fmt.Sprintf("%s deployed %s (%s) — %s", d.Version, d.DeployedAt, incident, d.Note)}
}

var dependencyFixture = map[string][]string{
	"auth-gateway": {"checkout-api", "payments-worker"},
}

func investigateDependencies(service string) Finding {
	consumers, ok := dependencyFixture[service]
	if !ok {
		return Finding{Investigator: investigatorDependencies, Service: service, Detail: "unknown service — no dependency graph on record"}
	}
	return Finding{Investigator: investigatorDependencies, Service: service, Detail: fmt.Sprintf("%d downstream consumer(s): %s", len(consumers), strings.Join(consumers, ", "))}
}

func consolidate(gathered map[string]any) (string, error) {
	if len(gathered) != 3 {
		return "", fmt.Errorf("consolidate: expected 3 findings from the join barrier, got %d", len(gathered))
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "REPORT: got %d findings\n", len(gathered))
	for name, v := range gathered {
		f, ok := v.(Finding)
		if !ok {
			return "", fmt.Errorf("consolidate: investigator %q produced %T, want Finding", name, v)
		}
		fmt.Fprintf(&sb, "- %s: %s\n", f.Investigator, f.Detail)
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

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
		Description: "Broken-on-purpose: same graph as labs/18-telemetria, telemetry configured but Shutdown never called.",
		Run:         w.Run,
	})
}

func main() {
	ctx := context.Background()

	service := "auth-gateway"
	if len(os.Args) > 1 {
		service = os.Args[1]
	}

	root, err := buildFanOutFanIn(0, defaultInvestigatorSleep)
	if err != nil {
		log.Fatalf("failed to build fan-out/fan-in workflow: %v", err)
	}

	res, err := resource.New(ctx, resource.WithAttributes(
		semconv.ServiceName("adk-lab-18-telemetria"),
	))
	if err != nil {
		log.Fatalf("failed to build otel resource: %v", err)
	}

	memExporter := tracetest.NewInMemoryExporter()
	providers, err := telemetry.New(ctx,
		telemetry.WithResource(res),
		telemetry.WithSpanProcessors(sdktrace.NewSimpleSpanProcessor(memExporter)),
	)
	if err != nil {
		log.Fatalf("failed to init telemetry: %v", err)
	}
	providers.SetGlobalOtelProviders()

	// THE BUG: no `defer providers.Shutdown(ctx)` here. Compare with
	// ../../main.go, which has it. See the package comment above for what
	// this loses and why the terminal output below does NOT show it.

	if endpoint, ok := os.LookupEnv("OTEL_EXPORTER_OTLP_ENDPOINT"); ok {
		fmt.Printf("→ also exporting via OTLP to %s — but Shutdown is never called, see package comment\n", endpoint)
	} else {
		fmt.Println("→ OTEL_EXPORTER_OTLP_ENDPOINT not set: run with it set against Jaeger to see the bug (README, Exercícios item 4).")
	}

	r, err := runner.NewInMemory("lab18-broken-app", root)
	if err != nil {
		log.Fatalf("runner.NewInMemory: %v", err)
	}
	msg := &genai.Content{Parts: []*genai.Part{{Text: service}}}

	for event, err := range r.Run(ctx, "lab18-user", "lab18-session", msg, agent.RunConfig{}) {
		if err != nil {
			log.Fatalf("run failed: %v", err)
		}
		if s, ok := event.Output.(string); ok && strings.HasPrefix(s, "REPORT:") {
			fmt.Println(s)
		}
	}

	fmt.Println("\n--- span tree (from the in-memory exporter — this one is fine, see package comment) ---")
	for _, s := range memExporter.GetSpans() {
		fmt.Printf("%s  dur=%s\n", s.Name, s.EndTime.Sub(s.StartTime).Round(time.Microsecond))
	}
	// No Shutdown call, no ForceFlush — main() returns and the process
	// exits here. If OTEL_EXPORTER_OTLP_ENDPOINT was set, the OTLP
	// BatchSpanProcessor's buffered spans die with it.
}
