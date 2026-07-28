// Lab 14 — Resiliência e reflexão (abre o Módulo 6): a camada que separa um
// protótipo de um sistema. Retry de nó (retry.go's CalculateDelay/ShouldRetry,
// consumidos por scheduler.go's handleCompletion) e Timeout por nó
// (NodeConfig.Timeout — config.go:84) já são a resposta certa quando quem
// falha é UMA FUNÇÃO: mesma entrada, tentada de novo depois de uma espera,
// dentro de um orçamento. Mas retry de nó é MECÂNICO — o scheduler reagenda
// a mesma ativação com o mesmo input, sem o menor conhecimento do que deu
// errado. Quando quem falha é uma TOOL CALL dentro de um llmagent, existe
// outra ferramenta: plugin/retryandreflect devolve ao MODELO uma mensagem
// descrevendo o erro e pedindo para ele mudar de abordagem — reflexão
// GUIADA, porque é o modelo, não o scheduler, quem decide a próxima
// tentativa.
//
// Quatro modos por ADK_LAB_RETRY, todos offline (grafo puro, sem LLM):
//
//	ADK_LAB_RETRY=none    go run ./labs/14-resiliencia-reflexao console   # sem RetryConfig: 1 tentativa, falha
//	ADK_LAB_RETRY=default go run ./labs/14-resiliencia-reflexao console   # DefaultRetryConfig()+classifyErr: converge
//	ADK_LAB_RETRY=tuned   go run ./labs/14-resiliencia-reflexao console   # delays curtos, mesmo resultado, bem mais rápido
//	ADK_LAB_RETRY=timeout go run ./labs/14-resiliencia-reflexao console   # Timeout menor que o trabalho simulado: estoura
//
// E um quinto modo, ADK_LAB_RETRY=reflect, que troca o grafo por um
// llmagent de verdade com plugin/retryandreflect — esse precisa de modelo
// (ver README Passo a passo e Troubleshooting).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/plugin"
	"google.golang.org/adk/v2/plugin/retryandreflect"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/adk/v2/workflow"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// buildFlakyNode wraps fail as the body of the middle node of the graph. fail
// receives a 1-indexed attempt counter (private to this node, reset every
// time buildFlakyNode is called — i.e. once per built graph, matching one
// activation series per run) and decides success/failure exactly like
// flakyCall does; tests substitute their own fail closures to control the
// failure count independently of flakyFailCount.
//
// workDuration, when > 0, simulates the latency of a real dependency call
// BEFORE fail runs — long enough on purpose, in the "timeout" mode, to blow
// past NodeConfig.Timeout. The select on ctx.Done() is what makes that
// timeout observable: without it, a plain time.Sleep would ignore the
// per-node context entirely and the node would "succeed" long after the
// scheduler already gave up on it.
func buildFlakyNode(fail func(attempt int) error, workDuration time.Duration, cfg workflow.NodeConfig) *workflow.FunctionNode {
	var attempts int32
	return workflow.NewFunctionNode("flaky-call", func(ctx agent.Context, service string) (string, error) {
		n := int(atomic.AddInt32(&attempts, 1))
		if workDuration > 0 {
			select {
			case <-time.After(workDuration):
			case <-ctx.Done():
				return "", fmt.Errorf("flaky-call: attempt %d: dependency did not respond before the node timeout: %w", n, ctx.Err())
			}
		}
		if err := fail(n); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s (lease acquired on attempt %d)", service, n), nil
	}, cfg)
}

