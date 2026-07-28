// exercicio-3-reentry — Exercício 3 do Lab 11: "migre de handoff para
// re-entry e descreva a diferença observada".
//
// Em vez de pedir para rodar o lab principal duas vezes à mão (uma com
// ADK_LAB_HITL=handoff, outra com =reentry, comparando a saída de cabeça),
// este programa roda os DOIS modos, um atrás do outro, no MESMO processo,
// com o MESMO cenário exato — auth-gateway, aprovado, SEM reason — e
// imprime os dois resultados lado a lado. A pergunta do exercício
// ("o que muda?") vira uma asserção observável, não uma leitura de código.
//
// Duplica RestartPlan/Approval/plan/approve/execute de ../../main.go de
// propósito: cada solução deste módulo é um `package main` standalone —
// não dá para importar main.go de outro diretório — e a convenção
// estabelecida (Labs 07-10) é aceitar essa duplicação em vez de forçar um
// pacote compartilhado só para os exercícios.
//
//	go run ./labs/11-human-in-the-loop/solucao/exercicio-3-reentry
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

type ApprovalDecision string

const (
	DecisionApprove ApprovalDecision = "approve"
	DecisionReject  ApprovalDecision = "reject"
)

type Approval struct {
	Decision ApprovalDecision `json:"decision"`
	Reason   string           `json:"reason,omitempty"`
}

var approvalResponseSchema = &jsonschema.Schema{
	Type: "object",
	Properties: map[string]*jsonschema.Schema{
		"decision": {Type: "string", Enum: []any{string(DecisionApprove), string(DecisionReject)}},
		"reason":   {Type: "string"},
	},
	Required: []string{"decision"},
}

func parseApproval(raw any) (Approval, error) {
	b, err := json.Marshal(raw)
	if err != nil {
		return Approval{}, err
	}
	var a Approval
	if err := json.Unmarshal(b, &a); err != nil {
		return Approval{}, err
	}
	return a, nil
}

type RestartPlan struct {
	Service string `json:"service"`
	Reason  string `json:"reason"`
}

type ExecuteResult struct {
	Decision ApprovalDecision `json:"decision"`
	Detail   string           `json:"detail"`
}

func planFn(_ agent.Context, service string) (RestartPlan, error) {
	return RestartPlan{Service: service, Reason: service + " at 71.50% error rate (outage)"}, nil
}

// approveFn é BYTE A BYTE o mesmo código de ../../main.go's approveFn — o
// ponto do exercício é que o MESMO código produz um resultado diferente
// dependendo só de NodeConfig.RerunOnResume, não de nada escrito aqui.
func approveFn(ctx agent.Context, plan RestartPlan, emit func(*session.Event) error) (Approval, error) {
	reply, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
		InterruptID:    "approve_restart-" + ctx.InvocationID(),
		Message:        fmt.Sprintf("Approve restart of %s? (%s)", plan.Service, plan.Reason),
		Payload:        plan,
		ResponseSchema: approvalResponseSchema,
	})
	if err != nil {
		return Approval{}, err
	}
	approval, err := parseApproval(reply)
	if err != nil {
		return Approval{}, err
	}
	if approval.Reason == "" {
		approval.Reason = "no reason given (defaulted by approve node — only runs in re-entry mode)"
	}
	return approval, nil
}

func executeFn(_ agent.Context, approval Approval) (ExecuteResult, error) {
	return ExecuteResult{
		Decision: approval.Decision,
		Detail:   fmt.Sprintf("decision=%s reason=%q", approval.Decision, approval.Reason),
	}, nil
}

func buildGraph(reentry bool) (agent.Agent, error) {
	rerun := reentry
	planNode := workflow.NewFunctionNode("plan", planFn, workflow.NodeConfig{})
	approveNode := workflow.NewEmittingFunctionNode[RestartPlan, Approval]("approve", approveFn,
		workflow.NodeConfig{RerunOnResume: &rerun})
	executeNode := workflow.NewFunctionNode("execute", executeFn, workflow.NodeConfig{})

	return workflowagent.New(workflowagent.Config{
		Name:  "exercicio3_reentry_comparison",
		Edges: workflow.Chain(workflow.Start, planNode, approveNode, executeNode),
	})
}

// runOnce roda o cenário completo (pausa + resume com decision=approve,
// SEM reason) num modo e devolve o ExecuteResult terminal.
func runOnce(reentry bool) (ExecuteResult, error) {
	root, err := buildGraph(reentry)
	if err != nil {
		return ExecuteResult{}, fmt.Errorf("buildGraph(%v): %w", reentry, err)
	}
	r, err := runner.NewInMemory("exercicio3-reentry", root)
	if err != nil {
		return ExecuteResult{}, fmt.Errorf("runner.NewInMemory: %w", err)
	}

	ctx := context.Background()
	const userID, sessionID = "operator", "comparison"

	var interruptID string
	for ev, err := range r.Run(ctx, userID, sessionID, genai.NewContentFromText("auth-gateway", genai.RoleUser), agent.RunConfig{}) {
		if err != nil {
			return ExecuteResult{}, fmt.Errorf("first turn: %w", err)
		}
		if ev.RequestedInput != nil {
			interruptID = ev.RequestedInput.InterruptID
		}
	}
	if interruptID == "" {
		return ExecuteResult{}, fmt.Errorf("grafo não pausou — sem RequestedInput no primeiro turno")
	}

	resumeMsg := &genai.Content{
		Role: string(genai.RoleUser),
		Parts: []*genai.Part{{
			FunctionResponse: &genai.FunctionResponse{
				ID:       interruptID,
				Name:     workflow.WorkflowInputFunctionCallName,
				Response: map[string]any{"decision": "approve"}, // sem "reason" de propósito
			},
		}},
	}

	var result ExecuteResult
	var found bool
	for ev, err := range r.Run(ctx, userID, sessionID, resumeMsg, agent.RunConfig{}) {
		if err != nil {
			return ExecuteResult{}, fmt.Errorf("resume turn: %w", err)
		}
		if r, ok := ev.Output.(ExecuteResult); ok {
			result, found = r, true
		}
	}
	if !found {
		return ExecuteResult{}, fmt.Errorf("nenhum ExecuteResult no turno de resume")
	}
	return result, nil
}

func main() {
	handoff, err := runOnce(false)
	if err != nil {
		log.Fatalf("handoff: %v", err)
	}
	reentry, err := runOnce(true)
	if err != nil {
		log.Fatalf("reentry: %v", err)
	}

	fmt.Println("Mesmo cenário nos dois modos — auth-gateway, decision=approve, SEM reason:")
	fmt.Printf("  handoff (RerunOnResume=&false) -> %+v\n", handoff)
	fmt.Printf("  reentry (RerunOnResume=&true)  -> %+v\n", reentry)
	fmt.Println()
	if handoff.Detail == reentry.Detail {
		fmt.Println("IGUAL — isso seria inesperado: os dois modos deveriam divergir no Reason.")
		return
	}
	fmt.Println("DIFERENTE, como esperado:")
	fmt.Println("  - handoff:  Resume() entrega a resposta validada DIRETO pro execute (resume.go:167-179);")
	fmt.Println("              approveFn NUNCA roda de novo, então o default de Reason nunca aplica.")
	fmt.Println("  - reentry:  approve é reativado do zero; approveFn roda de novo, vê Reason vazio via")
	fmt.Println("              ctx.ResumedInput, e aplica o default — que chega até execute.")
}
