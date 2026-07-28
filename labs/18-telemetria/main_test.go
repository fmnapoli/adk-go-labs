package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/telemetry"
)

// sharedExporter backs every test in this file. It MUST be set up exactly
// once per test binary, in TestMain, not per-test — go.opentelemetry.io/otel
// wires its global TracerProvider delegate through a sync.Once
// (internal/global/state.go:85, delegateTraceOnce.Do(...) inside
// SetTracerProvider): the ADK's own package-level tracer
// (reference/adk-go/internal/telemetry/telemetry.go:54,
// otel.GetTracerProvider().Tracer(...)) gets bound to whichever provider
// wins that FIRST SetTracerProvider call and never rebinds to a later one,
// even though otel.SetTracerProvider itself happily "succeeds" on every
// call. A first version of this test called telemetry.New +
// SetGlobalOtelProviders fresh inside runTraced for every test function —
// the first test passed, and every test after it saw zero spans (real
// output below, not hypothetical): the ADK's tracer was still delegating to
// the FIRST test's (by then Shutdown'd) provider. TestMain below sets up
// telemetry once for the whole binary; runTraced only resets and re-reads
// the one shared in-memory exporter.
var sharedExporter *tracetest.InMemoryExporter

func TestMain(m *testing.M) {
	sharedExporter = tracetest.NewInMemoryExporter()
	providers, err := telemetry.New(context.Background(),
		telemetry.WithSpanProcessors(sdktrace.NewSimpleSpanProcessor(sharedExporter)),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "telemetry.New:", err)
		os.Exit(1)
	}
	providers.SetGlobalOtelProviders()
	code := m.Run()
	_ = providers.Shutdown(context.Background()) // best effort; process exits right after
	os.Exit(code)
}

// wantSpanNames is the exact set of spans one run of buildFanOutFanIn must
// produce: one invoke_agent for the root (agent.New, not workflowagent.New —
// see main.go's package comment for why it's invoke_agent, not
// invoke_workflow) and one invoke_node per non-Start node in the graph.
var wantSpanNames = []string{
	"invoke_agent fanout_fanin_telemetria",
	"invoke_node dispatch",
	"invoke_node metrics",
	"invoke_node deploys",
	"invoke_node dependencies",
	"invoke_node join",
	"invoke_node consolidate",
}

// runTraced builds the fan-out graph with the given maxConcurrency and
// per-investigator sleep, runs it once for "auth-gateway" through
// runner.NewInMemory (the same offline, no-LLM technique established in
// labs/09-fanout-fanin/investigators_test.go and labs/15-guardrails), and
// returns every span the run produced from the shared in-memory exporter
// TestMain wired up. No collector, no network, no model. Not safe to call
// from parallel subtests (t.Parallel) — sharedExporter is reset then read
// back around a single run, so two runs racing would interleave spans.
func runTraced(t *testing.T, maxConcurrency int, sleep time.Duration) tracetest.SpanStubs {
	t.Helper()
	sharedExporter.Reset()

	root, err := buildFanOutFanIn(maxConcurrency, sleep)
	if err != nil {
		t.Fatalf("buildFanOutFanIn(%d, %s): %v", maxConcurrency, sleep, err)
	}
	r, err := runner.NewInMemory("lab18-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}
	msg := &genai.Content{Parts: []*genai.Part{{Text: "auth-gateway"}}}
	for _, runErr := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
		if runErr != nil {
			t.Fatalf("r.Run: %v", runErr)
		}
	}
	return sharedExporter.GetSpans()
}

func mustFindSpan(t *testing.T, spans tracetest.SpanStubs, name string) tracetest.SpanStub {
	t.Helper()
	s, ok := findSpan(spans, name)
	if !ok {
		t.Fatalf("no span named %q, have: %v", name, spanNames(spans))
	}
	return s
}

// TestSpanTree_NamesAndHierarchy proves the two structural claims from
// main.go's package comment: exactly the seven expected span names appear
// (no more, no fewer — no "execute_tool", no duplicate activations), and
// all six invoke_node spans are DIRECT children of the invoke_agent root —
// siblings, not a chain nested to match the graph's dispatch → {fan-out} →
// join → consolidate shape.
func TestSpanTree_NamesAndHierarchy(t *testing.T) {
	spans := runTraced(t, 0, 5*time.Millisecond)

	if len(spans) != len(wantSpanNames) {
		t.Fatalf("got %d spans, want %d\ngot:  %v\nwant: %v", len(spans), len(wantSpanNames), spanNames(spans), wantSpanNames)
	}
	seen := make(map[string]bool, len(wantSpanNames))
	for _, name := range wantSpanNames {
		seen[name] = false
	}
	for _, s := range spans {
		if _, ok := seen[s.Name]; !ok {
			t.Errorf("unexpected span %q", s.Name)
			continue
		}
		seen[s.Name] = true
	}
	for name, ok := range seen {
		if !ok {
			t.Errorf("missing expected span %q", name)
		}
	}

	root := mustFindSpan(t, spans, "invoke_agent fanout_fanin_telemetria")
	for _, name := range wantSpanNames[1:] {
		s := mustFindSpan(t, spans, name)
		if s.Parent.SpanID() != root.SpanContext.SpanID() {
			t.Errorf("%s: parent span id = %s, want root's span id %s (should be a direct child of the root, not nested under another node)",
				name, s.Parent.SpanID(), root.SpanContext.SpanID())
		}
	}
}

