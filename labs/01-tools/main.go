// Lab 01 — Tools.
//
// Um agente sem tools só sabe o que estava no treino. Uma tool é uma função Go
// tipada que o modelo pode escolher chamar: o ADK infere o JSON Schema dos
// parâmetros por reflection sobre TArgs e devolve o resultado como TResults.
//
//	go run ./labs/01-tools console
//
// Perguntas para experimentar no REPL:
//   - "checkout-api está de pé?"                       → 1 tool
//   - "com SLO de 99.9%, 10000 reqs e 50 falhas, estourei o budget?" → 1 tool
//   - "o auth-gateway está fora; calcule o budget com 99.9%, 5000 reqs
//     e a taxa de erro que você encontrar"            → 2 tools em sequência
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx) // .env + gemini.NewModel — ver Lab 00

	// functiontool.New[TArgs, TResults] infere os dois schemas por reflection.
	// A assinatura do handler é fixa: func(agent.Context, TArgs) (TResults, error).
	// O agent.Context traz session state, artifacts e memória — nada disso é
	// usado aqui (Labs 03 e 04), então descartamos com _.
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

	// Duas tools no mesmo agente. Quem decide se chama alguma, qual, e em que
	// ordem, é o modelo — guiado pelo Description de cada tool e pelo
	// Instruction do agente. Não há grafo aqui: o Módulo 4 é que torna essa
	// ordem explícita e determinística.
	a, err := llmagent.New(llmagent.Config{
		Name:        "sre_assistant",
		Model:       model,
		Description: "Answers SRE questions about fleet status and error budgets.",
		Instruction: "You are an SRE assistant. " +
			"Always call get_service_status before making any claim about a service's health; " +
			"never guess a status. " +
			"Call compute_error_budget whenever the user asks about error budget, SLO burn or " +
			"whether an SLO was breached — do not do the arithmetic yourself. " +
			"If get_service_status returns found=false, say the service is unknown and list the " +
			"services you do know about. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{errorBudgetTool, statusTool},
	})
	if err != nil {
		log.Fatalf("failed to create agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(a)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
