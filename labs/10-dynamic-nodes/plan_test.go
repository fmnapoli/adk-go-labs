package main

import (
	"reflect"
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
)

// TestSeverityTier cobre os dois limiares exatos (mesmos números do Lab 08:
// thresholdTicket=1.0 vira thresholdDegraded, thresholdPage=20.0 vira
// thresholdOutage) e as bordas fora deles.
func TestSeverityTier(t *testing.T) {
	tests := []struct {
		name string
		rate float64
		want string
	}{
		{"zero é healthy", 0, tierHealthy},
		{"logo abaixo do limiar degraded é healthy", 0.99, tierHealthy},
		{"exatamente no limiar degraded", 1.0, tierDegraded},
		{"entre os dois limiares é degraded", 10.0, tierDegraded},
		{"logo abaixo do limiar outage é degraded", 19.99, tierDegraded},
		{"exatamente no limiar outage", 20.0, tierOutage},
		{"bem acima é outage", 71.5, tierOutage},
		{"cem por cento é outage", 100, tierOutage},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := severityTier(tc.rate); got != tc.want {
				t.Errorf("severityTier(%v) = %q, want %q", tc.rate, got, tc.want)
			}
		})
	}
}

// TestParseIncident cobre o formato "service errorRatePct" e as mesmas
// classes de erro de parseAlert (Lab 07/08): contagem de campos errada,
// não numérico, fora de [0,100].
func TestParseIncident(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Incident
		wantErr bool
	}{
		{name: "válido", raw: "auth-gateway 71.5", want: Incident{Service: "auth-gateway", ErrorRatePct: 71.5}},
		{name: "válido, taxa zero", raw: "search-indexer 0", want: Incident{Service: "search-indexer", ErrorRatePct: 0}},
		{name: "campo a mais", raw: "auth-gateway outage 71.5", wantErr: true},
		{name: "campo faltando", raw: "auth-gateway", wantErr: true},
		{name: "vazio", raw: "", wantErr: true},
		{name: "taxa não numérica", raw: "auth-gateway high", wantErr: true},
		{name: "taxa negativa", raw: "auth-gateway -1", wantErr: true},
		{name: "taxa acima de 100", raw: "auth-gateway 101", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseIncident(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseIncident(%q) = %+v, nil; want error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseIncident(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("parseIncident(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}
}

// TestPlanSteps é o teste central desta parte do lab: para cada
// severityTier, planSteps devolve um plano de TAMANHO e CONTEÚDO
// diferentes — a prova, ainda no nível da função pura (antes de qualquer
// grafo), de que a topologia realmente varia com os dados.
func TestPlanSteps(t *testing.T) {
	tests := []struct {
		name     string
		incident Incident
		want     []Step
	}{
		{
			name:     "healthy: só check",
			incident: Incident{Service: "search-indexer", ErrorRatePct: 0.3},
			want: []Step{
				{Kind: StepCheck, RunTag: "pre"},
			},
		},
		{
			name:     "degraded: check + notify",
			incident: Incident{Service: "checkout-api", ErrorRatePct: 4.2},
			want: []Step{
				{Kind: StepCheck, RunTag: "pre"},
				{Kind: StepNotify, RunTag: "notify"},
			},
		},
		{
			name:     "outage: check, restart, check, notify",
			incident: Incident{Service: "auth-gateway", ErrorRatePct: 71.5},
			want: []Step{
				{Kind: StepCheck, RunTag: "pre"},
				{Kind: StepRestart, RunTag: "restart"},
				{Kind: StepCheck, RunTag: "post"},
				{Kind: StepNotify, RunTag: "notify"},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := planSteps(tc.incident)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("planSteps(%+v) = %+v, want %+v", tc.incident, got, tc.want)
			}
		})
	}
}

// TestPlanSteps_RunTagsUniqueWithinPlan confirma a propriedade que main.go
// depende para workflow.WithRunID funcionar: nenhum RunTag se repete dentro
// do MESMO plano, para nenhuma das três severidades — mesmo o plano de
// outage, que chama StepCheck duas vezes, usa dois RunTag diferentes
// ("pre"/"post").
func TestPlanSteps_RunTagsUniqueWithinPlan(t *testing.T) {
	for _, rate := range []float64{0.3, 4.2, 71.5} {
		steps := planSteps(Incident{Service: "x", ErrorRatePct: rate})
		seen := map[string]bool{}
		for _, s := range steps {
			if seen[s.RunTag] {
				t.Errorf("ErrorRatePct=%v: RunTag %q repeated within one plan: %+v", rate, s.RunTag, steps)
			}
			seen[s.RunTag] = true
		}
	}
}

// runResponder runs buildResponder()'s graph once via runner.NewInMemory
// (offline, same no-LLM pattern as labs/07-09) and returns the final
// PLAYBOOK: string plus every StepResult event the responder's children
// emitted, in the order they were produced.
func runResponder(t *testing.T, raw string) (report string, steps []StepResult) {
	t.Helper()

	root, err := buildResponder()
	if err != nil {
		t.Fatalf("buildResponder: %v", err)
	}
	r, err := runner.NewInMemory("lab10-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	msg := &genai.Content{Parts: []*genai.Part{{Text: raw}}}
	for event, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("r.Run: %v", err)
		}
		if s, ok := event.Output.(string); ok && strings.HasPrefix(s, "PLAYBOOK:") {
			report = s
		}
		if sr, ok := event.Output.(StepResult); ok {
			steps = append(steps, sr)
		}
	}
	if report == "" {
		t.Fatalf("no PLAYBOOK: event observed for input %q", raw)
	}
	return report, steps
}

// TestGraph_TopologyVariesWithData is the test that matters: it proves,
// running the real graph end to end (not just planSteps in isolation),
// that the NUMBER of RunNode activations genuinely differs by incident —
// the property a static []workflow.Edge graph (Labs 07-09) cannot express,
// because its edges are the same for every input.
func TestGraph_TopologyVariesWithData(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		wantSteps int
		wantKinds []StepKind
	}{
		{"healthy (search-indexer, 0.3%)", "search-indexer 0.3", 1, []StepKind{StepCheck}},
		{"degraded (checkout-api, 4.2%)", "checkout-api 4.2", 2, []StepKind{StepCheck, StepNotify}},
		{"outage (auth-gateway, 71.5%)", "auth-gateway 71.5", 4, []StepKind{StepCheck, StepRestart, StepCheck, StepNotify}},
	}

	var observedStepCounts []int
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			report, steps := runResponder(t, tc.raw)
			observedStepCounts = append(observedStepCounts, len(steps))

			if len(steps) != tc.wantSteps {
				t.Fatalf("responder ran %d RunNode-dispatched steps for %q, want %d (report:\n%s)", len(steps), tc.raw, tc.wantSteps, report)
			}
			var gotKinds []StepKind
			for _, s := range steps {
				gotKinds = append(gotKinds, s.Kind)
			}
			if !reflect.DeepEqual(gotKinds, tc.wantKinds) {
				t.Errorf("step kinds = %v, want %v", gotKinds, tc.wantKinds)
			}
			if !strings.Contains(report, "PLAYBOOK: ") {
				t.Errorf("report = %q, missing PLAYBOOK: prefix", report)
			}
		})
	}

	// The graph-shape claim only means something if the counts actually
	// differ between runs — a bug that always produced the same plan
	// length would still pass each subtest above in isolation.
	if observedStepCounts[0] == observedStepCounts[1] || observedStepCounts[1] == observedStepCounts[2] {
		t.Errorf("plan lengths did not vary across severities: %v (topology should differ by input)", observedStepCounts)
	}
}

