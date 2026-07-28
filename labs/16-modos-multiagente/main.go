// Lab 16 — Modos de agente e multi-agente.
//
// `llmagent.Mode` (agent/llmagent/llmagent.go:336-360) tem três valores e o
// zero-value (ModeUnset). Cada um muda o que entra no LLMRequest e como um
// sub-agente é alcançado pelo pai — não é só documentação, é comportamento
// verificável lendo internal/llminternal/ e internal/workflowinternal/:
//
//	Mode            no request (além do padrão)              alcançável por transfer_to_agent?
//	ModeChat        identity instruction + histórico          SIM (é o default)
//	  (= ModeUnset) completo + tool transfer_to_agent
//	ModeTask        MESMA identity + histórico do Chat;       NÃO — vira tool no PAI
//	                OutputSchema NUNCA vira ResponseSchema     (workflowinternal.NewTaskAgentTool,
//	                nem set_model_response — vai pelos args     instalado por installTaskTools)
//	                do finish_task, auto-instalado NELE
//	ModeSingleTurn  SEM identity instruction; histórico        NÃO — vira tool no PAI
//	                truncado pro turno atual só (contents_     (workflowinternal.NewSingleTurnTool)
//	                processor.go:57); fora isso, OutputSchema
//	                é tratado igual ao Chat
//
// A tabela completa, com as linhas de código exatas, está no README
// (Teoria, seção 1). O achado que faltava nos labs anteriores (02 já
// cobriu ModeTask/ModeSingleTurn vs. transfer_to_agent) é a coluna
// ModeChat: ela SÓ existe porque não é nenhuma das exclusões — não tem
// tratamento próprio em lugar nenhum do internal/llminternal, é o "não
// fez nada de especial" que os outros dois modos se desviam de.
//
// Este lab constrói um coordenador (ops_coordinator) com um sub-agente em
// cada modo — on_call_advisor (Chat), ticket_filer (Task), report_formatter
// (SingleTurn) — e contrasta DELEGAÇÃO (transfer_to_agent: o controle da
// sessão vai e não volta neste turno) com CHAMADA (agenttool.New: o
// controle volta sempre, não importa o Mode do agente chamado).
//
//	go run ./labs/16-modos-multiagente console      # os três modos, interativo
//	go run ./labs/16-modos-multiagente contraste     # delegação vs. chamada, script fixo, 100% real
//
// O exercício quebrado de propósito (Exercícios, item 4) é um programa
// próprio em solucao/exercicio-4-quebrado: um coordenador cuja Instruction
// manda usar transfer_to_agent para alcançar um sub-agente ModeSingleTurn.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// --- Tools ---------------------------------------------------------------

// ServiceStatusArgs/Result/serviceFleet mirror labs/01-tools/sre.go's shape
// and values (also copied, independently, by Lab 15) — every lab's main.go
// is its own package main and cannot import another lab's. This lab only
// needs one tool, and only on_call_advisor (the ModeChat agent) uses it:
// ticket_filer and report_formatter are deliberately tool-less, since
// what they demonstrate is Mode, not tool use.
type ServiceStatusArgs struct {
	Service string `json:"service" jsonschema:"Service name, e.g. checkout-api, payments-worker"`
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
	"payments-worker": {Service: "payments-worker", Status: "healthy", Region: "sa-east-1", ErrRate: 0.05, Found: true},
}

func newServiceStatusTool() (tool.Tool, error) {
	return functiontool.New(functiontool.Config{
		Name:        "get_service_status",
		Description: "Returns the current status, region and error rate for one service in the fleet.",
	}, func(_ agent.Context, args ServiceStatusArgs) (ServiceStatusResult, error) {
		if r, ok := serviceFleet[args.Service]; ok {
			return r, nil
		}
		return ServiceStatusResult{Service: args.Service, Found: false}, nil
	})
}

// --- Schemas ---------------------------------------------------------------

// ticketDraftSchema is ticket_filer's OutputSchema (Mode: ModeTask). It is
// never sent to the model as ResponseSchema or wrapped in set_model_response
// — basic_processor.go:53 skips OutputSchema entirely for ModeTask. Instead
// installTaskTools (llmagent.go:138-144) uses it to build finish_task's
// parameter declaration (workflowinternal.NewFinishTaskTool,
// finish_task_tool.go:132-138): this exact schema is what the model fills in
// when it calls finish_task, not what it returns as text.
func ticketDraftSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"service": {
				Type:        genai.TypeString,
				Description: "Affected service, exactly as named in the fleet.",
			},
			"summary": {
				Type:        genai.TypeString,
				Description: "One sentence describing the problem to file a ticket for.",
			},
			"severity": {
				Type:        genai.TypeString,
				Enum:        []string{"P1", "P2", "P3"},
				Description: "P1 = full outage. P2 = severe degradation. P3 = minor/cosmetic.",
			},
		},
		Required: []string{"service", "summary", "severity"},
	}
}

// incidentReportSchema is report_formatter's OutputSchema (Mode:
// ModeSingleTurn). Unlike ticket_filer's, this one DOES follow the normal
// OutputSchema path (basic_processor.go's Mode != ModeTask branch): since
// report_formatter has no Tools, needOutputSchemaProcessor is false and the
// ADK sets req.Config.ResponseSchema natively — the cheapest path, same one
// Lab 02's report_structurer takes.
func incidentReportSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"service": {Type: genai.TypeString, Description: "Affected service."},
			"summary": {Type: genai.TypeString, Description: "Two or three sentences: what broke and the impact."},
			"status":  {Type: genai.TypeString, Description: "Current status, verbatim from get_service_status."},
		},
		Required: []string{"service", "summary", "status"},
	}
}

