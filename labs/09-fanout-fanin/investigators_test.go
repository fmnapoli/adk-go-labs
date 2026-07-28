package main

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/workflow"
)

// TestParseService cobre a única validação do nó dispatch: entrada vazia
// (após trim) é erro; qualquer outra coisa passa adiante, mesmo um nome de
// serviço desconhecido — quem decide o que fazer com um serviço desconhecido
// é cada investigador, não o dispatch (ver comentário de parseService,
// investigators.go).
func TestParseService(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "nome válido", raw: "checkout-api", want: "checkout-api"},
		{name: "espaços ao redor são removidos", raw: "  auth-gateway  ", want: "auth-gateway"},
		{name: "serviço desconhecido passa adiante (não é erro aqui)", raw: "shadow-billing", want: "shadow-billing"},
		{name: "string vazia é erro", raw: "", wantErr: true},
		{name: "só espaços é erro", raw: "   ", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseService(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseService(%q) = %q, nil; want error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseService(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("parseService(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

// TestInvestigateMetrics cobre os quatro serviços do fixture (mesmos valores
// de labs/01-tools/sre.go:76-79) mais o fallback de serviço desconhecido.
func TestInvestigateMetrics(t *testing.T) {
	tests := []struct {
		service      string
		wantContains []string
	}{
		{service: "checkout-api", wantContains: []string{"degraded", "4.20%", "sa-east-1"}},
		{service: "payments-worker", wantContains: []string{"healthy", "0.01%", "sa-east-1"}},
		{service: "search-indexer", wantContains: []string{"healthy", "0.30%", "us-east-1"}},
		{service: "auth-gateway", wantContains: []string{"outage", "71.50%", "sa-east-1"}},
		{service: "shadow-billing", wantContains: []string{"unknown service"}},
	}
	for _, tc := range tests {
		t.Run(tc.service, func(t *testing.T) {
			got := investigateMetrics(tc.service)
			if got.Investigator != investigatorMetrics {
				t.Errorf("Investigator = %q, want %q", got.Investigator, investigatorMetrics)
			}
			if got.Service != tc.service {
				t.Errorf("Service = %q, want %q", got.Service, tc.service)
			}
			for _, want := range tc.wantContains {
				if !strings.Contains(got.Detail, want) {
					t.Errorf("Detail = %q, missing %q", got.Detail, want)
				}
			}
		})
	}
}

// TestInvestigateDeploys cobre o único deploy do fixture marcado como
// INCIDENT-LINKED (checkout-api v4.18.0, ver postmortem-2026-05-checkout-deploy.md)
// contra os três estáveis, mais o fallback de serviço desconhecido.
func TestInvestigateDeploys(t *testing.T) {
	tests := []struct {
		service          string
		wantContains     []string
		wantIncidentLine bool
	}{
		{service: "checkout-api", wantContains: []string{"v4.18.0", "INCIDENT-LINKED"}, wantIncidentLine: true},
		{service: "auth-gateway", wantContains: []string{"v2.9.1", "not incident-linked", "stale JWKS cache"}},
		{service: "payments-worker", wantContains: []string{"v1.4.2", "not incident-linked"}},
		{service: "search-indexer", wantContains: []string{"v3.0.5", "not incident-linked"}},
		{service: "shadow-billing", wantContains: []string{"unknown service"}},
	}
	for _, tc := range tests {
		t.Run(tc.service, func(t *testing.T) {
			got := investigateDeploys(tc.service)
			if got.Investigator != investigatorDeploys {
				t.Errorf("Investigator = %q, want %q", got.Investigator, investigatorDeploys)
			}
			for _, want := range tc.wantContains {
				if !strings.Contains(got.Detail, want) {
					t.Errorf("Detail = %q, missing %q", got.Detail, want)
				}
			}
			if !tc.wantIncidentLine && strings.Contains(got.Detail, "INCIDENT-LINKED") {
				t.Errorf("Detail = %q, unexpectedly INCIDENT-LINKED", got.Detail)
			}
		})
	}
}

// TestInvestigateDependencies cobre o único serviço com consumidores no
// fixture (auth-gateway → checkout-api, payments-worker — ver
// postmortem-2026-03-auth-outage.md), os serviços com zero consumidores
// conhecidos, e o fallback de serviço desconhecido — as três Findings são
// deliberadamente distintas (ver comentário de dependencyFixture).
func TestInvestigateDependencies(t *testing.T) {
	tests := []struct {
		service      string
		wantContains []string
	}{
		{service: "auth-gateway", wantContains: []string{"2 downstream consumer(s)", "checkout-api", "payments-worker"}},
		{service: "checkout-api", wantContains: []string{"no known downstream consumers"}},
		{service: "search-indexer", wantContains: []string{"no known downstream consumers"}},
		{service: "shadow-billing", wantContains: []string{"unknown service", "no dependency graph"}},
	}
	for _, tc := range tests {
		t.Run(tc.service, func(t *testing.T) {
			got := investigateDependencies(tc.service)
			if got.Investigator != investigatorDependencies {
				t.Errorf("Investigator = %q, want %q", got.Investigator, investigatorDependencies)
			}
			for _, want := range tc.wantContains {
				if !strings.Contains(got.Detail, want) {
					t.Errorf("Detail = %q, missing %q", got.Detail, want)
				}
			}
		})
	}
}

// TestMerge_DeterministicRegardlessOfOrder é o teste que pega o bug clássico
// de fan-in: alimenta merge com as 6 permutações completas de 3 Findings
// (exaustivo, não amostrado — 3! é pequeno o bastante para testar todas) e
// exige que a saída seja idêntica, byte a byte, em todas elas. Um merge que
// dependesse da ordem de chegada (ex.: Findings[0].Service em vez de
// sorted[0].Service, ou nenhum sort.Slice) passaria com uma ordem "de sorte"
// durante o desenvolvimento e produziria um Report diferente a cada corrida
// real, onde a ordem de conclusão dos três ramos paralelos não é controlada
// por ninguém — ver Exercício 3 do README para reproduzir esse bug de
// propósito.
func TestMerge_DeterministicRegardlessOfOrder(t *testing.T) {
	base := []Finding{
		{Investigator: investigatorDependencies, Service: "auth-gateway", Detail: "2 downstream consumer(s): checkout-api, payments-worker"},
		{Investigator: investigatorDeploys, Service: "auth-gateway", Detail: "v2.9.1 deployed 2026-02-20 10:00 UTC (not incident-linked)"},
		{Investigator: investigatorMetrics, Service: "auth-gateway", Detail: "outage, 71.50% error rate (sa-east-1)"},
	}
	permutations := [][3]int{
		{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0},
	}

	want := merge(append([]Finding{}, base...))
	for _, perm := range permutations {
		t.Run(fmt.Sprintf("order=%v", perm), func(t *testing.T) {
			shuffled := []Finding{base[perm[0]], base[perm[1]], base[perm[2]]}
			got := merge(shuffled)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("merge(%v) = %+v, want %+v (order-dependent output — the classic fan-in bug)", perm, got, want)
			}
		})
	}
}

// TestMerge_Empty confirma que merge não entra em pânico sobre uma entrada
// vazia (sorted[0] indexaria fora dos limites sem essa guarda) — cenário
// exercitado se algum dia um join com zero predecessores existisse.
func TestMerge_Empty(t *testing.T) {
	got := merge(nil)
	want := Report{}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("merge(nil) = %+v, want %+v", got, want)
	}
}

// TestGraph_FanOutFanIn é o teste no nível do grafo: monta o mesmo
// buildFanOutFanIn de main.go, roda via runner.NewInMemory (offline, sem
// LLM — o mesmo padrão de labs/07-graph-basico/nodes_test.go e
// labs/08-routing/triage_test.go) e confirma duas propriedades que só um
// teste de ponta a ponta prova:
//
//  1. consolidate roda EXATAMENTE uma vez por execução — a barreira do join
//     não deixa vazar múltiplas ativações, mesmo com 3 predecessores.
//  2. Cada execução do consolidate viu as 3 Findings (não uma, não duas) —
//     a barreira não libera cedo.
//
// Verificação real feita ao construir este lab (não deixada no código):
// removendo metricsNode de AddFanIn em main.go (`eb.AddFanIn(joinNode,
// deploysNode, dependenciesNode)`, sem metricsNode) e rodando
// TestGraph_FanOutFanIn — o resultado NÃO foi o que a intuição sugere
// primeiro ("o join trava esperando um predecessor que nunca chega"). O
// join só sabe esperar pelos predecessores que as ARESTAS declaram; tirar
// metricsNode de AddFanIn tira metricsNode da lista de predecessores que o
// join reconhece, então ele passa a ativar normalmente depois de só 2
// (deploysNode, dependenciesNode) — metricsNode continua rodando (ainda
// está em AddFanOut), só que agora é um beco sem saída, sem sucessor
// nenhum. O teste falhou de um jeito diferente e mais rápido: o guard de
// defesa `len(gathered) != 3` do próprio consolidate (main.go) disparou:
//
//	r.Run: consolidate: expected 3 findings from the join barrier, got 2
//
// Revertida a aresta, os 3 subtestes voltam a passar. Ver README
// Troubleshooting para a transcrição completa e o porquê de "trava"
// não ser o resultado real.
func TestGraph_FanOutFanIn(t *testing.T) {
	tests := []struct {
		name    string
		service string
	}{
		{name: "serviço com incidente conhecido (auth-gateway)", service: "auth-gateway"},
		{name: "serviço saudável (search-indexer)", service: "search-indexer"},
		{name: "serviço desconhecido no fixture", service: "shadow-billing"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root, err := buildFanOutFanIn(0)
			if err != nil {
				t.Fatalf("buildFanOutFanIn: %v", err)
			}

			r, err := runner.NewInMemory("lab09-test-app", root)
			if err != nil {
				t.Fatalf("runner.NewInMemory: %v", err)
			}

			msg := &genai.Content{Parts: []*genai.Part{{Text: tc.service}}}

			var reports []string
			branches := map[string]string{}
			for event, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
				if err != nil {
					t.Fatalf("r.Run: %v", err)
				}
				if s, ok := event.Output.(string); ok && strings.HasPrefix(s, "REPORT:") {
					reports = append(reports, s)
				}
				// Each investigator's own emitted event carries its Finding
				// as Output; Finding.Investigator identifies which one it
				// was, and Event.Branch (stamped by the scheduler's fan-out
				// path — scheduler.go:913-925 — as "<investigator>@1" since
				// this graph's root branch is empty) is what proves the
				// three investigators ran on structurally separate branches,
				// not just "one after another" on a shared one.
				if f, ok := event.Output.(Finding); ok {
					branches[f.Investigator] = event.Branch
				}
			}

			if len(reports) != 1 {
				t.Fatalf("consolidate produced %d REPORT: events, want exactly 1 (got %v)", len(reports), reports)
			}
			report := reports[0]
			for _, investigator := range []string{investigatorMetrics, investigatorDeploys, investigatorDependencies} {
				if !strings.Contains(report, "- "+investigator+":") {
					t.Errorf("report missing investigator %q — join did not see all 3 branches:\n%s", investigator, report)
				}
			}
			if !strings.Contains(report, "REPORT: "+tc.service) {
				t.Errorf("report = %q, want it to start with \"REPORT: %s\"", report, tc.service)
			}

			// Branch isolation: each investigator ran on its own sub-branch
			// (fan-out gives each non-Join successor "<parent>.<name>@1" —
			// or the bare "<name>@1" when, as here, the parent branch is
			// root/empty — scheduler.go:913-925), proving the graph
			// structurally kept the three investigations apart rather than
			// merely running them one after another on a shared branch.
			// Observed for real: "metrics@1", "deploys@1",
			// "dependencies@1".
			seen := map[string]bool{}
			for name, branch := range branches {
				if branch == "" {
					t.Errorf("investigator %q ran with an empty Branch, want a fan-out sub-branch", name)
					continue
				}
				if seen[branch] {
					t.Errorf("branch %q reused by more than one investigator, want each branch distinct", branch)
				}
				seen[branch] = true
			}
			if len(seen) != 3 {
				t.Errorf("observed %d distinct investigator branches, want 3 (branches=%v)", len(seen), branches)
			}
		})
	}
}

