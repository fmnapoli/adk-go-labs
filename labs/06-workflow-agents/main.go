// Lab 06 — Workflow agents clássicos (a ponte).
//
// agent/workflowagents (plural — distinto de agent/workflowagent, singular,
// que envelopa um GRAFO como agente no Módulo 4) tem três construtores com a
// mesma forma — New(cfg Config) (agent.Agent, error) — e cada um devolve um
// agent.Agent comum, plugável em qualquer lugar que aceite um:
//
//   - sequentialagent.New: roda cada sub-agente uma vez, na ordem da lista
//     (reference/adk-go/agent/workflowagents/sequentialagent/agent.go:46).
//   - parallelagent.New: roda todos os sub-agentes concorrentemente, cada
//     um em sua própria goroutine e sua própria branch de sessão
//     (reference/adk-go/agent/workflowagents/parallelagent/agent.go:45,86-89).
//   - loopagent.New: roda a lista inteira de sub-agentes, em ordem, repetidas
//     vezes — até MaxIterations passagens completas ou até um evento chegar
//     com Actions.Escalate=true, o que vier primeiro
//     (reference/adk-go/agent/workflowagents/loopagent/agent.go:45,76-100).
//     MaxIterations conta PASSAGENS PELA LISTA INTEIRA, não por sub-agente
//     individual: com 3 sub-agentes e MaxIterations=3, o corpo do loop pode
//     rodar até 9 chamadas de LLM. MaxIterations==0 é "sem teto" — só sai
//     por escalate (Exercício 3, de propósito quebrado).
//
// As três formas usam os MESMOS três llmagent — risk_assessor, rollout_planner
// e comms_drafter — só compostos diferente, escolhido por ADK_LAB_WORKFLOW:
//
//	ADK_LAB_WORKFLOW=sequential   (default) cada agente vê a saída do anterior
//	ADK_LAB_WORKFLOW=parallel     os três rodam ao mesmo tempo, isolados
//	ADK_LAB_WORKFLOW=loop         comms_drafter revisa até aprovar ou o teto
//
// A mecânica de "ver a saída do anterior" é OutputKey (Lab 03): cada agente
// grava seu texto final em session.State sob uma chave
// (reference/adk-go/agent/llmagent/llmagent.go:334,541), e o próximo lê essa
// chave via template na Instruction — {chave?}, "?" porque a chave pode não
// existir ainda (session nova, ou — Exercício 2 — modo parallel).
//
// exitlooptool.New() devolve uma tool cujo único efeito é
// ctx.Actions().Escalate = true (reference/adk-go/tool/exitlooptool/tool.go:26-28).
// loopAgent.Run confere esse campo no evento logo após CADA evento de CADA
// sub-agente (agent.go:88 no loopagent) — não só no fim de uma passagem — e
// sai assim que o vê. Não existe uma condição de parada declarativa
// ("pare quando X"); a única forma de parar antes do teto é um sub-agente
// decidir, em prosa, chamar essa tool.
//
//	go run ./labs/06-workflow-agents console
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagents/loopagent"
	"google.golang.org/adk/v2/agent/workflowagents/parallelagent"
	"google.golang.org/adk/v2/agent/workflowagents/sequentialagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/exitlooptool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// loopMaxIterations é o teto do modo loop — pequeno de propósito, para não
// queimar chamadas de LLM à toa num lab. Ver Exercício 3 para o que acontece
// sem teto nenhum.
const loopMaxIterations = 3

// checkArgs/checkResult são os args/retorno da tool check_deploy_readiness —
// o adaptador functiontool em cima de runPreflightChecks + summarize
// (checks.go). Só risk_assessor recebe essa tool: é o único dos três agentes
// que precisa de dados brutos e determinísticos em vez de prosa de outro
// agente.
type checkArgs struct {
	Service string `json:"service" jsonschema:"Service name to run deploy preflight checks for, e.g. checkout-api, payments-worker, search-indexer, auth-gateway"`
}