// buildResilientGraph assembles the three-node chain — prepare → flaky-call
// → finalize — with the middle node's NodeConfig chosen by mode. Only
// flaky-call ever carries RetryConfig/Timeout; prepare and finalize are
// plain, unretried nodes, so the graph pinpoints where resilience is
// configured instead of spreading it everywhere.
func buildResilientGraph(mode string) (agent.Agent, error) {
	prepareNode := workflow.NewFunctionNode("prepare", func(_ agent.Context, raw string) (string, error) {
		service := strings.TrimSpace(raw)
		if service == "" {
			return "", fmt.Errorf("prepare: empty service name: %w", ErrPermanent)
		}
		return service, nil
	}, workflow.NodeConfig{})

	var flakyCfg workflow.NodeConfig
	workDuration := time.Duration(0)

	switch mode {
	case "none":
		// Zero value: no RetryConfig at all. handleCompletion's own guard
		// (scheduler.go:800, "if cfg.RetryConfig != nil") is what decides
		// here — the exported workflow.ShouldRetry (retry.go:59-62, which
		// separately returns false for a nil cfg too) never even gets
		// called. First failure is final either way.
		flakyCfg = workflow.NodeConfig{}

	case "default":
		// DefaultRetryConfig()'s OWN ShouldRetry (defaultShouldRetry,
		// config.go:32-34) retries EVERY error except ErrInputValidation —
		// it would happily retry ErrPermanent. Overriding ShouldRetry with
		// this lab's classifyErr is what makes "default" mean "the ADK's
		// timing defaults, this lab's error taxonomy" rather than "retry
		// blindly". This is the pattern config.go's own doc comment on
		// DefaultRetryConfig recommends: build the default, then override.
		rc := workflow.DefaultRetryConfig()
		rc.ShouldRetry = classifyErr
		flakyCfg = workflow.NodeConfig{RetryConfig: rc}

	case "tuned":
		// Same ShouldRetry, much shorter timing — appropriate for a
		// dependency that recovers in milliseconds, not the conservative
		// 1s/60s DefaultRetryConfig ships with (sized for a rate-limited
		// external API, not an in-process lease call). See README Teoria
		// for the "tuned for what" question this mode exists to raise.
		rc := workflow.DefaultRetryConfig()
		rc.ShouldRetry = classifyErr
		rc.InitialDelay = 20 * time.Millisecond
		rc.MaxDelay = 200 * time.Millisecond
		rc.BackoffFactor = 2.0
		rc.Jitter = 0.2
		rc.MaxAttempts = 4
		flakyCfg = workflow.NodeConfig{RetryConfig: rc}

	case "timeout":
		// No RetryConfig on purpose: classifyErr treats context.DeadlineExceeded
		// as not retryable (flaky_test.go's TestClassifyErr) — retrying under
		// the SAME too-short timeout against a dependency that is always this
		// slow can never succeed, so even wiring a RetryConfig here would
		// exhaust its attempts for nothing. workDuration (400ms) deliberately
		// outlasts Timeout (80ms) by 5x so the deadline firing first is not a
		// race against scheduler jitter on a loaded machine.
		flakyCfg = workflow.NodeConfig{Timeout: 80 * time.Millisecond}
		workDuration = 400 * time.Millisecond

	default:
		return nil, fmt.Errorf("unknown ADK_LAB_RETRY mode %q (want none, default, tuned, timeout or reflect)", mode)
	}

	flakyNode := buildFlakyNode(flakyCall, workDuration, flakyCfg)

	// finalize is terminal and built with NewEmittingFunctionNode, not the
	// plain NewFunctionNode — Lab 13 lost time to exactly this: a terminal
	// node built with the plain constructor only fills Event.Output, and the
	// console only falls back to Output when NO event of the turn carried
	// Event.Content. NewEmittingFunctionNode promotes a string return into
	// Event.Content even without ever calling emit, so finalize's message is
	// never silently invisible.
	finalizeNode := workflow.NewEmittingFunctionNode("finalize", func(_ agent.Context, in string, _ func(*session.Event) error) (string, error) {
		return fmt.Sprintf("finalize: %s — cleared to proceed", in), nil
	}, workflow.NodeConfig{})

	edges := workflow.Chain(workflow.Start, prepareNode, flakyNode, finalizeNode)
	return workflowagent.New(workflowagent.Config{
		Name: "resilient_restart_" + mode,
		Description: "Three-node chain (prepare → flaky-call → finalize) demonstrating per-node " +
			"RetryConfig and Timeout. No LLM involved.",
		Edges: edges,
	})
}

// --- The "reflect" mode: a real llmagent, a tool that fails until called
// correctly, and plugin/retryandreflect turning that failure into guidance
// the model reads before its next attempt. ---

// restartFleet mirrors labs/01-tools/sre.go's serviceFleet in shape and
// values (same four services, same regions) — this lab's own copy, since a
// `package main` cannot be imported by another `package main`.
var restartFleet = map[string]struct{ Region string }{
	"checkout-api":    {Region: "sa-east-1"},
	"payments-worker": {Region: "sa-east-1"},
	"search-indexer":  {Region: "us-east-1"},
	"auth-gateway":    {Region: "sa-east-1"},
}

// changeTicketPattern is the format restartService demands and never
// documents up front (see RestartServiceArgs) — "INC-" followed by exactly
// six digits.
var changeTicketPattern = regexp.MustCompile(`^INC-\d{6}$`)

// RestartServiceArgs are the restart_service tool's parameters.
// ChangeTicket's jsonschema description deliberately says WHAT it is but
// not the exact format restartService validates — the format only shows up
// in the tool's error text on a rejected call, which is the point: a model
// that has never seen the pattern cannot supply it correctly on the first
// try, so the first call is expected to fail regardless of which service is
// asked for. See README Passo a passo for the real transcript this produces
// against a live model.
type RestartServiceArgs struct {
	Service      string `json:"service" jsonschema:"Service name to restart, e.g. checkout-api"`
	ChangeTicket string `json:"changeTicket" jsonschema:"Change ticket reference authorizing this restart"`
}

// RestartServiceResult is what the tool returns to the model on success.
type RestartServiceResult struct {
	Service   string `json:"service"`
	Region    string `json:"region"`
	Restarted bool   `json:"restarted"`
}

