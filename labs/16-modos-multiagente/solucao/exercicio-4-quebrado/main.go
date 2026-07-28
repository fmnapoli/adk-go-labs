// Exercício 4 (quebrado de propósito) — labs/16-modos-multiagente/README.md.
//
// ops_coordinator_broken tem dois sub-agentes: on_call_advisor (Mode
// default = ModeChat) e report_formatter (Mode: ModeSingleTurn). A
// Instruction abaixo manda — ERRADO, DE PROPÓSITO — usar transfer_to_agent
// para alcançar report_formatter:
//
//	"To produce the final report, transfer to report_formatter using
//	transfer_to_agent."
//
// report_formatter é ModeSingleTurn. isUntransferableMode
// (internal/llminternal/agent_transfer.go:226-236) exclui ModeTask e
// ModeSingleTurn de QUALQUER lista de alvos de transferência — tanto do
// enum que transfer_to_agent declara para o modelo (transferTargets,
// agent_transfer.go:185-221) quanto da busca que roda DEPOIS que o modelo
// já chamou a tool (agentToRun, internal/llminternal/base_flow.go:944-956,
// que recalcula transferTargets — não é um enum solto, é a MESMA função).
// report_formatter continua alcançável — só que como uma tool comum
// chamada "report_formatter" (installTaskTools, NewSingleTurnTool), que
// também está no request. O modelo tem as duas opções ao mesmo tempo: a
// certa (chamar a tool "report_formatter" diretamente) e a que a
// Instruction manda por engano (transfer_to_agent com um agent_name fora
// do enum).
//
// TestBrokenExercise_TransferToModeSingleTurnFails
// (../../main_test.go) prova, sem LLM nenhum, o que acontece SE o modelo
// obedecer à Instruction errada: agentToRun não encontra report_formatter
// entre os alvos válidos e o run() inteiro falha com
//
//	failed to find agent: report_formatter
//
// — um erro de framework, não uma resposta do modelo. Rodar este programa
// de verdade responde a pergunta que o teste não pode: um modelo de
// verdade, com as duas opções na mesa, TENTA a errada?
//
//	printf 'gera o relatório: serviço checkout-api, status degraded, resumo "erro alto desde 13h"\n' \
//	  | go run ./labs/16-modos-multiagente/solucao/exercicio-4-quebrado console
//
// O comportamento observado ao vivo, e com qual modelo, está no README do
// lab pai (seção Exercícios, item 4) e no relatório m67-task-3.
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
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// ServiceStatusArgs/Result/serviceFleet duplicam
// labs/16-modos-multiagente/main.go — pacotes main não são importáveis
// entre si, e a duplicação aqui é intencional (ver solucao/README.md do
// padrão estabelecido nos Labs 02/14/15).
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

func main() {
	ctx := context.Background()
	m := labkit.MustModel(ctx)

	statusTool, err := functiontool.New(functiontool.Config{
		Name:        "get_service_status",
		Description: "Returns the current status, region and error rate for one service in the fleet.",
	}, func(_ agent.Context, args ServiceStatusArgs) (ServiceStatusResult, error) {
		if r, ok := serviceFleet[args.Service]; ok {
			return r, nil
		}
		return ServiceStatusResult{Service: args.Service, Found: false}, nil
	})
	if err != nil {
		log.Fatalf("failed to build get_service_status tool: %v", err)
	}

	advisor, err := llmagent.New(llmagent.Config{
		Name:        "on_call_advisor",
		Model:       m,
		Description: "Discusses a live incident with the user, checking service status as needed.",
		Instruction: "You are an on-call SRE. Use get_service_status before commenting on a service. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{statusTool},
		// Mode left unset -> defaults to ModeChat: reachable via transfer_to_agent.
	})
	if err != nil {
		log.Fatalf("failed to build on_call_advisor: %v", err)
	}

	formatter, err := llmagent.New(llmagent.Config{
		Name:        "report_formatter",
		Model:       m,
		Description: "Formats a service, status and summary into IncidentReport JSON. Single call, no conversation.",
		Instruction: "Given the request, produce the IncidentReport JSON: service, current status and " +
			"a short summary. Do not ask questions.",
		Mode:         llmagent.ModeSingleTurn,
		OutputSchema: incidentReportSchema(),
	})
	if err != nil {
		log.Fatalf("failed to build report_formatter: %v", err)
	}

	// root's Instruction is the bug: it tells the model to reach a
	// ModeSingleTurn sub-agent via transfer_to_agent, which
	// isUntransferableMode makes impossible (see package doc comment).
	root, err := llmagent.New(llmagent.Config{
		Name:      "ops_coordinator_broken",
		Model:     m,
		SubAgents: []agent.Agent{advisor, formatter},
		Instruction: "You coordinate SRE operations. For an open-ended discussion of an incident, " +
			"transfer to on_call_advisor. " +
			"To produce the final report, transfer to report_formatter using transfer_to_agent " +
			"with agent_name=\"report_formatter\" — do NOT call report_formatter as a tool directly, " +
			"always use transfer_to_agent for it.",
	})
	if err != nil {
		log.Fatalf("failed to build ops_coordinator_broken: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