// TestGraph_WithRunID_SameChildTwiceDistinctIdentity is the outage plan's
// case: "check" is the same *workflow.FunctionNode called twice
// (RunTag "pre" and "post"). Without WithRunID both calls would still get
// distinct auto-counter ids within this single activation (see README
// Teoria) — this test instead confirms the POSITIVE property main.go
// relies on: each call's own NodeInfo.Path is stamped with the RunTag
// passed to WithRunID, not the auto-counter, proving the identity actually
// used is the stable one main.go chose, not an accident of call order.
func TestGraph_WithRunID_SameChildTwiceDistinctIdentity(t *testing.T) {
	root, err := buildResponder()
	if err != nil {
		t.Fatalf("buildResponder: %v", err)
	}
	r, err := runner.NewInMemory("lab10-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}
	msg := &genai.Content{Parts: []*genai.Part{{Text: "auth-gateway 71.5"}}}

	var checkPaths []string
	for event, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("r.Run: %v", err)
		}
		if event.NodeInfo == nil {
			continue
		}
		if sr, ok := event.Output.(StepResult); ok && sr.Kind == StepCheck {
			checkPaths = append(checkPaths, event.NodeInfo.Path)
		}
	}

	if len(checkPaths) != 2 {
		t.Fatalf("observed %d check-node events, want 2 (paths=%v)", len(checkPaths), checkPaths)
	}
	if checkPaths[0] == checkPaths[1] {
		t.Fatalf("both check calls stamped the same NodeInfo.Path %q, want distinct paths (one per WithRunID)", checkPaths[0])
	}
	if !strings.HasSuffix(checkPaths[0], "check@pre") {
		t.Errorf("first check path = %q, want suffix \"check@pre\"", checkPaths[0])
	}
	if !strings.HasSuffix(checkPaths[1], "check@post") {
		t.Errorf("second check path = %q, want suffix \"check@post\"", checkPaths[1])
	}
}

