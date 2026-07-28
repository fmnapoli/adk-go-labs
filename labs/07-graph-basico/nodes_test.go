package main

import (
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/workflow"
)

// TestParseAlert cobre o formato aceito ("service message errorRatePct") e
// as três formas de malformado que parseAlert precisa rejeitar: campo
// faltando, taxa não numérica, taxa fora de [0,100].
func TestParseAlert(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Alert
		wantErr bool
	}{
		{
			name: "formato válido",
			raw:  "checkout-api latency 4.2",
			want: Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 4.2},
		},
		{
			name: "taxa zero é válida (limite inferior)",
			raw:  "search-indexer noise 0",
			want: Alert{Service: "search-indexer", Message: "noise", ErrorRatePct: 0},
		},
		{
			name: "taxa cem é válida (limite superior)",
			raw:  "auth-gateway outage 100",
			want: Alert{Service: "auth-gateway", Message: "outage", ErrorRatePct: 100},
		},
		{
			name:    "campo faltando (só 2 campos)",
			raw:     "checkout-api latency",
			wantErr: true,
		},
		{
			name:    "campo faltando (só service)",
			raw:     "checkout-api",
			wantErr: true,
		},
		{
			name:    "campo a mais (4 campos)",
			raw:     "checkout-api high latency 4.2",
			wantErr: true,
		},
		{
			name:    "taxa não numérica",
			raw:     "checkout-api latency muito-alta",
			wantErr: true,
		},
		{
			name:    "taxa negativa, fora de [0,100]",
			raw:     "checkout-api latency -1",
			wantErr: true,
		},
		{
			name:    "taxa acima de 100, fora de [0,100]",
			raw:     "checkout-api latency 100.1",
			wantErr: true,
		},
		{
			name:    "string vazia",
			raw:     "",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseAlert(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseAlert(%q) = %+v, nil; want error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAlert(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("parseAlert(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}
}

// TestEnrich cobre o mapeamento taxa→severidade, inclusive nas bordas
// exatas dos limiares (info/warning/critical/page).
func TestEnrich(t *testing.T) {
	tests := []struct {
		name         string
		errorRatePct float64
		wantSeverity string
	}{
		{name: "abaixo do primeiro limiar", errorRatePct: 0.99, wantSeverity: "info"},
		{name: "exatamente no limiar de warning (1.0)", errorRatePct: 1.0, wantSeverity: "warning"},
		{name: "logo abaixo do limiar de critical", errorRatePct: 4.99, wantSeverity: "warning"},
		{name: "exatamente no limiar de critical (5.0)", errorRatePct: 5.0, wantSeverity: "critical"},
		{name: "logo abaixo do limiar de page", errorRatePct: 19.99, wantSeverity: "critical"},
		{name: "exatamente no limiar de page (20.0)", errorRatePct: 20.0, wantSeverity: "page"},
		{name: "bem acima do limiar de page", errorRatePct: 71.5, wantSeverity: "page"},
		{name: "zero fica info", errorRatePct: 0, wantSeverity: "info"},
		{name: "cem fica page", errorRatePct: 100, wantSeverity: "page"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			alert := Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: tc.errorRatePct}
			got := enrich(alert)

			if got.Severity != tc.wantSeverity {
				t.Errorf("enrich(%+v).Severity = %q, want %q", alert, got.Severity, tc.wantSeverity)
			}
			if got.Runbook == "" {
				t.Errorf("enrich(%+v).Runbook is empty, want a runbook for severity %q", alert, got.Severity)
			}
			if got.Alert != alert {
				t.Errorf("enrich(%+v).Alert = %+v, want the original alert unchanged", alert, got.Alert)
			}
		})
	}
}

// TestRender confirma que a linha final inclui serviço, severidade e
// runbook — os três dados que um humano lendo o alerta precisa.
func TestRender(t *testing.T) {
	e := enrich(Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 4.2})
	got := render(e)

	for _, want := range []string{e.Alert.Service, e.Severity, e.Runbook} {
		if !strings.Contains(got, want) {
			t.Errorf("render(%+v) = %q, missing %q", e, got, want)
		}
	}
}

// TestGraph_EndToEnd monta o grafo Start → parse → enrich → render como
// workflowagent.New faz em main.go, e roda o agent.Agent resultante de
// ponta a ponta com runner.NewInMemory — sem nenhum LLM envolvido, porque
// nenhum nó usa um. É o padrão real (não um mock caseiro) para executar um
// agent.Agent fora do launcher: runner.NewInMemory cria sessão/artifact/
// memory em memória e runner.Run devolve o mesmo iter.Seq2[*session.Event,
// error] que o launcher consome — só que aqui inspecionamos o último
// evento com Output não-nulo diretamente, em vez de imprimir no console.
func TestGraph_EndToEnd(t *testing.T) {
	parseNode := workflow.NewFunctionNode("parse", func(_ agent.Context, input string) (Alert, error) {
		return parseAlert(input)
	}, workflow.NodeConfig{})
	enrichNode := workflow.NewFunctionNode("enrich", func(_ agent.Context, input Alert) (Enriched, error) {
		return enrich(input), nil
	}, workflow.NodeConfig{})
	renderNode := workflow.NewFunctionNode("render", func(_ agent.Context, input Enriched) (string, error) {
		return render(input), nil
	}, workflow.NodeConfig{})

	edges := workflow.Chain(workflow.Start, parseNode, enrichNode, renderNode)

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "alert_pipeline_test",
		Description: "Test-only copy of the Lab 07 graph: parse -> enrich -> render.",
		Edges:       edges,
	})
	if err != nil {
		t.Fatalf("workflowagent.New: %v", err)
	}

	r, err := runner.NewInMemory("lab07-test-app", root)
	if err != nil {
		t.Fatalf("runner.NewInMemory: %v", err)
	}

	msg := &genai.Content{Parts: []*genai.Part{{Text: "checkout-api latency 4.2"}}}

	var lastOutput any
	nodeEvents := 0
	for event, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("r.Run: %v", err)
		}
		if event.Output != nil {
			lastOutput = event.Output
			nodeEvents++
		}
	}

	// Um evento de output por FunctionNode (parse, enrich, render); Start
	// é um sentinel e não emite nada.
	if nodeEvents != 3 {
		t.Errorf("nodeEvents = %d, want 3 (parse, enrich, render)", nodeEvents)
	}

	got, ok := lastOutput.(string)
	if !ok {
		t.Fatalf("last output = %v (%T), want string", lastOutput, lastOutput)
	}

	want := render(enrich(Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 4.2}))
	if got != want {
		t.Errorf("graph output = %q, want %q", got, want)
	}
}
