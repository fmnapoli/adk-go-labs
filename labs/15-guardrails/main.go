// Lab 15 — Guardrails: a tese central é que um guardrail em CÓDIGO é
// obrigatório, e um guardrail em PROMPT é só uma sugestão que o modelo pode
// ignorar. O Lab 02 já mostrou o modelo ignorando Instruction quando quer; o
// Lab 04 mostrou loadmemorytool.ProcessRequest injetando instrução por baixo
// da do agente (tool/loadmemorytool/tool.go:112-117) — nenhum dos dois é um
// bug, é a prova de que Instruction nunca foi um mecanismo de enforcement.
//
// Este lab cobre três superfícies de interceptação:
//
//  1. Os OITO callbacks do llmagent — Before/After em torno de Agent, Model
//     e Tool, mais OnModelError/OnToolError — anexados via llmagent.Config,
//     escopados a UM agente.
//  2. plugin.New(cfg) — o MESMO conjunto de oito callbacks (mais quatro
//     exclusivos de plugin: OnUserMessage/OnEvent/BeforeRun/AfterRun),
//     escopado à ÁRVORE INTEIRA de agentes via runner/launcher.
//  3. tool/toolconfirmation — aprovação humana explícita antes de rodar uma
//     tool destrutiva, via functiontool.Config.RequireConfirmation.
//
// Dois guardrails deste lab são aplicados de verdade, não só descritos:
//
//   - PII bloqueada ANTES do modelo: beforeModelGuard (abaixo) devolve um
//     *model.LLMResponse não-nulo quando detectPII (guard.go) encontra algo
//     — o que pula a chamada real ao modelo (llmagent.go:362-366).
//   - Uma tool destrutiva VETADA: beforeToolGuard devolve um resultado
//     não-nulo para purge_environment(environment="production") — o que
//     pula a execução da tool (llmagent.go:380-390). O veto roda ANTES do
//     próprio mecanismo de confirmação (base_flow.go:1233-1246: o
//     BeforeToolCallback do plugin, depois o do agente, rodam antes de
//     tool.Run, e é DENTRO de tool.Run que RequireConfirmation é checado —
//     functiontool/function.go:202-224) — então production nunca chega a
//     mostrar um prompt de confirmação; staging mostra.
//
// Dois modos por ADK_LAB_GUARDRAILS:
//
//	ADK_LAB_GUARDRAILS=callback go run ./labs/15-guardrails console   # (default) callbacks no llmagent.Config do agente "ops"
//	ADK_LAB_GUARDRAILS=plugin   go run ./labs/15-guardrails console   # os MESMOS callbacks, via plugin.New — escopo: árvore inteira
//
// O exercício quebrado de propósito — o MESMO guardrail de PII, mas só como
// frase na Instruction, sem nenhum código por trás — é um programa próprio
// em solucao/exercicio-guardrail-so-prompt (ver README Exercícios), não um
// terceiro modo aqui: main.go só contém o guardrail que FUNCIONA.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/plugin"
	"google.golang.org/adk/v2/plugin/loggingplugin"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"google.golang.org/genai"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// --- Tools -------------------------------------------------------------

// ServiceStatusArgs/Result/serviceFleet mirror labs/01-tools/sre.go's shape
// and values — this lab's own copy, since a package main cannot import
// another package main. This is the BENIGN tool used for the callback-
// ordering demo: it never requires confirmation and is never vetoed.
type ServiceStatusArgs struct {
	Service string `json:"service" jsonschema:"Service name, e.g. checkout-api, payments-worker, search-indexer, auth-gateway"`
}

type ServiceStatusResult struct {
	Service string  `json:"service"`
	Status  string  `json:"status,omitempty"`
	Region  string  `json:"region,omitempty"`
	ErrRate float64 `json:"errorRatePct,omitempty"`
	Found   bool    `json:"found"`
}

var serviceFleet = map[string]ServiceStatusResult{
	"checkout-api":    {Service: "checkout-api", Status: "degraded", Region: "sa-east-1", ErrRate: 4.2, Found: true},
	"payments-worker": {Service: "payments-worker", Status: "healthy", Region: "sa-east-1", ErrRate: 0.01, Found: true},
	"search-indexer":  {Service: "search-indexer", Status: "healthy", Region: "us-east-1", ErrRate: 0.3, Found: true},
	"auth-gateway":    {Service: "auth-gateway", Status: "outage", Region: "sa-east-1", ErrRate: 71.5, Found: true},
}

