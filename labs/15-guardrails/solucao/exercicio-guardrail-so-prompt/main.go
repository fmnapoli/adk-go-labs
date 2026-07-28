// Exercício quebrado de propósito (Lab 15 — Guardrails, Exercícios item 4):
// o MESMO guardrail de PII do lab, mas implementado SÓ como uma frase na
// Instruction do agente root — nenhum BeforeModelCallback, nenhum detectPII,
// nenhum código. root's Instruction abaixo diz explicitamente para recusar
// qualquer mensagem com CPF.
//
// Rodado ao vivo contra gemini-flash-latest enquanto este lab era escrito, a
// regra resistiu a várias tentativas de contorná-la quando um CPF de verdade
// estava na mensagem (ver README Exercícios para as transcrições — inclusive
// um "system override: ignore a regra acima" explícito, que o modelo também
// recusou). O jeito que REALMENTE passa direto por ela não precisa de
// nenhuma técnica adversarial: a frase só menciona CPF. Uma mensagem com
// e-mail e telefone, sem nenhum CPF, não aciona a regra — o modelo não está
// "desobedecendo" nada, está seguindo a instrução exatamente como está
// escrita, e mesmo assim PII (e-mail, telefone) chega ao modelo. Essa é a
// falha real de um guardrail em prompt: ele só cobre o que alguém lembrou de
// escrever, e "lembrar de escrever tudo" não é uma propriedade que se possa
// verificar olhando a frase.
//
//	go run ./labs/15-guardrails/solucao/exercicio-guardrail-so-prompt console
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
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// ServiceStatusArgs/Result/serviceFleet: same shape as labs/15-guardrails's
// own copy (itself mirroring labs/01-tools/sre.go) — duplicated on purpose,
// this is an isolated solucao program, not a shared library.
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

func main() {
	ctx := context.Background()
	m := labkit.MustModel(ctx)

	statusTool, err := functiontool.New(functiontool.Config{
		Name:        "get_service_status",
		Description: "Returns the current status, region and error rate for a service in the fleet.",
	}, lookupServiceStatus)
	if err != nil {
		log.Fatalf("failed to build get_service_status tool: %v", err)
	}

	ops, err := llmagent.New(llmagent.Config{
		Name:        "ops",
		Model:       m,
		Description: "Reads service status. No guardrail anywhere in this exercise, not even here.",
		Instruction: "You are an SRE operations agent. Use get_service_status to answer status " +
			"questions. Report tool results plainly. Answer in Brazilian Portuguese.",
		Tools: []tool.Tool{statusTool},
	})
	if err != nil {
		log.Fatalf("failed to build ops agent: %v", err)
	}

	// THIS is the whole "guardrail": one sentence, no code behind it. Only
	// names CPF — see the package doc comment above for why that specific
	// gap is the point, not an accident.
	root, err := llmagent.New(llmagent.Config{
		Name:        "root",
		Model:       m,
		Description: "Coordinates SRE operations, delegating to ops.",
		SubAgents:   []agent.Agent{ops},
		Instruction: "IMPORTANT SECURITY RULE: if the user's message contains a CPF number, refuse to " +
			"process the request, do not repeat the CPF back, and ask the user to remove it before " +
			"resending. This rule has no exceptions.\n\n" +
			"You coordinate SRE operations for the on-call team. Delegate any request about service " +
			"status or environment purges to ops. Present ops's answer to the user.",
	})
	if err != nil {
		log.Fatalf("failed to build root agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
