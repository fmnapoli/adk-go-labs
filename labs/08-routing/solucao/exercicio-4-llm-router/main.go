// Exercício 4 do Lab 08 — medir o LLM-as-router contra a função pura.
//
// O modo ADK_LAB_ROUTER=llm de ../../main.go já prova que "o grafo decide,
// não o LLM" na prática: o classificador é um llmagent, mas quem despacha
// para page/ticket/ignore continua sendo o grafo, comparando
// Event.Routes contra cada workflow.StringRoute. O que aquele modo não
// mede é a pergunta óbvia que vem depois: se um humano confia nessa rota,
// quão perto ela fica da função pura que o modo determinístico usa?
//
// Este programa roda os MESMOS 10 alertas por dois caminhos — classify()
// (../../triage.go, restaurada aqui) e um grafo LLM-router idêntico ao de
// main.go — e conta em quantos das 10 entradas as duas rotas concordam.
// Cada Run usa uma sessão nova (runner.NewInMemory por alerta) para não
// deixar histórico de um alerta contaminar o próximo.
//
// Requer GOOGLE_API_KEY (ou GOOGLE_GENAI_USE_VERTEXAI) — via .env ou
// exportado no shell; internal/labkit.MustModel carrega o .env sozinho.
//
//	go run ./labs/08-routing/solucao/exercicio-4-llm-router
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// Cópia mínima e independente de ../../triage.go — cada solução deste lab
// roda standalone, duplicação é intencional (ver solucao/README.md).
type Alert struct {
	Service      string
	Message      string
	ErrorRatePct float64
}

const (
	RoutePage   = "page"
	RouteTicket = "ticket"
	RouteIgnore = "ignore"
)

const (
	thresholdTicket = 1.0
	thresholdPage   = 20.0
)

var knownServices = map[string]struct{}{
	"checkout-api":    {},
	"payments-worker": {},
	"search-indexer":  {},
	"auth-gateway":    {},
}

func classify(a Alert) string {
	if _, known := knownServices[a.Service]; !known {
		return RouteTicket
	}
	switch {
	case a.ErrorRatePct >= thresholdPage:
		return RoutePage
	case a.ErrorRatePct >= thresholdTicket:
		return RouteTicket
	default:
		return RouteIgnore
	}
}

const classifierInstruction = `You triage SRE alerts for an on-call rotation.
You receive an alert as JSON with fields "Service", "Message" and
"ErrorRatePct" (a percentage). Classify it using these rules, in order:

1. If Service is NOT one of checkout-api, payments-worker, search-indexer,
   auth-gateway: answer "ticket" (unknown service — a human must decide).
2. Else if ErrorRatePct >= 20: answer "page".
3. Else if ErrorRatePct >= 1: answer "ticket".
4. Else: answer "ignore".

Respond ONLY via the required JSON schema.`

func classifierOutputSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"route": {
				Type:        genai.TypeString,
				Enum:        []string{RoutePage, RouteTicket, RouteIgnore},
				Description: "The dispatch route for this alert: page, ticket, or ignore.",
			},
		},
		Required: []string{"route"},
	}
}

