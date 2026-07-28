package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Alert é a mesma forma de dado do Lab 07 (labs/07-graph-basico/nodes.go:13).
// Este lab é um `package main` separado — Go não permite importar entre
// diretórios `main` do mesmo módulo — então o tipo e parseAlert são
// restaurados aqui. A duplicação é intencional (ver
// labs/07-graph-basico/solucao/README.md e o CLAUDE.md do módulo).
type Alert struct {
	Service      string
	Message      string
	ErrorRatePct float64
}

// parseAlert aceita o mesmo formato do Lab 07: "service message errorRatePct"
// (três campos separados por espaço, ex.: "checkout-api latency 4.2").
func parseAlert(raw string) (Alert, error) {
	fields := strings.Fields(raw)
	if len(fields) != 3 {
		return Alert{}, fmt.Errorf(
			"expected format \"service message errorRatePct\" (3 fields), got %d field(s) in %q",
			len(fields), raw)
	}

	rate, err := strconv.ParseFloat(fields[2], 64)
	if err != nil {
		return Alert{}, fmt.Errorf("errorRatePct %q is not numeric: %w", fields[2], err)
	}
	if rate < 0 || rate > 100 {
		return Alert{}, fmt.Errorf("errorRatePct must be in [0,100], got %v", rate)
	}

	return Alert{Service: fields[0], Message: fields[1], ErrorRatePct: rate}, nil
}

// As três rotas que classify devolve — os únicos três valores que os
// workflow.StringRoute deste lab comparam contra Event.Routes. São strings
// (não uma enumeração Go com tipo próprio) porque é exatamente esse tipo
// que StringRoute.Matches espera comparar (workflow/workflow.go:76-80).
const (
	RoutePage   = "page"
	RouteTicket = "ticket"
	RouteIgnore = "ignore"
)

// Limiares de taxa de erro, em pontos percentuais — os mesmos dois números
// que o Lab 07 usa para "warning" e "page" (labs/07-graph-basico/nodes.go:31-33).
// Este lab não precisa do terceiro limiar do Lab 07 (thresholdCritical): ali
// a saída é uma de quatro severidades; aqui o destino é um de três — page,
// ticket ou ignore — então "critical" e "warning" caem juntos em "ticket".
const (
	thresholdTicket = 1.0
	thresholdPage   = 20.0
)

// knownServices restates the four names from labs/01-tools/sre.go's
// serviceFleet — the fixture this lab's tests and README examples reuse.
// classify treats anything else as an unknown service.
var knownServices = map[string]struct{}{
	"checkout-api":    {},
	"payments-worker": {},
	"search-indexer":  {},
	"auth-gateway":    {},
}

// classify is pure: no agent.Context, no I/O. It is the function the graph
// classifier node calls before turning the result into Event.Routes — the
// dispatch itself never happens in here, only the decision.
//
// An unknown service (not in knownServices) always falls back to
// RouteTicket, regardless of ErrorRatePct: without a baseline for that
// service, the graph has no basis to page anyone or to silently ignore the
// alert, so a human decides. That check runs before the threshold switch on
// purpose — see TestClassify's "fallback" cases, which use a rate that
// would otherwise classify as page.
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

// renderPage/renderTicket/renderIgnore/renderReview are the terminal nodes'
// bodies, pure and independently testable. Each produces a distinguishable
// prefix (PAGE:/TICKET:/IGNORED:/REVIEW:) — the graph-level test in
// triage_test.go asserts on that prefix to prove each class reaches the
// right node, not just that classify returns the right string.
func renderPage(a Alert) string {
	return fmt.Sprintf("PAGE: %s escalated to on-call (%.1f%% error rate)", a.Service, a.ErrorRatePct)
}

func renderTicket(a Alert) string {
	return fmt.Sprintf("TICKET: %s queued for human triage (%.1f%% error rate)", a.Service, a.ErrorRatePct)
}

func renderIgnore(a Alert) string {
	return fmt.Sprintf("IGNORED: %s treated as noise (%.1f%% error rate)", a.Service, a.ErrorRatePct)
}

// renderReview is what the workflow.Default edge points to. classify never
// produces a value outside {RoutePage, RouteTicket, RouteIgnore}, so in the
// deterministic graph this node is unreachable — Default is wired anyway as
// a safety net (see README Teoria and Exercício 2). In ADK_LAB_ROUTER=llm
// mode it IS reachable: if the model's reply deviates from OutputSchema,
// parseClassifierOutput (main.go) returns a route that matches nothing else.
func renderReview(a Alert) string {
	return fmt.Sprintf("REVIEW: %s reached the Default fallback route (no concrete route matched)", a.Service)
}