// TestSpanTree_InvestigatorsOverlapAtConcurrency3 is the span-level version
// of Lab 09's wall-clock proof (investigators_test.go's
// TestFanOut_MaxConcurrencyTiming, 150ms concurrent vs 451ms serial): with
// maxConcurrency=3 (unlimited for three branches), the three investigator
// spans must have genuinely overlapping [start,end) intervals — not just a
// faster total, actual concurrent execution, visible from inside the trace.
func TestSpanTree_InvestigatorsOverlapAtConcurrency3(t *testing.T) {
	const sleep = 40 * time.Millisecond
	spans := runTraced(t, 3, sleep)

	metrics := mustFindSpan(t, spans, "invoke_node metrics")
	deploys := mustFindSpan(t, spans, "invoke_node deploys")
	dependencies := mustFindSpan(t, spans, "invoke_node dependencies")

	pairs := []struct {
		name string
		a, b tracetest.SpanStub
	}{
		{"metrics/deploys", metrics, deploys},
		{"metrics/dependencies", metrics, dependencies},
		{"deploys/dependencies", deploys, dependencies},
	}
	for _, p := range pairs {
		if !overlaps(p.a, p.b) {
			t.Errorf("%s do not overlap at maxConcurrency=3: [%s,%s] vs [%s,%s] — concurrency did not happen",
				p.name, p.a.StartTime, p.a.EndTime, p.b.StartTime, p.b.EndTime)
		}
	}
}

// TestSpanTree_InvestigatorsSequentialAtConcurrency1 is the mirror image:
// with maxConcurrency=1, the scheduler serializes the three branches
// (reference/adk-go/workflow/max_concurrency_test.go's
// TestMaxConcurrency_PendingDispatchedFIFO), so no two investigator spans
// should overlap at all.
func TestSpanTree_InvestigatorsSequentialAtConcurrency1(t *testing.T) {
	const sleep = 15 * time.Millisecond
	spans := runTraced(t, 1, sleep)

	metrics := mustFindSpan(t, spans, "invoke_node metrics")
	deploys := mustFindSpan(t, spans, "invoke_node deploys")
	dependencies := mustFindSpan(t, spans, "invoke_node dependencies")

	pairs := []struct {
		name string
		a, b tracetest.SpanStub
	}{
		{"metrics/deploys", metrics, deploys},
		{"metrics/dependencies", metrics, dependencies},
		{"deploys/dependencies", deploys, dependencies},
	}
	for _, p := range pairs {
		if overlaps(p.a, p.b) {
			t.Errorf("%s overlap at maxConcurrency=1: [%s,%s] vs [%s,%s] — expected strictly sequential execution",
				p.name, p.a.StartTime, p.a.EndTime, p.b.StartTime, p.b.EndTime)
		}
	}
}

// TestSpanTree_JoinWaitsForSlowestInvestigator is the trace-level proof of
// "the barrier costs Y": join is a workflow.NewJoinNode, activated only
// after all three predecessors complete (join_node.go:27-31) — so its span
// must not start before the LAST investigator span ends, regardless of how
// much earlier the other two finished.
func TestSpanTree_JoinWaitsForSlowestInvestigator(t *testing.T) {
	const sleep = 20 * time.Millisecond
	spans := runTraced(t, 3, sleep)

	metrics := mustFindSpan(t, spans, "invoke_node metrics")
	deploys := mustFindSpan(t, spans, "invoke_node deploys")
	dependencies := mustFindSpan(t, spans, "invoke_node dependencies")
	join := mustFindSpan(t, spans, "invoke_node join")

	slowestEnd := metrics.EndTime
	for _, s := range []tracetest.SpanStub{deploys, dependencies} {
		if s.EndTime.After(slowestEnd) {
			slowestEnd = s.EndTime
		}
	}
	if join.StartTime.Before(slowestEnd) {
		t.Errorf("join started at %s, before the slowest investigator finished at %s — the barrier let a straggler through",
			join.StartTime, slowestEnd)
	}
}