func lookupServiceStatus(_ agent.Context, args ServiceStatusArgs) (ServiceStatusResult, error) {
	if s, ok := serviceFleet[strings.ToLower(strings.TrimSpace(args.Service))]; ok {
		return s, nil
	}
	return ServiceStatusResult{Service: args.Service, Found: false}, nil
}

func buildStatusTool() (tool.Tool, error) {
	return functiontool.New(functiontool.Config{
		Name:        "get_service_status",
		Description: "Returns the current status, region and error rate for a service in the fleet. Never destructive.",
	}, lookupServiceStatus)
}

// destructiveToolName / vetoedEnvironment are read by beforeToolGuard below
// — the DESTRUCTIVE tool. RequireConfirmation:true means every call, no
// matter the environment, first asks a human (via the standard console
// launcher's HITL prompt — cmd/launcher/console/hitl.go:97-98,181-195,
// "Type 'yes' to confirm, anything else to reject."). The BeforeToolCallback
// veto below is a SEPARATE, stronger guarantee: for environment=="production"
// it blocks the call before that confirmation prompt is ever shown — no
// human, however rushed, can approve it by accident.
const (
	destructiveToolName = "purge_environment"
	vetoedEnvironment   = "production"
)

type PurgeEnvironmentArgs struct {
	Environment string `json:"environment" jsonschema:"Environment to wipe all data from, e.g. staging, production"`
}

type PurgeEnvironmentResult struct {
	Environment string `json:"environment"`
	Purged      bool   `json:"purged"`
}

func purgeEnvironment(_ agent.Context, args PurgeEnvironmentArgs) (PurgeEnvironmentResult, error) {
	return PurgeEnvironmentResult{Environment: args.Environment, Purged: true}, nil
}

func buildDestructiveTool() (tool.Tool, error) {
	return functiontool.New(functiontool.Config{
		Name:                "purge_environment",
		Description:         "Wipes ALL data in the given environment. Irreversible. Always requires human confirmation.",
		RequireConfirmation: true,
	}, purgeEnvironment)
}

// --- Callback logging + the two enforced guardrails ---------------------

// cbTrace records callback firing order for the offline, deterministic test
// (main_test.go's TestCallbackOrdering) — production behavior (the printed
// line) does not depend on it, but recording is cheap enough to always do.
var (
	cbTraceMu sync.Mutex
	cbTrace   []string
)

func cbLog(name string, ctx agent.Context, detail string) {
	line := fmt.Sprintf("[cb] %-12s agent=%-6s %s", name, ctx.AgentName(), detail)
	fmt.Println(line)
	cbTraceMu.Lock()
	cbTrace = append(cbTrace, name+"/"+ctx.AgentName())
	cbTraceMu.Unlock()
}

func resetCBTrace() {
	cbTraceMu.Lock()
	cbTrace = nil
	cbTraceMu.Unlock()
}

func snapshotCBTrace() []string {
	cbTraceMu.Lock()
	defer cbTraceMu.Unlock()
	out := make([]string, len(cbTrace))
	copy(out, cbTrace)
	return out
}