// --- Agent builders ----------------------------------------------------
//
// Each builder returns a FRESH *llmAgent instance. main.go never shares one
// agent.Agent value between two parents (e.g. between ops_coordinator's
// SubAgents and an agenttool.New wrapper) — parentmap.FromContext keys
// transfer targets by the parent relationship the tree was built with, and
// giving one agent two different parents is not a scenario any lab so far
// has needed to rely on, so buildContraste (below) builds its own on_call_
// advisor twins instead of reusing the console tree's.

// buildOnCallAdvisor is the ModeChat sub-agent: Mode is left unset, which
// installTaskTools defaults to ModeChat for any sub-agent that has no
// explicit Mode (llmagent.go:152-154). It is the only agent in this lab with
// a tool, and the only one meant to hold a real back-and-forth conversation
// with the user — that is exactly what "reachable via transfer_to_agent"
// buys: a full exchange, not a single call-and-return.
func buildOnCallAdvisor(m model.LLM, name string) (agent.Agent, error) {
	statusTool, err := newServiceStatusTool()
	if err != nil {
		return nil, fmt.Errorf("build get_service_status tool: %w", err)
	}
	return llmagent.New(llmagent.Config{
		Name:  name,
		Model: m,
		Description: "Discusses a live incident with the user, checking service status as needed. " +
			"Has a full back-and-forth conversation — does not return control after one answer.",
		Instruction: "You are an on-call SRE. Use get_service_status to check any service the user " +
			"mentions before commenting on it. Discuss the incident with the user across as many turns " +
			"as needed. Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{statusTool},
	})
}

// buildTicketFiler is the ModeTask sub-agent: it is meant to keep asking the
// user for whatever ticketDraftSchema requires until it has enough to call
// finish_task (the tool installTaskTools auto-installs on ANY ModeTask
// agent, including this one — llmagent.go:138-144). It is deliberately
// tool-less: what it demonstrates is Mode, not tool use.
func buildTicketFiler(m model.LLM) (agent.Agent, error) {
	return llmagent.New(llmagent.Config{
		Name:  "ticket_filer",
		Model: m,
		Description: "Gathers the fields required to open an incident ticket (service, one-line " +
			"summary, severity) and finishes once it has all three.",
		Instruction: "Collect service, a one-sentence summary and severity (P1/P2/P3) for an incident " +
			"ticket. If the user's message already has all three, do not ask again — call finish_task " +
			"immediately with what you have. Otherwise ask, briefly, in Brazilian Portuguese, for what " +
			"is missing.",
		Mode:         llmagent.ModeTask,
		OutputSchema: ticketDraftSchema(),
	})
}

// buildReportFormatter is the ModeSingleTurn sub-agent: one call in, one
// JSON out, no back-and-forth (contents_processor.go:57 also means it never
// sees prior conversation turns — only whatever this one call's input is).
func buildReportFormatter(m model.LLM) (agent.Agent, error) {
	return llmagent.New(llmagent.Config{
		Name:  "report_formatter",
		Model: m,
		Description: "Formats a service name, a status and a one-line summary into a validated " +
			"IncidentReport JSON. Single call, no conversation.",
		Instruction: "Given the request, produce the IncidentReport JSON: service, current status and " +
			"a short summary. Do not ask questions — use only what is in the request.",
		Mode:         llmagent.ModeSingleTurn,
		OutputSchema: incidentReportSchema(),
	})
}

// buildCoordinator wires all three under one root. Its Instruction talks
// about all three sub-agents as if reaching them worked the same way — from
// the prompt's point of view it does (name a sub-agent, something happens) —
// but the mechanism differs per Mode, invisibly to the model: on_call_advisor
// is reached via the auto-installed transfer_to_agent; ticket_filer and
// report_formatter are reached via auto-installed plain tools named after
// themselves (NewTaskAgentTool / NewSingleTurnTool). Confirmed structurally,
// without any LLM, by TestModeToolExposure (main_test.go).
// beforeModel is optional and exists for tests: main_test.go passes a
// callback that captures the exact *model.LLMRequest the ADK built for
// ops_coordinator (tools installed, transfer_to_agent's enum) without any
// real model — see the package doc comment on TestModeToolExposure.
func buildCoordinator(m model.LLM, beforeModel ...llmagent.BeforeModelCallback) (agent.Agent, error) {
	advisor, err := buildOnCallAdvisor(m, "on_call_advisor")
	if err != nil {
		return nil, err
	}
	filer, err := buildTicketFiler(m)
	if err != nil {
		return nil, err
	}
	formatter, err := buildReportFormatter(m)
	if err != nil {
		return nil, err
	}
	return llmagent.New(llmagent.Config{
		Name:  "ops_coordinator",
		Model: m,
		Instruction: "You coordinate SRE operations. " +
			"For an open-ended discussion of an incident, transfer to on_call_advisor. " +
			"To open an incident ticket, call ticket_filer with what the user gave you. " +
			"To produce the final structured report, call report_formatter with the service, " +
			"its status and a one-line summary. " +
			"Present whatever a sub-agent returns to the user without extra commentary.",
		SubAgents:            []agent.Agent{advisor, filer, formatter},
		BeforeModelCallbacks: beforeModel,
	})
}

func main() {
	ctx := context.Background()
	m := labkit.MustModel(ctx)

	if len(os.Args) > 1 && os.Args[1] == "contraste" {
		if err := runContraste(ctx, m); err != nil {
			log.Fatalf("contraste: %v", err)
		}
		return
	}

	root, err := buildCoordinator(m)
	if err != nil {
		log.Fatalf("failed to build ops_coordinator: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
