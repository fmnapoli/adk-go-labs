// Solução do exercício 3 do Lab 01 — Tools.
//
// Adicionar geminitool.GoogleSearch{} direto no slice Tools do sre_assistant,
// junto de compute_error_budget e get_service_status, produz um erro 400 da
// API do Gemini: ela não aceita um request que misture o tool-type
// GoogleSearch com FunctionDeclarations no mesmo turno (ver README, seção
// Teoria — ProcessRequest de GoogleSearch escreve genai.Tool{GoogleSearch:...}
// no request; funciona sozinho, mas colide com as declarações das duas
// function tools).
//
// O contorno, copiado do padrão oficial em
// reference/adk-go/examples/tools/multipletools/main.go: cada "tipo" de tool
// que não convive com os outros vira um sub-agente próprio, e o sub-agente é
// exposto ao root como uma tool via agenttool.New. Do ponto de vista da API,
// cada sub-agente faz uma chamada de LLM com um único tipo de tool — a
// composição acontece no nível do agente, não do request.
//
//	go run ./labs/01-tools/solucao/exercicio-3-search-agenttool console
//
// Este arquivo é intencionalmente um solucao/ standalone: repete o setup do
// lab (labkit, as duas function tools) em vez de importar labs/01-tools, para
// que continue compilando e rodando sozinho mesmo se o lab principal mudar.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/agenttool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/adk/v2/tool/geminitool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// --- Cópia das tools puras de ../../sre.go (duplicação proposital) ---
//
// Ver labs/01-tools/sre.go para os comentários didáticos sobre estas duas
// funções e os structs de args/results; aqui elas só existem para o binário
// standalone compilar.

type ErrorBudgetArgs struct {
	SLOTarget      float64 `json:"sloTarget" jsonschema:"Availability SLO target in percent, exclusive range (0,100). Example: 99.9"`
	TotalRequests  int     `json:"totalRequests" jsonschema:"Total requests observed in the window"`
	FailedRequests int     `json:"failedRequests" jsonschema:"Requests that failed the SLI in the same window"`
}

type ErrorBudgetResult struct {
	Availability       float64 `json:"availabilityPct"`
	BudgetTotal        float64 `json:"budgetTotalRequests"`
	BudgetConsumed     float64 `json:"budgetConsumedRequests"`
	BudgetRemainingPct float64 `json:"budgetRemainingPct"`
	Breached           bool    `json:"breached"`
}

func computeErrorBudget(args ErrorBudgetArgs) (ErrorBudgetResult, error) {
	if args.SLOTarget <= 0 || args.SLOTarget >= 100 {
		return ErrorBudgetResult{}, fmt.Errorf("sloTarget must be in the open interval (0,100), got %v", args.SLOTarget)
	}
	if args.TotalRequests <= 0 {
		return ErrorBudgetResult{}, fmt.Errorf("totalRequests must be > 0, got %d", args.TotalRequests)
	}
	if args.FailedRequests < 0 || args.FailedRequests > args.TotalRequests {
		return ErrorBudgetResult{}, fmt.Errorf("failedRequests must be in [0,%d], got %d", args.TotalRequests, args.FailedRequests)
	}

	total := float64(args.TotalRequests)
	failed := float64(args.FailedRequests)

	availability := (total - failed) / total * 100
	budgetTotal := total * (100 - args.SLOTarget) / 100

	return ErrorBudgetResult{
		Availability:       availability,
		BudgetTotal:        budgetTotal,
		BudgetConsumed:     failed,
		BudgetRemainingPct: (budgetTotal - failed) / budgetTotal * 100,
		Breached:           failed > budgetTotal,
	}, nil
}

type ServiceStatusArgs struct {
	Service string `json:"service" jsonschema:"Service name, e.g. checkout-api, payments-worker, search-indexer"`
}

type ServiceStatusResult struct {
	Service      string  `json:"service"`
	Status       string  `json:"status,omitempty"`
	Region       string  `json:"region,omitempty"`
	ErrorRatePct float64 `json:"errorRatePct,omitempty"`
	Found        bool    `json:"found"`
}

