// Exercício 2 do Lab 08 — de propósito quebrado.
//
// A pergunta do exercício: remova a aresta workflow.Default e mande uma
// entrada que não casa nenhuma rota concreta. O que acontece com a
// execução? Ela erra, trava, ou termina em silêncio?
//
// No main.go do lab (../../main.go), classify (../../triage.go) é total
// sobre exatamente {"page", "ticket", "ignore"} e as três rotas estão
// ligadas a um nó — então workflow.Default nunca dispara ali, mesmo
// removido não mudaria nada observável. Para reproduzir de verdade "uma
// entrada que não casa nenhuma rota", este arquivo remove DUAS coisas: a
// aresta Default E a aresta StringRoute("ignore") → ignoreNode. Um alerta
// que classify manda para "ignore" (ex.: baixa taxa de erro) agora não bate
// em nenhuma aresta de saída do nó "classify".
//
// A resposta, confirmada rodando este arquivo com prints de depuração dentro
// de cada nó (removidos da versão final; ver solucao/README.md para a
// transcrição completa): a execução NÃO erra e NÃO trava — o processo
// termina normalmente, no mesmo tempo de sempre. "classify" roda (o print de
// depuração confirmou: ele calcula a rota, "ignore", sem problema nenhum) e
// emite seu evento de rota; é só que NENHUM nó sucessor é agendado depois
// dele — nem "page", nem "ticket" (seus prints nunca aparecem). O motor não
// levanta AGENT_ERROR nenhum. workflow/scheduler.go:906-909 documenta
// exatamente esse comportamento:
//
//	If every outgoing edge has a concrete Route and none matched, and no
//	Default is present, the workflow silently dead-ends at this node. The
//	absence of a matching route is treated as a deliberate decision not to
//	continue, not an error.
//
// O que o console EXIBE não é silêncio total, porque "classify" grava o
// Alert inteiro em Event.Output antes de emitir (ev.Output = a, acima) —
// e como nenhum evento depois dele carrega um Output mais novo, esse é o
// último "finalOutput" que o console tem quando o turno acaba, e ele o
// imprime como JSON compacto (cmd/launcher/console/console.go:267-268,
// renderOutput). Rodando com "search-indexer noise 0.3" (que classify
// mandaria para "ignore"), a linha "Agent ->" real é:
//
//	Agent -> {"Service":"search-indexer","Message":"noise","ErrorRatePct":0.3}
//
// Ou seja: nenhum erro, nenhum travamento, e a "prova" de que nenhum nó
// terminal rodou é justamente esse Alert cru aparecendo sem o prefixo
// PAGE:/TICKET:/IGNORED: dos nós terminais — se "classify" não gravasse
// Output nenhum no seu próprio evento, a tela ficaria mesmo em branco.
//
//	go run ./labs/08-routing/solucao/exercicio-2-sem-default console
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// Cópia mínima e independente de ../../triage.go — cada solução deste lab
// roda standalone, duplicação é intencional (ver solucao/README.md).
type Alert struct {
	Service      string
	Message      string
	ErrorRatePct float64
}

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

func renderPage(a Alert) string {
	return fmt.Sprintf("PAGE: %s escalated to on-call (%.1f%% error rate)", a.Service, a.ErrorRatePct)
}

func renderTicket(a Alert) string {
	return fmt.Sprintf("TICKET: %s queued for human triage (%.1f%% error rate)", a.Service, a.ErrorRatePct)
}

func main() {
	ctx := context.Background()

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

	// QUEBRADO DE PROPÓSITO: nem "ignore" está ligado a um nó, nem existe
	// aresta workflow.Default. Um alerta que classify manda para "ignore"
	// — ex. "search-indexer noise 0.3" — não casa NENHUMA aresta de saída
	// de classifyNode.
	edges := workflow.Concat(
		workflow.Chain(workflow.Start, parseNode, classifyNode),
		[]workflow.Edge{
			{From: classifyNode, To: pageNode, Route: workflow.StringRoute(RoutePage)},
			{From: classifyNode, To: ticketNode, Route: workflow.StringRoute(RouteTicket)},
			// Sem StringRoute(RouteIgnore) → ignoreNode.
			// Sem {From: classifyNode, To: ..., Route: workflow.Default}.
		},
	)

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "alert_triage_no_default",
		Description: "Exercício 2: sem aresta 'ignore' e sem Default — um alerta de baixa taxa de erro não casa nenhuma rota.",
		Edges:       edges,
	})
	if err != nil {
		log.Fatalf("workflowagent.New (construção) falhou: %v", err)
	}
	log.Printf("workflowagent.New (construção) NÃO falhou — grafo %q construído normalmente "+
		"apesar de \"classify\" não ter aresta nenhuma para RouteIgnore nem um Default.", root.Name())

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
