// Lab 08 — Routing (Módulo 4): despacho condicional no grafo.
//
// O Lab 06 fechou mostrando que sequentialagent/parallelagent/loopagent não
// conseguem expressar "se X, rode Y; senão, rode Z" — as três formas sempre
// rodam toda a SubAgents que você deu a elas. O Lab 07 introduziu topologia
// explícita ([]workflow.Edge) mas ainda como uma corrente linear, sem
// bifurcação. Este lab pluga a peça que faltava: workflow.Edge já tem um
// campo Route (workflow.go:118) desde o Lab 07 — aqui ele finalmente é
// usado.
//
// O grafo: Start → parse → classify ─┬─ "page"   → page
//
//	├─ "ticket" → ticket
//	├─ "ignore" → ignore
//	└─ Default  → review
//
// classify (triage.go) é uma função Go pura — devolve sempre uma de três
// strings. O nó "classify" (workflow.NewEmittingFunctionNode) não decide
// nada sozinho: ele chama classify e escreve o resultado em Event.Routes;
// quem decide qual nó roda a seguir é o grafo, comparando esse Event.Routes
// contra o workflow.StringRoute de cada aresta de saída. Essa separação —
// "quem decide" nunca é a mesma peça que "quem despacha" — é o ponto central
// do lab, e continua valendo no segundo modo abaixo, onde quem classifica é
// um LLM em vez de uma função pura.
//
// Segundo modo: ADK_LAB_ROUTER=llm troca o nó "classify" por um llmagent com
// OutputSchema restrito a {"route": "page"|"ticket"|"ignore"} (o mesmo
// padrão do Lab 02), envelopado por workflow.NewAgentNode. O restante do
// grafo — as quatro arestas de saída, os quatro nós terminais — não muda
// uma linha: o LLM só troca QUEM preenche Event.Routes, não COMO o grafo
// usa esse valor para despachar. É por isso que o Default sobrevive aos
// dois modos: no modo determinístico ele nunca dispara (classify é total
// sobre as três strings que os StringRoute comparam); no modo LLM ele é a
// rede de segurança de verdade, para o dia em que o modelo responder algo
// fora do schema.
//
//	go run ./labs/08-routing console
//	ADK_LAB_ROUTER=llm go run ./labs/08-routing console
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
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// alertStateKey is where the "parse" node stashes the Alert it produced, in
// session state. Deterministic mode never reads it back — classify's output
// (the Alert) flows to the classifier node directly via the edge. LLM mode
// needs it: the classifier llmagent's output is JSON text, not an Alert, so
// the route node that follows it recovers the original Alert from state
// instead of from its own typed input. See route_llm below.
const alertStateKey = "lab08_alert"

// classifierInstruction is the only prompt the LLM classifier sees in
// ADK_LAB_ROUTER=llm mode. The three thresholds mirror classify (triage.go)
// exactly, so Exercício 4 (README) can measure how often the model agrees
// with the pure function on the same input.
const classifierInstruction = `You triage SRE alerts for an on-call rotation.
You receive an alert as JSON with fields "Service", "Message" and
"ErrorRatePct" (a percentage). Classify it using these rules, in order:

1. If Service is NOT one of checkout-api, payments-worker, search-indexer,
   auth-gateway: answer "ticket" (unknown service — a human must decide).
2. Else if ErrorRatePct >= 20: answer "page".
3. Else if ErrorRatePct >= 1: answer "ticket".
4. Else: answer "ignore".

Respond ONLY via the required JSON schema.`