var serviceFleet = map[string]ServiceStatusResult{
	"checkout-api":    {Service: "checkout-api", Status: "degraded", Region: "sa-east-1", ErrorRatePct: 4.2, Found: true},
	"payments-worker": {Service: "payments-worker", Status: "healthy", Region: "sa-east-1", ErrorRatePct: 0.01, Found: true},
	"search-indexer":  {Service: "search-indexer", Status: "healthy", Region: "us-east-1", ErrorRatePct: 0.3, Found: true},
	"auth-gateway":    {Service: "auth-gateway", Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5, Found: true},
}

func lookupServiceStatus(args ServiceStatusArgs) ServiceStatusResult {
	if s, ok := serviceFleet[strings.ToLower(strings.TrimSpace(args.Service))]; ok {
		return s
	}
	return ServiceStatusResult{Service: args.Service, Found: false}
}

// --- main: root agent com dois sub-agentes expostos como tools ---

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx)

	// Sub-agente 1: só busca. GoogleSearch é a única tool dele, então o
	// request que ele manda ao Gemini nunca mistura tool-types.
	searchAgent, err := llmagent.New(llmagent.Config{
		Name:        "search_agent",
		Model:       model,
		Description: "Searches the public web.",
		Instruction: "You are a Google Search specialist. Return facts with their sources.",
		Tools:       []tool.Tool{geminitool.GoogleSearch{}},
	})
	if err != nil {
		log.Fatalf("failed to create search_agent: %v", err)
	}

	// Sub-agente 2: as duas function tools do lab, sem GoogleSearch.
	errorBudgetTool, err := functiontool.New(functiontool.Config{
		Name: "compute_error_budget",
		Description: "Computes the remaining error budget for a service given an availability " +
			"SLO target and the observed request counts in a time window.",
	}, func(_ agent.Context, args ErrorBudgetArgs) (ErrorBudgetResult, error) {
		return computeErrorBudget(args)
	})
	if err != nil {
		log.Fatalf("failed to create compute_error_budget tool: %v", err)
	}

	statusTool, err := functiontool.New(functiontool.Config{
		Name: "get_service_status",
		Description: "Looks up the current operational status, region and error rate of a " +
			"service in the fleet. Returns found=false when the service is unknown.",
	}, func(_ agent.Context, args ServiceStatusArgs) (ServiceStatusResult, error) {
		return lookupServiceStatus(args), nil
	})
	if err != nil {
		log.Fatalf("failed to create get_service_status tool: %v", err)
	}

	sreAgent, err := llmagent.New(llmagent.Config{
		Name:        "sre_agent",
		Model:       model,
		Description: "Answers SRE questions about fleet status and error budgets.",
		Instruction: "You are an SRE assistant. " +
			"Always call get_service_status before making any claim about a service's health; " +
			"never guess a status. " +
			"Call compute_error_budget whenever the user asks about error budget, SLO burn or " +
			"whether an SLO was breached — do not do the arithmetic yourself.",
		Tools: []tool.Tool{errorBudgetTool, statusTool},
	})
	if err != nil {
		log.Fatalf("failed to create sre_agent: %v", err)
	}

	// Root agent: nenhuma function tool e nenhum GoogleSearch direto — só as
	// duas tools de agente, uma por sub-agente. agenttool.New(agent, nil)
	// expõe o sub-agente inteiro como uma tool.Tool cujo Name() é o Name()
	// do agente (ver tool/agenttool/agent_tool.go:69).
	root, err := llmagent.New(llmagent.Config{
		Name:        "root_agent",
		Model:       model,
		Description: "Routes between fleet/SRE questions and public web search.",
		Instruction: "Use sre_agent for anything about our own fleet status or error budgets. " +
			"Use search_agent only for public information (CVEs, vendor status pages, docs). " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{agenttool.New(searchAgent, nil), agenttool.New(sreAgent, nil)},
	})
	if err != nil {
		log.Fatalf("failed to create root_agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		log.Fatalf("run failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
}