// TestGraph_FanOutFanIn_ConsolidateCallCount instruments consolidate's call
// count directly (independent of REPORT: text parsing) with an atomic
// counter, as a second, structurally different confirmation of property 1
// above: exactly one activation of the consolidate node per run, regardless
// of how many times metrics/deploys/dependencies write to session state
// concurrently.
func TestGraph_FanOutFanIn_ConsolidateCallCount(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	var seenFindings [][]string

	dispatchNode := workflow.NewFunctionNode("dispatch", func(_ agent.Context, raw string) (string, error) {
		return parseService(raw)
	}, workflow.NodeConfig{})
	metricsNode := workflow.NewFunctionNode(investigatorMetrics, func(_ agent.Context, service string) (Finding, error) {
		return investigateMetrics(service), nil
	}, workflow.NodeConfig{})
	deploysNode := workflow.NewFunctionNode(investigatorDeploys, func(_ agent.Context, service string) (Finding, error) {
		return investigateDeploys(service), nil
	}, workflow.NodeConfig{})
	dependenciesNode := workflow.NewFunctionNode(investigatorDependencies, func(_ agent.Context, service string) (Finding, error) {
		return investigateDependencies(service), nil
	}, workflow.NodeConfig{})
	joinNode := workflow.NewJoinNode("join")
	consolidateNode := workflow.NewFunctionNode("consolidate", func(_ agent.Context, gathered map[string]any) (string, error) {
		calls.Add(1)
		var names []string
		for name := range gathered {
			names = append(names, name)
		}
		mu.Lock()
		seenFindings = append(seenFindings, names)
		mu.Unlock()
		return consolidate(gathered)
	}, workflow.NodeConfig{})

	eb := workflow.NewEdgeBuilder()
	eb.Add(workflow.Start, dispatchNode)
	eb.AddFanOut(dispatchNode, metricsNode, deploysNode, dependenciesNode)
	eb.AddFanIn(joinNode, metricsNode, deploysNode, dependenciesNode)
	eb.Add(joinNode, consolidateNode)

	w, err := workflow.New("fanout_fanin_instrumented", eb.Build())
	if err != nil {
		t.Fatalf("workflow.New: %v", err)
	}
	root, err := agent.New(agent.Config{Name: "fanout_fanin_instrumented", Run: w.Run})
	if err != nil {
		t.Fatalf("agent.New: %v", err)
	}

	r, err := runner.NewInMemory("lab09-instrumented-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}
	msg := &genai.Content{Parts: []*genai.Part{{Text: "auth-gateway"}}}
	for _, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("r.Run: %v", err)
		}
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("consolidate called %d times, want exactly 1; per-call findings seen: %v", got, seenFindings)
	}
	if len(seenFindings) != 1 || len(seenFindings[0]) != 3 {
		t.Fatalf("consolidate's single call saw findings %v, want exactly 3 keys", seenFindings)
	}
}