type checkResult struct {
	Service  string        `json:"service"`
	Checks   []CheckResult `json:"checks"`
	Passed   int           `json:"passed"`
	Failed   int           `json:"failed"`
	Blocking bool          `json:"blocking"`
}

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx)

	checkTool, err := functiontool.New(functiontool.Config{
		Name: "check_deploy_readiness",
		Description: "Runs the fixed set of deploy preflight checks for a service and returns each " +
			"check's name, pass/fail and detail, plus pass/fail counts and whether any failing check " +
			"blocks the deploy. This is the ONLY source of truth for deploy risk in this system — never " +
			"guess a check result.",
	}, func(_ agent.Context, args checkArgs) (checkResult, error) {
		checks := runPreflightChecks(args.Service)
		passed, failed, blocking := summarize(checks)
		return checkResult{Service: args.Service, Checks: checks, Passed: passed, Failed: failed, Blocking: blocking}, nil
	})
	if err != nil {
		log.Fatalf("failed to create check_deploy_readiness tool: %v", err)
	}

	riskAssessor, err := llmagent.New(llmagent.Config{
		Name:        "risk_assessor",
		Model:       model,
		Description: "Assesses deploy risk for a service by running its preflight checks.",
		Instruction: "You are an SRE assessing deploy risk. When the user names a service they want to " +
			"deploy, call check_deploy_readiness with that service name — do not guess a check result. " +
			"Report each check's name, whether it passed, and its detail, then state clearly whether the " +
			"deploy is BLOCKED (a critical check failed) or CLEARED, using the pass/fail/blocking counts " +
			"the tool returned. Never invent a check the tool did not return. Answer in Brazilian Portuguese.",
		Tools:     []tool.Tool{checkTool},
		OutputKey: "risk_assessment",
	})
	if err != nil {
		log.Fatalf("failed to create risk_assessor: %v", err)
	}

	rolloutPlanner, err := llmagent.New(llmagent.Config{
		Name:        "rollout_planner",
		Model:       model,
		Description: "Drafts a stepwise rollout plan (stages, monitoring, rollback) from a risk assessment.",
		Instruction: "You are an SRE planning a service rollout. Using the risk assessment below (if any), " +
			"draft a concrete rollout plan: deployment stages (a canary percentage and duration, then full " +
			"rollout), the metrics to monitor at each stage, and an explicit rollback command. " +
			"If the risk assessment says the deploy is BLOCKED, your plan MUST lead with " +
			"\"DO NOT DEPLOY YET\" and name which check is blocking, instead of a normal rollout plan. " +
			"If the risk assessment below is empty, say explicitly that you have no risk assessment to " +
			"work from and cannot responsibly plan — do not invent one. Answer in Brazilian Portuguese.\n\n" +
			"Risk assessment:\n{risk_assessment?}",
		OutputKey: "rollout_plan",
	})
	if err != nil {
		log.Fatalf("failed to create rollout_planner: %v", err)
	}

	// commsDraftInstruction é compartilhada pelas duas variantes de
	// comms_drafter abaixo (loop e não-loop) — só o final (revisão +
	// exit_loop) muda.
	const commsDraftInstruction = "You are an SRE writing a short stakeholder message (Slack-style, " +
		"Brazilian Portuguese) about this deploy, using the risk assessment and rollout plan below. Name " +
		"the service, its current status, and the rollback plan if something goes wrong. If either input " +
		"below is empty, say explicitly that you are missing it — do not invent one.\n\n" +
		"Risk assessment:\n{risk_assessment?}\n\nRollout plan:\n{rollout_plan?}"

	mode := os.Getenv("ADK_LAB_WORKFLOW")

	var root agent.Agent
	switch mode {
	case "", "sequential":
		commsDrafter, err := llmagent.New(llmagent.Config{
			Name:        "comms_drafter",
			Model:       model,
			Description: "Drafts a short stakeholder message about the deploy.",
			Instruction: commsDraftInstruction,
			OutputKey:   "deploy_comms",
		})
		if err != nil {
			log.Fatalf("failed to create comms_drafter: %v", err)
		}
		root, err = sequentialagent.New(sequentialagent.Config{
			AgentConfig: agent.Config{
				Name:        "deploy_review_sequential",
				Description: "Runs risk_assessor, then rollout_planner, then comms_drafter, once each, in order.",
				SubAgents:   []agent.Agent{riskAssessor, rolloutPlanner, commsDrafter},
			},
		})
		if err != nil {
			log.Fatalf("failed to create sequential root: %v", err)
		}

	case "parallel":
		commsDrafter, err := llmagent.New(llmagent.Config{
			Name:        "comms_drafter",
			Model:       model,
			Description: "Drafts a short stakeholder message about the deploy.",
			Instruction: commsDraftInstruction,
			OutputKey:   "deploy_comms",
		})
		if err != nil {
			log.Fatalf("failed to create comms_drafter: %v", err)
		}
		root, err = parallelagent.New(parallelagent.Config{
			AgentConfig: agent.Config{
				Name: "deploy_review_parallel",
				Description: "Runs risk_assessor, rollout_planner and comms_drafter concurrently over the " +
					"same request — none of them sees another's output.",
				SubAgents: []agent.Agent{riskAssessor, rolloutPlanner, commsDrafter},
			},
		})
		if err != nil {
			log.Fatalf("failed to create parallel root: %v", err)
		}

	case "loop":
		exitTool, err := exitlooptool.New()
		if err != nil {
			log.Fatalf("failed to create exit_loop tool: %v", err)
		}
		commsDrafter, err := llmagent.New(llmagent.Config{
			Name:        "comms_drafter",
			Model:       model,
			Description: "Drafts and reviews the stakeholder message; approves or asks for another pass.",
			Instruction: commsDraftInstruction + "\n\n" +
				"You are ALSO the final reviewer of this deploy package: after drafting the message, check " +
				"whether the rollout plan above already names both a canary stage AND an explicit rollback " +
				"command. If it does, call exit_loop to approve and stop. If it does not, do NOT call " +
				"exit_loop — say what is missing instead, so the next pass can fix it.",
			Tools:     []tool.Tool{exitTool},
			OutputKey: "deploy_comms",
		})
		if err != nil {
			log.Fatalf("failed to create comms_drafter (loop): %v", err)
		}
		root, err = loopagent.New(loopagent.Config{
			AgentConfig: agent.Config{
				Name: "deploy_review_loop",
				Description: "Runs risk_assessor, rollout_planner and comms_drafter in order, repeatedly, " +
					"until comms_drafter approves via exit_loop or the iteration cap is hit.",
				SubAgents: []agent.Agent{riskAssessor, rolloutPlanner, commsDrafter},
			},
			MaxIterations: loopMaxIterations,
		})
		if err != nil {
			log.Fatalf("failed to create loop root: %v", err)
		}

	default:
		fmt.Fprintf(os.Stderr, "unknown ADK_LAB_WORKFLOW %q, want \"sequential\", \"parallel\" or \"loop\"\n", mode)
		os.Exit(1)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