// TestGraph_BranchAndScope is the "make the lab show it rather than assert
// it" test: instead of trusting the WithUseSubBranch/WithIsolationScope
// godocs, it inspects what each child ACTUALLY observed via
// ctx.Branch()/ctx.IsolationScope(), stamped into its own StepResult
// (main.go's newStepNodes). Uses the outage plan, which exercises all
// three RunNode option combinations main.go wires: check (plain,
// WithRunID only), restart (+WithIsolationScope), notify
// (+WithUseSubBranch).
func TestGraph_BranchAndScope(t *testing.T) {
	_, steps := runResponder(t, "auth-gateway 71.5")

	byKindAndTag := map[string]StepResult{}
	for _, s := range steps {
		// RunTag isn't on StepResult, but check's two calls are
		// distinguished by order (pre then post) — index them positionally.
		key := string(s.Kind)
		if _, dup := byKindAndTag[key]; dup {
			key += "#2"
		}
		byKindAndTag[key] = s
	}

	checkPre, ok := byKindAndTag["check"]
	if !ok {
		t.Fatalf("no first check result observed (results=%+v)", steps)
	}
	restart, ok := byKindAndTag["restart"]
	if !ok {
		t.Fatalf("no restart result observed (results=%+v)", steps)
	}
	notify, ok := byKindAndTag["notify"]
	if !ok {
		t.Fatalf("no notify result observed (results=%+v)", steps)
	}

	// check: plain RunNode (only WithRunID) — inherits the responder's own
	// branch (root/empty, since nothing upstream forked it) and no scope.
	if checkPre.Branch != "" {
		t.Errorf("check.Branch = %q, want \"\" (plain RunNode inherits the parent branch)", checkPre.Branch)
	}
	if checkPre.Scope != "" {
		t.Errorf("check.Scope = %q, want \"\" (no WithIsolationScope passed)", checkPre.Scope)
	}

	// restart: WithIsolationScope(incident.Service) — scope is the literal
	// service name; branch is untouched (still inherited), since
	// WithIsolationScope and WithUseSubBranch are independent knobs.
	if restart.Scope != "auth-gateway" {
		t.Errorf("restart.Scope = %q, want %q (WithIsolationScope(incident.Service))", restart.Scope, "auth-gateway")
	}
	if restart.Branch != "" {
		t.Errorf("restart.Branch = %q, want \"\" (WithIsolationScope alone does not touch Branch)", restart.Branch)
	}

	// notify: WithUseSubBranch() — branch becomes a NEW value derived from
	// the child's own name@runID ("notify@notify"), not the parent's
	// (empty) branch; scope stays empty (no WithIsolationScope passed).
	if notify.Branch == "" {
		t.Errorf("notify.Branch = \"\", want a non-empty sub-branch (WithUseSubBranch)")
	}
	if !strings.Contains(notify.Branch, "notify@notify") {
		t.Errorf("notify.Branch = %q, want it to contain \"notify@notify\" (deriveSubBranch(name+\"@\"+runID))", notify.Branch)
	}
	if notify.Scope != "" {
		t.Errorf("notify.Scope = %q, want \"\" (no WithIsolationScope passed to the notify call)", notify.Scope)
	}

	// The two options are observably different mechanisms, not aliases of
	// each other: restart's scope is a plain string equal to the service
	// name (exact-match filtering, per Event.IsolationScope's godoc);
	// notify's branch is a dotted path derived from name+runID (prefix
	// filtering). Confirms they don't produce the same shape of value.
	if restart.Scope == notify.Branch {
		t.Errorf("restart.Scope and notify.Branch coincide (%q) — expected different mechanisms to produce different values", restart.Scope)
	}
}
