package main

import (
	"fmt"
	"strings"
)

// ErrorBudgetArgs são os parâmetros da tool compute_error_budget.
//
// As tags `json` viram os nomes dos campos no schema que o functiontool
// infere por reflection, e é por esses nomes que o LLM preenche os args.
// As tags `jsonschema` viram as descrições no schema — é a única
// documentação que o modelo enxerga, então escreva para ele, não para você.
type ErrorBudgetArgs struct {
	SLOTarget      float64 `json:"sloTarget" jsonschema:"Availability SLO target in percent, exclusive range (0,100). Example: 99.9"`
	TotalRequests  int     `json:"totalRequests" jsonschema:"Total requests observed in the window"`
	FailedRequests int     `json:"failedRequests" jsonschema:"Requests that failed the SLI in the same window"`
}

// ErrorBudgetResult é o que a tool devolve ao modelo.
type ErrorBudgetResult struct {
	Availability       float64 `json:"availabilityPct"`
	BudgetTotal        float64 `json:"budgetTotalRequests"`
	BudgetConsumed     float64 `json:"budgetConsumedRequests"`
	BudgetRemainingPct float64 `json:"budgetRemainingPct"`
	Breached           bool    `json:"breached"`
}

// computeErrorBudget é uma função pura: nada de agent.Context, nada de rede.
// Essa separação é o ponto do lab — o functiontool é só um adaptador em cima
// dela, e é ela que os testes exercitam.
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

// ServiceStatusArgs são os parâmetros da tool get_service_status.
type ServiceStatusArgs struct {
	Service string `json:"service" jsonschema:"Service name, e.g. checkout-api, payments-worker, search-indexer"`
}

// ServiceStatusResult é o retorno da tool. Found distingue "não achei" de
// "achei e está saudável" — sem esse campo o modelo alucina o status.
type ServiceStatusResult struct {
	Service      string  `json:"service"`
	Status       string  `json:"status,omitempty"`
	Region       string  `json:"region,omitempty"`
	ErrorRatePct float64 `json:"errorRatePct,omitempty"`
	Found        bool    `json:"found"`
}

// serviceFleet substitui uma consulta real a Prometheus/status page. Nos labs
// de RAG (05+) esse mapa vira uma busca vetorial de verdade.
var serviceFleet = map[string]ServiceStatusResult{
	"checkout-api":    {Service: "checkout-api", Status: "degraded", Region: "sa-east-1", ErrorRatePct: 4.2, Found: true},
	"payments-worker": {Service: "payments-worker", Status: "healthy", Region: "sa-east-1", ErrorRatePct: 0.01, Found: true},
	"search-indexer":  {Service: "search-indexer", Status: "healthy", Region: "us-east-1", ErrorRatePct: 0.3, Found: true},
	"auth-gateway":    {Service: "auth-gateway", Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5, Found: true},
}

// lookupServiceStatus devolve Found=false para serviço desconhecido em vez de
// erro. Um erro de tool vira um turno de erro que o modelo tende a repetir;
// um fato negativo ele sabe comunicar ("não encontrei esse serviço").
func lookupServiceStatus(args ServiceStatusArgs) ServiceStatusResult {
	if s, ok := serviceFleet[strings.ToLower(strings.TrimSpace(args.Service))]; ok {
		return s
	}
	return ServiceStatusResult{Service: args.Service, Found: false}
}