// restartService fails two different ways, deliberately: an unknown service
// is ErrPermanent (no change ticket would ever fix it — the request itself
// is wrong, see README Teoria for why retryandreflect retries this anyway,
// unlike workflow.RetryConfig's ShouldRetry); a known service with a
// missing or malformed ChangeTicket is a distinct, recoverable failure whose
// OWN error text — not the plugin's canned checklist — tells the model
// exactly what format to supply.
func restartService(_ agent.Context, args RestartServiceArgs) (RestartServiceResult, error) {
	svc, ok := restartFleet[strings.ToLower(strings.TrimSpace(args.Service))]
	if !ok {
		return RestartServiceResult{}, fmt.Errorf("restart_service: unknown service %q: %w", args.Service, ErrPermanent)
	}
	if !changeTicketPattern.MatchString(strings.TrimSpace(args.ChangeTicket)) {
		return RestartServiceResult{}, fmt.Errorf(
			"restart_service: missing or invalid changeTicket %q for %q — the on-call runbook "+
				"requires a change ticket in the exact form INC-###### (the literal prefix \"INC-\" "+
				"followed by exactly 6 digits) before any production restart", args.ChangeTicket, args.Service)
	}
	return RestartServiceResult{Service: args.Service, Region: svc.Region, Restarted: true}, nil
}

// buildReflectionAgent wires restart_service into an llmagent and returns
// both the agent and the retryandreflect plugin instance separately — the
// plugin does not attach to the agent itself, it reaches the runner via
// launcher.Config.PluginConfig (see main below), a structurally different
// path than NodeConfig.RetryConfig ever takes.
func buildReflectionAgent(ctx context.Context) (agent.Agent, *plugin.Plugin, error) {
	model := labkit.MustModel(ctx)

	restartTool, err := functiontool.New(functiontool.Config{
		Name: "restart_service",
		Description: "Restarts a service in the fleet. This is a destructive action: it drops " +
			"in-flight requests.",
	}, restartService)
	if err != nil {
		return nil, nil, fmt.Errorf("creating restart_service tool: %w", err)
	}

	a, err := llmagent.New(llmagent.Config{
		Name:        "restart_operator",
		Model:       model,
		Description: "Restarts services in the fleet on operator request.",
		Instruction: "You are an SRE operator agent. When asked to restart a service, call " +
			"restart_service. If the call fails, read the error message and any reflection " +
			"guidance carefully before trying again — do not repeat the exact same call blindly. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{restartTool},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("creating restart_operator agent: %w", err)
	}

	// WithMaxRetries(2): two reflection rounds before the plugin gives up
	// and tells the model to stop calling this tool (exceeded.md) — plenty
	// for the confirm=true correction this mode is built around.
	reflectPlugin, err := retryandreflect.New(retryandreflect.WithMaxRetries(2))
	if err != nil {
		return nil, nil, fmt.Errorf("creating retryandreflect plugin: %w", err)
	}

	return a, reflectPlugin, nil
}

// newTraceStderrPlugin is a second, teaching-only plugin: its OnEventCallback
// fires for every event the runner yields (runner.go's RunOnEventCallback,
// called from both the buffered and streaming Run paths), including the
// FunctionCall/FunctionResponse events the plain "console" launcher never
// prints — console.go only surfaces LLMResponse.Content's TEXT parts, so a
// tool call and its (possibly plugin-rewritten) response are otherwise
// invisible. Printing them to stderr, next to retryandreflect's own plugin
// in the SAME PluginConfig.Plugins slice, is what makes "what reflection
// changed between attempts" observable in Passo a passo's transcript instead
// of asserted from the plugin's source alone.
func newTraceStderrPlugin() (*plugin.Plugin, error) {
	return plugin.New(plugin.Config{
		Name: "TraceStderrPlugin",
		OnEventCallback: func(_ agent.InvocationContext, event *session.Event) (*session.Event, error) {
			if event.Content == nil {
				return nil, nil
			}
			for _, p := range event.Content.Parts {
				switch {
				case p.FunctionCall != nil:
					args, _ := json.Marshal(p.FunctionCall.Args)
					fmt.Fprintf(os.Stderr, "  [tool call]     %s(%s)\n", p.FunctionCall.Name, args)
				case p.FunctionResponse != nil:
					resp, _ := json.Marshal(p.FunctionResponse.Response)
					fmt.Fprintf(os.Stderr, "  [tool response] %s -> %s\n", p.FunctionResponse.Name, resp)
				}
			}
			return nil, nil // nil, nil: observe only, never rewrite the event
		},
	})
}

func main() {
	ctx := context.Background()

	mode := os.Getenv("ADK_LAB_RETRY")
	if mode == "" {
		mode = "default"
	}

	config := &launcher.Config{}

	if mode == "reflect" {
		root, reflectPlugin, err := buildReflectionAgent(ctx)
		if err != nil {
			log.Fatalf("failed to build reflection agent: %v", err)
		}
		tracePlugin, err := newTraceStderrPlugin()
		if err != nil {
			log.Fatalf("failed to build trace plugin: %v", err)
		}
		config.AgentLoader = agent.NewSingleLoader(root)
		config.PluginConfig = runner.PluginConfig{Plugins: []*plugin.Plugin{reflectPlugin, tracePlugin}}
	} else {
		root, err := buildResilientGraph(mode)
		if err != nil {
			log.Fatalf("failed to build resilient graph: %v", err)
		}
		config.AgentLoader = agent.NewSingleLoader(root)
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
