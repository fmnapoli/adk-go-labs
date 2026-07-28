package main

import (
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// TestClassify cobre os três destinos, as bordas exatas dos dois limiares, e
// o fallback de entrada inesperada (serviço desconhecido). classify nunca
// vê agent.Context nem I/O — é só uma tabela sobre a função pura.
func TestClassify(t *testing.T) {
	tests := []struct {
		name  string
		alert Alert
		want  string
	}{
		{
			name:  "page: bem acima do limiar (auth-gateway outage)",
			alert: Alert{Service: "auth-gateway", Message: "outage", ErrorRatePct: 71.5},
			want:  RoutePage,
		},
		{
			name:  "page: exatamente no limiar (20.0)",
			alert: Alert{Service: "auth-gateway", Message: "outage", ErrorRatePct: 20.0},
			want:  RoutePage,
		},
		{
			name:  "ticket: logo abaixo do limiar de page (19.99)",
			alert: Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 19.99},
			want:  RouteTicket,
		},
		{
			name:  "ticket: dentro da faixa (checkout-api degraded no Lab 01)",
			alert: Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 4.2},
			want:  RouteTicket,
		},
		{
			name:  "ticket: exatamente no limiar (1.0)",
			alert: Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 1.0},
			want:  RouteTicket,
		},
		{
			name:  "ignore: logo abaixo do limiar de ticket (0.99)",
			alert: Alert{Service: "search-indexer", Message: "noise", ErrorRatePct: 0.99},
			want:  RouteIgnore,
		},
		{
			name:  "ignore: taxa baixa (payments-worker healthy no Lab 01)",
			alert: Alert{Service: "payments-worker", Message: "noise", ErrorRatePct: 0.01},
			want:  RouteIgnore,
		},
		{
			name:  "ignore: zero",
			alert: Alert{Service: "search-indexer", Message: "noise", ErrorRatePct: 0},
			want:  RouteIgnore,
		},
		{
			name:  "fallback: serviço desconhecido vira ticket mesmo com taxa de nível page",
			alert: Alert{Service: "unknown-svc", Message: "???", ErrorRatePct: 71.5},
			want:  RouteTicket,
		},
		{
			name:  "fallback: serviço desconhecido vira ticket mesmo com taxa de nível ignore",
			alert: Alert{Service: "unknown-svc", Message: "???", ErrorRatePct: 0.01},
			want:  RouteTicket,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := classify(tc.alert)
			if got != tc.want {
				t.Errorf("classify(%+v) = %q, want %q", tc.alert, got, tc.want)
			}
		})
	}
}

// TestParseAlert só confirma que a cópia deste lab do parser do Lab 07 se
// comporta igual — a tabela completa de malformados já vive em
// labs/07-graph-basico/nodes_test.go; repeti-la inteira aqui não ensinaria
// nada novo sobre routing.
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
		{name: "campo faltando", raw: "checkout-api latency", wantErr: true},
		{name: "taxa não numérica", raw: "checkout-api latency muito-alta", wantErr: true},
		{name: "taxa fora de [0,100]", raw: "checkout-api latency 100.1", wantErr: true},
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

// buildDeterministicEdges monta o mesmo grafo determinístico de main.go
// (Start → parse → classify ─ page/ticket/ignore/Default → review), como
// unidade independente e reconstruída aqui — o mesmo padrão de
// labs/07-graph-basico/nodes_test.go (TestGraph_EndToEnd), que também
// reconstrói os nós em vez de chamar main().
func buildDeterministicEdges() []workflow.Edge {
	parseNode := workflow.NewFunctionNode("parse", func(_ agent.Context, input string) (Alert, error) {
		return parseAlert(input)
	}, workflow.NodeConfig{})

	classifyNode := workflow.NewEmittingFunctionNode("classify",
		func(c agent.Context, a Alert, emit func(*session.Event) error) (any, error) {
			ev := session.NewEvent(c, c.InvocationID())
			ev.Routes = []string{classify(a)}
			ev.Output = a
			return nil, emit(ev)
		}, workflow.NodeConfig{})

	pageNode := workflow.NewFunctionNode("page", func(_ agent.Context, a Alert) (string, error) {
		return renderPage(a), nil
	}, workflow.NodeConfig{})
	ticketNode := workflow.NewFunctionNode("ticket", func(_ agent.Context, a Alert) (string, error) {
		return renderTicket(a), nil
	}, workflow.NodeConfig{})
	ignoreNode := workflow.NewFunctionNode("ignore", func(_ agent.Context, a Alert) (string, error) {
		return renderIgnore(a), nil
	}, workflow.NodeConfig{})
	reviewNode := workflow.NewFunctionNode("review", func(_ agent.Context, a Alert) (string, error) {
		return renderReview(a), nil
	}, workflow.NodeConfig{})

	return workflow.Concat(
		workflow.Chain(workflow.Start, parseNode, classifyNode),
		[]workflow.Edge{
			{From: classifyNode, To: pageNode, Route: workflow.StringRoute(RoutePage)},
			{From: classifyNode, To: ticketNode, Route: workflow.StringRoute(RouteTicket)},
			{From: classifyNode, To: ignoreNode, Route: workflow.StringRoute(RouteIgnore)},
			{From: classifyNode, To: reviewNode, Route: workflow.Default},
		},
	)
}

// TestGraph_Dispatch é o teste que importa de verdade: ele prova que cada
// classe chega no NÓ certo, não só que classify() devolve a string certa —
// as duas propriedades são diferentes (classify pode estar perfeita e uma
// aresta pode estar ligada ao nó errado). Cada nó terminal produz um
// prefixo distinguível (PAGE:/TICKET:/IGNORED:), então a asserção não tem
// ambiguidade sobre qual nó realmente rodou.
//
// Sem LLM, sem rede — roda offline via runner.NewInMemory, o mesmo caminho
// público que labs/07-graph-basico/nodes_test.go estabeleceu.
func TestGraph_Dispatch(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantPrefix string
	}{
		{name: "page chega no nó page", raw: "auth-gateway outage 71.5", wantPrefix: "PAGE:"},
		{name: "ticket chega no nó ticket", raw: "checkout-api latency 4.2", wantPrefix: "TICKET:"},
		{name: "ignore chega no nó ignore", raw: "search-indexer noise 0.3", wantPrefix: "IGNORED:"},
		{
			name:       "serviço desconhecido cai no fallback ticket, não em review",
			raw:        "unknown-svc weird 71.5",
			wantPrefix: "TICKET:",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root, err := workflowagent.New(workflowagent.Config{
				Name:  "alert_triage_test",
				Edges: buildDeterministicEdges(),
			})
			if err != nil {
				t.Fatalf("workflowagent.New: %v", err)
			}

			r, err := runner.NewInMemory("lab08-test-app", root)
			if err != nil {
				t.Fatalf("runner.NewInMemory: %v", err)
			}

			msg := &genai.Content{Parts: []*genai.Part{{Text: tc.raw}}}

			var lastOutput any
			for event, err := range r.Run(t.Context(), "test-user", "test-session", msg, agent.RunConfig{}) {
				if err != nil {
					t.Fatalf("r.Run: %v", err)
				}
				if event.Output != nil {
					lastOutput = event.Output
				}
			}

			got, ok := lastOutput.(string)
			if !ok {
				t.Fatalf("last output = %v (%T), want string (a terminal node's rendered line)", lastOutput, lastOutput)
			}
			if !strings.HasPrefix(got, tc.wantPrefix) {
				t.Errorf("graph output = %q, want prefix %q (wrong node reached — mis-wired edge?)", got, tc.wantPrefix)
			}
		})
	}
}