// TestFanOut_MaxConcurrencyTiming is the evidence, not the assertion: it
// wraps the three investigators in artificially slow FunctionNodes
// (time.Sleep, standing in for a real metrics/deploy/dependency API call)
// and measures wall-clock time for the same 3-way fan-out under
// WithMaxConcurrency(1) versus WithMaxConcurrency(3). If the branches truly
// run concurrently, cap=1 (forced sequential — the same FIFO behaviour
// reference/adk-go/workflow/max_concurrency_test.go's
// TestMaxConcurrency_PendingDispatchedFIFO documents) should take
// approximately 3x as long as cap=3. The thresholds below are deliberately
// loose (2x, not 3x) to tolerate scheduler/CI jitter while still failing if
// concurrency silently regressed to fully sequential.
func TestFanOut_MaxConcurrencyTiming(t *testing.T) {
	const sleep = 150 * time.Millisecond

	build := func(maxConcurrency int) (agent.Agent, error) {
		slow := func(name string, investigate func(string) Finding) *workflow.FunctionNode {
			return workflow.NewFunctionNode(name, func(_ agent.Context, service string) (Finding, error) {
				time.Sleep(sleep)
				return investigate(service), nil
			}, workflow.NodeConfig{})
		}
		dispatchNode := workflow.NewFunctionNode("dispatch", func(_ agent.Context, raw string) (string, error) {
			return parseService(raw)
		}, workflow.NodeConfig{})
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

		w, err := workflow.New("fanout_fanin_timing", eb.Build(), workflow.WithMaxConcurrency(maxConcurrency))
		if err != nil {
			return nil, err
		}
		return agent.New(agent.Config{Name: "fanout_fanin_timing", Run: w.Run})
	}

	run := func(t *testing.T, maxConcurrency int) time.Duration {
		t.Helper()
		root, err := build(maxConcurrency)
		if err != nil {
			t.Fatalf("build(%d): %v", maxConcurrency, err)
		}
		r, err := runner.NewInMemory("lab09-timing-app", root)
		if err != nil {
			t.Fatalf("runner.NewInMemory: %v", err)
		}
		msg := &genai.Content{Parts: []*genai.Part{{Text: "auth-gateway"}}}

		start := time.Now()
		for _, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
			if err != nil {
				t.Fatalf("r.Run: %v", err)
			}
		}
		return time.Since(start)
	}

	cap1 := run(t, 1)
	cap3 := run(t, 3)
	t.Logf("WithMaxConcurrency(1): %v   WithMaxConcurrency(3): %v   (3 branches x %v sleep each)", cap1, cap3, sleep)

	if cap3 >= cap1 {
		t.Errorf("cap=3 duration %v >= cap=1 duration %v, want cap=3 clearly faster (branches did not overlap)", cap3, cap1)
	}
	if cap1 < 2*sleep {
		t.Errorf("cap=1 duration %v, want >= %v (2x sleep — investigators did not run sequentially under the cap)", cap1, 2*sleep)
	}
	if cap3 > 2*sleep {
		t.Errorf("cap=3 duration %v, want < %v (2x sleep — branches did not overlap under the higher cap)", cap3, 2*sleep)
	}
}