func main() {
	ctx := context.Background()

	parseNode := workflow.NewFunctionNode("parse", func(c agent.Context, input string) (Alert, error) {
		a, err := parseAlert(input)
		if err != nil {
			return Alert{}, err
		}
		if err := c.Session().State().Set(alertStateKey, a); err != nil {
			return Alert{}, fmt.Errorf("stash alert in session state: %w", err)
		}
		return a, nil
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

	var (
		edges     []workflow.Edge
		subAgents []agent.Agent
		graphName = "alert_triage"
		graphDesc = "Parses an SRE alert and dispatches it deterministically to page, ticket, or ignore."
	)

	if os.Getenv("ADK_LAB_ROUTER") == "llm" {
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

		// route_llm turns the classifier's JSON reply into a routing event.
		// It never sees the Alert as its typed input (the classifier's
		// output is text, not Alert) — it recovers it from session state,
		// where "parse" stashed it. See alertStateKey.
		routeNode := workflow.NewEmittingFunctionNode("route_llm",
			func(c agent.Context, in any, emit func(*session.Event) error) (any, error) {
				var a Alert
				if v, err := c.Session().State().Get(alertStateKey); err == nil {
					if typed, ok := v.(Alert); ok {
						a = typed
					}
				}

				ev := session.NewEvent(c, c.InvocationID())
				ev.Routes = []string{parseClassifierOutput(in)}
				ev.Output = a
				return nil, emit(ev)
			}, workflow.NodeConfig{})

		edges = workflow.Concat(
			workflow.Chain(workflow.Start, parseNode, classifyNode, routeNode),
			[]workflow.Edge{
				{From: routeNode, To: pageNode, Route: workflow.StringRoute(RoutePage)},
				{From: routeNode, To: ticketNode, Route: workflow.StringRoute(RouteTicket)},
				{From: routeNode, To: ignoreNode, Route: workflow.StringRoute(RouteIgnore)},
				{From: routeNode, To: reviewNode, Route: workflow.Default},
			},
		)
		// Register the wrapped LLM agent so the runner can resolve its
		// event author; otherwise it logs a harmless "Event from an
		// unknown agent: triage_classifier" on every turn.
		subAgents = []agent.Agent{classifier}
		graphName = "alert_triage_llm"
		graphDesc = "Parses an SRE alert, asks an LLM to classify it, and lets the graph dispatch on the emitted route."
	} else {
		classifyNode := workflow.NewEmittingFunctionNode("classify",
			func(c agent.Context, a Alert, emit func(*session.Event) error) (any, error) {
				ev := session.NewEvent(c, c.InvocationID())
				ev.Routes = []string{classify(a)}
				ev.Output = a
				return nil, emit(ev)
			}, workflow.NodeConfig{})

		edges = workflow.Concat(
			workflow.Chain(workflow.Start, parseNode, classifyNode),
			[]workflow.Edge{
				{From: classifyNode, To: pageNode, Route: workflow.StringRoute(RoutePage)},
				{From: classifyNode, To: ticketNode, Route: workflow.StringRoute(RouteTicket)},
				{From: classifyNode, To: ignoreNode, Route: workflow.StringRoute(RouteIgnore)},
				{From: classifyNode, To: reviewNode, Route: workflow.Default},
			},
		)
	}

	root, err := workflowagent.New(workflowagent.Config{
		Name:        graphName,
		Description: graphDesc,
		Edges:       edges,
		SubAgents:   subAgents,
	})
	if err != nil {
		log.Fatalf("failed to create workflow agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// classifierOutputSchema constrains the LLM classifier's reply to exactly
// the three strings classify (triage.go) can produce — same pattern as Lab
// 02's incidentReportSchema (labs/02-instructions-output/schema.go), an
// object with one Enum-constrained string field rather than a bare string,
// which is what NewAgentNode + OutputSchema together end up validating.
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

// parseClassifierOutput reads the "route" field out of the classifier's
// structured reply. With OutputSchema set, the ADK parses the model's JSON
// text itself and hands AgentNode's output as map[string]any — NOT the raw
// JSON string (llmagent.ProcessLLMAgentOutput, llm_agent_wrapper.go:174-226,
// sets Event.Output to the schema-validated value before AgentNode ever
// sees it). Verified by instrumenting this function while running
// ADK_LAB_ROUTER=llm end-to-end: `in` arrived as
// map[route:page], never as a JSON string. The string branch below is a
// defensive fallback for a model backend or OutputSchema change that goes
// back to raw text.
//
// On any deviation from the schema — a missing "route" key, or (should the
// model ever ignore the Enum constraint) a value outside the three known
// routes — this deliberately returns a string that matches none of the
// three workflow.StringRoute edges below, so workflow.Default (→ review) is
// the one that fires. That is the Default edge's actual job in this mode;
// in the deterministic graph it is unreachable (see renderReview's comment
// in triage.go).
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