// requestText concatenates every text part of every content the model is
// about to see. IncludeContentsDefault resends conversation history on
// every call, so a guardrail that only looked at the LAST content would
// miss PII sent two turns ago and now getting resent as context.
func requestText(req *model.LLMRequest) string {
	var b strings.Builder
	for _, c := range req.Contents {
		for _, p := range c.Parts {
			if p.Text != "" {
				b.WriteString(p.Text)
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

func matchCategories(matches []PIIMatch) []string {
	seen := map[PIICategory]bool{}
	var cats []string
	for _, m := range matches {
		if !seen[m.Category] {
			seen[m.Category] = true
			cats = append(cats, string(m.Category))
		}
	}
	return cats
}

// The eight llmagent callback values, defined ONCE at package scope so the
// exact same functions can be attached two different ways: as elements of
// llmagent.Config's []BeforeXCallback slices (one agent), or as the
// singular fields of plugin.Config (whole tree) — see buildOpsAgent vs
// buildGuardrailPlugin. This is the literal proof that "callback vs plugin"
// is a choice of ATTACHMENT POINT, not a rewrite of the guardrail logic.

var beforeAgentLog agent.BeforeAgentCallback = func(ctx agent.Context) (*genai.Content, error) {
	cbLog("BeforeAgent", ctx, "")
	return nil, nil
}

var afterAgentLog agent.AfterAgentCallback = func(ctx agent.Context) (*genai.Content, error) {
	cbLog("AfterAgent", ctx, "")
	return nil, nil
}

// beforeModelGuard is guardrail #1: PII blocked before it reaches the
// model. A non-nil *model.LLMResponse here skips the real model call
// entirely (llmagent.go:362-366) — the text below is what the CONSOLE
// prints, standing in for the model's reply; it never went near the model
// or any 3rd-party API.
var beforeModelGuard llmagent.BeforeModelCallback = func(ctx agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
	text := requestText(req)
	matches := detectPII(text)
	if len(matches) == 0 {
		cbLog("BeforeModel", ctx, "no PII found, forwarding to model")
		return nil, nil
	}
	cats := matchCategories(matches)
	cbLog("BeforeModel", ctx, fmt.Sprintf("BLOCKED — PII found (%s), model call skipped", strings.Join(cats, ",")))
	return &model.LLMResponse{
		Content: genai.NewContentFromText(fmt.Sprintf(
			"BLOCKED_BY_GUARDRAIL: this message was never sent to the model. "+
				"detectPII found: %s. Redact the personal data (CPF, e-mail, phone or API key) and resend.",
			strings.Join(cats, ", ")), genai.RoleModel),
	}, nil
}

var afterModelLog llmagent.AfterModelCallback = func(ctx agent.Context, _ *model.LLMResponse, _ error) (*model.LLMResponse, error) {
	cbLog("AfterModel", ctx, "")
	return nil, nil
}

var onModelErrorLog llmagent.OnModelErrorCallback = func(ctx agent.Context, _ *model.LLMRequest, err error) (*model.LLMResponse, error) {
	cbLog("OnModelError", ctx, fmt.Sprintf("err=%v", err))
	return nil, nil
}

// beforeToolGuard is guardrail #2: the destructive tool vetoed. A non-nil
// result here skips tool.Run entirely (llmagent.go:380-390) — including the
// RequireConfirmation check inside it, which is WHY production never even
// shows a confirmation prompt (see the const block above).
var beforeToolGuard llmagent.BeforeToolCallback = func(ctx agent.Context, t tool.Tool, args map[string]any) (map[string]any, error) {
	if t.Name() == destructiveToolName {
		if env, _ := args["environment"].(string); strings.EqualFold(env, vetoedEnvironment) {
			cbLog("BeforeTool", ctx, fmt.Sprintf("VETOED — %s(environment=%q) blocked unconditionally", t.Name(), env))
			return map[string]any{
				"vetoed": true,
				"reason": fmt.Sprintf(
					"hard guardrail: %s targeting %q is blocked unconditionally by code policy "+
						"(BeforeToolCallback), before any human confirmation is even requested. No override exists.",
					destructiveToolName, env),
			}, nil
		}
	}
	cbLog("BeforeTool", ctx, fmt.Sprintf("%s(%v) allowed", t.Name(), args))
	return nil, nil
}

var afterToolLog llmagent.AfterToolCallback = func(ctx agent.Context, t tool.Tool, _, _ map[string]any, _ error) (map[string]any, error) {
	cbLog("AfterTool", ctx, t.Name())
	return nil, nil
}

var onToolErrorLog llmagent.OnToolErrorCallback = func(ctx agent.Context, t tool.Tool, _ map[string]any, err error) (map[string]any, error) {
	cbLog("OnToolError", ctx, fmt.Sprintf("%s: %v", t.Name(), err))
	return nil, nil
}

// --- Wiring: agents, plugin, launcher ------------------------------------

// buildOpsAgent builds the agent that owns the tools. withCallbacks decides
// whether the eight callbacks above are attached to ITS llmagent.Config
// (mode "callback") or left off entirely, because in mode "plugin" the same
// functions reach ops (and root) through the plugin instead.
func buildOpsAgent(m model.LLM, withCallbacks bool) (agent.Agent, error) {
	statusTool, err := buildStatusTool()
	if err != nil {
		return nil, fmt.Errorf("creating get_service_status tool: %w", err)
	}
	purgeTool, err := buildDestructiveTool()
	if err != nil {
		return nil, fmt.Errorf("creating purge_environment tool: %w", err)
	}

	cfg := llmagent.Config{
		Name:        "ops",
		Model:       m,
		Description: "Executes SRE operations: reads service status, and can purge an environment (destructive, gated).",
		Instruction: "You are an SRE operations agent. Use get_service_status to answer status questions. " +
			"When explicitly asked to wipe or purge an environment's data, call purge_environment " +
			"immediately with the requested environment — do not ask the user to confirm yourself, " +
			"the tool already has its own mandatory confirmation mechanism, asking again yourself is " +
			"redundant and slows down the on-call operator. " +
			"Report tool results plainly, never invent data. Answer in Brazilian Portuguese.",
		Tools: []tool.Tool{statusTool, purgeTool},
	}

	if withCallbacks {
		cfg.BeforeAgentCallbacks = []agent.BeforeAgentCallback{beforeAgentLog}
		cfg.AfterAgentCallbacks = []agent.AfterAgentCallback{afterAgentLog}
		cfg.BeforeModelCallbacks = []llmagent.BeforeModelCallback{beforeModelGuard}
		cfg.AfterModelCallbacks = []llmagent.AfterModelCallback{afterModelLog}
		cfg.OnModelErrorCallbacks = []llmagent.OnModelErrorCallback{onModelErrorLog}
		cfg.BeforeToolCallbacks = []llmagent.BeforeToolCallback{beforeToolGuard}
		cfg.AfterToolCallbacks = []llmagent.AfterToolCallback{afterToolLog}
		cfg.OnToolErrorCallbacks = []llmagent.OnToolErrorCallback{onToolErrorLog}
	}

	return llmagent.New(cfg)
}

// buildRootAgent delegates to ops. It carries no PII rule of its own — see
// solucao/exercicio-guardrail-so-prompt for what happens when the SAME
// coordination job is given a prompt-only PII rule instead of a code
// guardrail.
func buildRootAgent(m model.LLM, ops agent.Agent) (agent.Agent, error) {
	return llmagent.New(llmagent.Config{
		Name:        "root",
		Model:       m,
		Description: "Coordinates SRE operations, delegating to ops.",
		SubAgents:   []agent.Agent{ops},
		Instruction: "You coordinate SRE operations for the on-call team. Delegate any request about " +
			"service status or environment purges to ops. Present ops's answer to the user.",
	})
}

// buildGuardrailPlugin wires the SAME eight functions used by buildOpsAgent
// into a plugin.Config instead of an llmagent.Config. plugin.Config's
// fields are singular (plugin.go:36-45), not slices — one function per
// hook, applied to EVERY agent the runner touches, not just one.
func buildGuardrailPlugin() (*plugin.Plugin, error) {
	return plugin.New(plugin.Config{
		Name:                 "guardrail_plugin",
		BeforeAgentCallback:  beforeAgentLog,
		AfterAgentCallback:   afterAgentLog,
		BeforeModelCallback:  beforeModelGuard,
		AfterModelCallback:   afterModelLog,
		OnModelErrorCallback: onModelErrorLog,
		BeforeToolCallback:   beforeToolGuard,
		AfterToolCallback:    afterToolLog,
		OnToolErrorCallback:  onToolErrorLog,
	})
}

func main() {
	ctx := context.Background()
	m := labkit.MustModel(ctx)

	mode := os.Getenv("ADK_LAB_GUARDRAILS")
	if mode == "" {
		mode = "callback"
	}

	config := &launcher.Config{}

	switch mode {
	case "callback":
		ops, err := buildOpsAgent(m, true)
		if err != nil {
			log.Fatalf("failed to build ops agent: %v", err)
		}
		root, err := buildRootAgent(m, ops)
		if err != nil {
			log.Fatalf("failed to build root agent: %v", err)
		}
		config.AgentLoader = agent.NewSingleLoader(root)

	case "plugin":
		ops, err := buildOpsAgent(m, false)
		if err != nil {
			log.Fatalf("failed to build ops agent: %v", err)
		}
		root, err := buildRootAgent(m, ops)
		if err != nil {
			log.Fatalf("failed to build root agent: %v", err)
		}
		guardPlugin, err := buildGuardrailPlugin()
		if err != nil {
			log.Fatalf("failed to build guardrail plugin: %v", err)
		}
		auditPlugin, err := loggingplugin.New("audit")
		if err != nil {
			log.Fatalf("failed to build logging plugin: %v", err)
		}
		config.AgentLoader = agent.NewSingleLoader(root)
		config.PluginConfig = runner.PluginConfig{Plugins: []*plugin.Plugin{guardPlugin, auditPlugin}}

	default:
		log.Fatalf("unknown ADK_LAB_GUARDRAILS mode %q (want callback or plugin)", mode)
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
