// Lab 10 — Dynamic nodes (Módulo 4): orquestração cuja topologia só existe
// em runtime.
//
// Os Labs 07-09 sempre montaram o grafo com []workflow.Edge antes de rodar:
// arestas fixas, escritas em Go, resolvidas em tempo de compilação — mesmo
// o fan-out do Lab 09 tinha um número FIXO de investigadores (três, sempre
// três). Este lab cobre o caso que essa forma não consegue expressar: um
// playbook de resposta a incidente cujo número de passos SÓ existe depois
// de olhar Incident.ErrorRatePct (planSteps, plan.go) — healthy roda 1
// passo, degraded roda 2, outage roda 4, incluindo o MESMO nó "check"
// chamado duas vezes (antes e depois do restart).
//
// workflow.NewDynamicNode (dynamic_node.go:48) resolve isso devolvendo um
// Node cujo corpo é uma função Go comum (DynamicFn) que decide, com um
// `for` normal sobre planSteps(...), quais filhos chamar — cada chamada é
// um workflow.RunNode[OUT](ctx, child, input, opts...) explícito. "De fora"
// (workflowagent.Config.Edges, o console, o runner) este grafo tem um nó
// só: Start → responder. A ramificação real está toda dentro do corpo do
// responder, em Go puro — é exatamente essa falta de visibilidade externa
// que a seção Teoria do README discute como o custo de um dynamic node.
//
//	echo "auth-gateway 71.5" | go run ./labs/10-dynamic-nodes console
//	echo "checkout-api 4.2" | go run ./labs/10-dynamic-nodes console
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// newStepNodes builds the three FunctionNode children a plan's Steps
// dispatch to via RunNode. Each is generic in [Incident, StepResult]
// (function_node.go:61) so RunNode[StepResult]'s type inference works
// without a cast at the call site (run_node.go:126, "RunNode é genérico no
// tipo de saída — a inferência importa", per the brief).
//
// Every child stamps its own ctx.Branch()/ctx.IsolationScope() into the
// StepResult it returns — the child reporting what it observed about
// itself, rather than the caller asserting it from outside, is what makes
// WithUseSubBranch/WithIsolationScope's effect checkable in
// plan_test.go's graph-level test instead of merely documented.
func newStepNodes() (check, restart, notify *workflow.FunctionNode) {
	check = workflow.NewFunctionNode("check", func(ctx agent.Context, in Incident) (StepResult, error) {
		return StepResult{
			Kind:    StepCheck,
			Service: in.Service,
			Summary: checkStep(in.Service, in.ErrorRatePct),
			Branch:  ctx.Branch(),
			Scope:   ctx.IsolationScope(),
		}, nil
	}, workflow.NodeConfig{})

	restart = workflow.NewFunctionNode("restart", func(ctx agent.Context, in Incident) (StepResult, error) {
		return StepResult{
			Kind:    StepRestart,
			Service: in.Service,
			Summary: restartStep(in.Service),
			Branch:  ctx.Branch(),
			Scope:   ctx.IsolationScope(),
		}, nil
	}, workflow.NodeConfig{})

	notify = workflow.NewFunctionNode("notify", func(ctx agent.Context, in Incident) (StepResult, error) {
		return StepResult{
			Kind:    StepNotify,
			Service: in.Service,
			Summary: notifyStep(in.Service, in.ErrorRatePct),
			Branch:  ctx.Branch(),
			Scope:   ctx.IsolationScope(),
		}, nil
	}, workflow.NodeConfig{})

	return check, restart, notify
}

// buildResponder assembles the one-node graph Start → responder and wraps
// it in a workflowagent.Agent — the same buildXxx(...) (agent.Agent, error)
// shape Lab 09's buildFanOutFanIn uses, so plan_test.go's graph-level test
// can build the exact graph main() runs.
func buildResponder() (agent.Agent, error) {
	checkNode, restartNode, notifyNode := newStepNodes()

	// responder is the dynamic node: its DynamicFn is a plain Go closure
	// that loops over planSteps(incident) and calls RunNode once per Step,
	// choosing the child AND the RunNode options by Step.Kind. This loop is
	// the "topology" — nothing about it is declared in workflow.Edge; the
	// graph below only knows about one node, "responder".
	responder := workflow.NewDynamicNode[Incident, string]("responder",
		func(ctx agent.Context, incident Incident, _ func(*session.Event) error) (string, error) {
			steps := planSteps(incident)
			results := make([]StepResult, 0, len(steps))
			for _, step := range steps {
				var (
					res StepResult
					err error
				)
				switch step.Kind {
				case StepCheck:
					// check runs at most twice per plan ("pre"/"post") — the
					// case WithRunID exists for: without it, the SECOND call
					// would collide with the auto-counter's "@1" the first
					// call already claimed instead of getting its own "@2".
					// (Here it wouldn't actually collide within one plan —
					// see the README Teoria for why, and Exercício 3 /
					// solucao/exercicio-3-quebrado for where it genuinely
					// does.)
					res, err = workflow.RunNode[StepResult](ctx, checkNode, incident,
						workflow.WithRunID(step.RunTag))
				case StepRestart:
					// restart is the sensitive action in this playbook — it
					// gets its own WithIsolationScope, tagged by service, so
					// an LlmAgent standing in for this node later (Lab 11+)
					// would never see another service's restart reasoning in
					// its prompt history, regardless of branch layout.
					res, err = workflow.RunNode[StepResult](ctx, restartNode, incident,
						workflow.WithRunID(step.RunTag),
						workflow.WithIsolationScope(incident.Service))
				case StepNotify:
					// notify gets WithUseSubBranch(): it is the one step
					// whose own reasoning (if it were an LlmAgent) should
					// never leak back into the parent playbook's history —
					// a fresh sub-branch, not just inheriting the parent's.
					res, err = workflow.RunNode[StepResult](ctx, notifyNode, incident,
						workflow.WithRunID(step.RunTag),
						workflow.WithUseSubBranch())
				default:
					return "", fmt.Errorf("responder: unknown step kind %q", step.Kind)
				}
				if err != nil {
					return "", fmt.Errorf("responder: step %s@%s: %w", step.Kind, step.RunTag, err)
				}
				results = append(results, res)
			}
			return renderReport(incident, results), nil
		},
		workflow.NodeConfig{},
	)

	dispatchNode := workflow.NewFunctionNode("parse_incident", func(_ agent.Context, raw string) (Incident, error) {
		return parseIncident(raw)
	}, workflow.NodeConfig{})

	wa, err := workflowagent.New(workflowagent.Config{
		Name:        "incident_responder",
		Description: "Builds and runs an incident-response playbook whose step count and kinds depend on the incident's error rate.",
		Edges:       workflow.Chain(workflow.Start, dispatchNode, responder),
	})
	if err != nil {
		return nil, fmt.Errorf("workflowagent.New: %w", err)
	}
	return wa, nil
}

func main() {
	ctx := context.Background()

	root, err := buildResponder()
	if err != nil {
		log.Fatalf("failed to build incident responder: %v", err)
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, &launcher.Config{
		AgentLoader: agent.NewSingleLoader(root),
	}, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