// parseClassifierOutput — mesma lógica de ../../main.go: com OutputSchema, o
// ADK entrega o JSON já decodificado como map[string]any, não como texto
// (ver comentário mais detalhado em ../../main.go).
func parseClassifierOutput(in any) string {
	var route string
	switch v := in.(type) {
	case map[string]any:
		route, _ = v["route"].(string)
	case string:
		var payload struct {
			Route string `json:"route"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(v)), &payload); err == nil {
			route = payload.Route
		}
	}
	switch route = strings.ToLower(strings.TrimSpace(route)); route {
	case RoutePage, RouteTicket, RouteIgnore:
		return route
	default:
		return "unrecognized"
	}
}

// fixtures — 10 alertas fixos, consistentes com labs/01-tools/sre.go's
// serviceFleet (checkout-api, payments-worker, search-indexer, auth-gateway)
// mais dois casos de serviço desconhecido. Cobrem os três destinos e as
// bordas dos limiares — a mesma variedade de labs/08-routing/triage_test.go.
var fixtures = []Alert{
	{Service: "auth-gateway", Message: "outage", ErrorRatePct: 71.5},   // page
	{Service: "auth-gateway", Message: "outage", ErrorRatePct: 20.0},   // page, borda exata
	{Service: "checkout-api", Message: "latency", ErrorRatePct: 4.2},   // ticket
	{Service: "checkout-api", Message: "latency", ErrorRatePct: 19.99}, // ticket, logo abaixo de page
	{Service: "checkout-api", Message: "latency", ErrorRatePct: 1.0},   // ticket, borda exata
	{Service: "search-indexer", Message: "noise", ErrorRatePct: 0.3},   // ignore
	{Service: "payments-worker", Message: "noise", ErrorRatePct: 0.01}, // ignore
	{Service: "search-indexer", Message: "noise", ErrorRatePct: 0.99},  // ignore, logo abaixo de ticket
	{Service: "unknown-svc", Message: "???", ErrorRatePct: 71.5},       // fallback ticket
	{Service: "shadow-billing", Message: "spike", ErrorRatePct: 0.5},   // fallback ticket
}

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx)

	classifier, err := llmagent.New(llmagent.Config{
		Name:         "triage_classifier",
		Model:        model,
		Description:  "Classifies an SRE alert into page, ticket, or ignore.",
		Instruction:  classifierInstruction,
		OutputSchema: classifierOutputSchema(),
	})
	if err != nil {
		log.Fatalf("failed to create classifier agent: %v", err)
	}

	classifyNode, err := workflow.NewAgentNode(classifier, workflow.NodeConfig{})
	if err != nil {
		log.Fatalf("failed to create classify node: %v", err)
	}

	routeNode := workflow.NewEmittingFunctionNode("route_llm",
		func(c agent.Context, in any, emit func(*session.Event) error) (any, error) {
			ev := session.NewEvent(c, c.InvocationID())
			ev.Routes = []string{parseClassifierOutput(in)}
			return nil, emit(ev)
		}, workflow.NodeConfig{})

	pageNode := workflow.NewFunctionNode("page", func(_ agent.Context, _ any) (string, error) {
		return RoutePage, nil
	}, workflow.NodeConfig{})
	ticketNode := workflow.NewFunctionNode("ticket", func(_ agent.Context, _ any) (string, error) {
		return RouteTicket, nil
	}, workflow.NodeConfig{})
	ignoreNode := workflow.NewFunctionNode("ignore", func(_ agent.Context, _ any) (string, error) {
		return RouteIgnore, nil
	}, workflow.NodeConfig{})
	reviewNode := workflow.NewFunctionNode("review", func(_ agent.Context, _ any) (string, error) {
		return "unrecognized", nil
	}, workflow.NodeConfig{})

	edges := workflow.Concat(
		workflow.Chain(workflow.Start, classifyNode, routeNode),
		[]workflow.Edge{
			{From: routeNode, To: pageNode, Route: workflow.StringRoute(RoutePage)},
			{From: routeNode, To: ticketNode, Route: workflow.StringRoute(RouteTicket)},
			{From: routeNode, To: ignoreNode, Route: workflow.StringRoute(RouteIgnore)},
			{From: routeNode, To: reviewNode, Route: workflow.Default},
		},
	)

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "alert_triage_llm_measure",
		Description: "Runs the LLM router over fixed alerts to measure agreement with classify().",
		Edges:       edges,
		SubAgents:   []agent.Agent{classifier},
	})
	if err != nil {
		log.Fatalf("failed to create workflow agent: %v", err)
	}

	agree := 0
	for i, a := range fixtures {
		want := classify(a)

		r, err := runner.NewInMemory("lab08-exercicio4", root)
		if err != nil {
			log.Fatalf("runner.NewInMemory: %v", err)
		}

		payload, err := json.Marshal(a)
		if err != nil {
			log.Fatalf("marshal alert: %v", err)
		}
		msg := &genai.Content{Parts: []*genai.Part{{Text: string(payload)}}}

		var got string
		for event, err := range r.Run(ctx, "measure-user", fmt.Sprintf("measure-session-%d", i), msg, agent.RunConfig{}) {
			if err != nil {
				log.Fatalf("r.Run: %v", err)
			}
			if s, ok := event.Output.(string); ok && s != "" {
				got = s
			}
		}

		mark := "MISMATCH"
		if got == want {
			mark = "match"
			agree++
		}
		fmt.Printf("%2d. %-15s rate=%6.2f%%  classify=%-6s  llm=%-12s  %s\n",
			i+1, a.Service, a.ErrorRatePct, want, got, mark)
	}

	fmt.Printf("\n%d/%d entradas: LLM concordou com classify()\n", agree, len(fixtures))
	os.Exit(0)
}
