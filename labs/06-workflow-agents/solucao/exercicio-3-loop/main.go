// Lab 06, Exercício 3 — um loopagent sem MaxIterations e sem exitlooptool.
//
// O lab (../../main.go) sempre dá ao loopagent OU um MaxIterations > 0, OU
// uma tool de exitlooptool para algum sub-agente, OU as duas coisas. Este
// arquivo tira as duas de propósito:
//
//   - MaxIterations: 0 — reference/adk-go/agent/workflowagents/loopagent/agent.go:33-34
//     documenta isso explicitamente: "If MaxIterations == 0, then LoopAgent
//     runs indefinitely or until any sub-agent escalates."
//   - Nenhuma tool no único sub-agente — então nenhum evento jamais chega com
//     Actions.Escalate = true (o único jeito de sair, ver agent.go:88).
//
// A pergunta do exercício é "o que acontece e por quê". A resposta,
// verificada rodando este arquivo: o processo NUNCA devolve o controle
// sozinho. loopAgentImpl.Run (agent.go:75-105) é um `for {}` sem nenhuma
// condição de saída alcançável neste caso — cada passagem chama de novo o
// (único) sub-agente, que chama de novo o modelo, para sempre. Não é uma
// trava/deadlock — CADA iteração de fato termina (o sub-agente responde
// normalmente); é o LOOP INTEIRO que nunca decide parar, porque nada nesta
// composição jamais grava Actions.Escalate=true e MaxIterations==0 nunca
// decrementa (agent.go:97-100 só conta se count > 0 para começo de conta).
//
// runUnbounded, abaixo, chama exatamente esse loop sem teto. runDemo existe
// só para este arquivo terminar sozinho quando você rodar
// `go run ./labs/06-workflow-agents/solucao/exercicio-3-loop` como parte da
// verificação deste lab: ele embrulha o context com um prazo curto
// (demoTimeout) e para no primeiro erro que a expiração do contexto causa.
// ESSE TIMEOUT NÃO EXISTE NO LAB E NÃO É UMA CORREÇÃO — é só o jeito deste
// arquivo provar o ponto sem consumir cota de API pra sempre. Troque
// context.WithTimeout por context.Background() (ou copie runUnbounded para
// outro lugar) para ver o loop de verdade nunca devolver o controle — só
// Ctrl+C encerra o processo.
//
//	go run ./labs/06-workflow-agents/solucao/exercicio-3-loop
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagents/loopagent"
	"google.golang.org/adk/v2/runner"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// demoTimeout é o único motivo deste processo termina sozinho — ver o
// comentário de topo. Um valor pequeno o suficiente para não gastar muitas
// chamadas de LLM verificando este lab, grande o suficiente para deixar
// claro que o loop não parou por conta própria (se parasse em 1-2s, seria
// fácil confundir com uma saída normal).
const demoTimeout = 25 * time.Second

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx)

	// reviewer NÃO recebe exitlooptool — é essa ausência que quebra o loop.
	// A Instruction até pede uma aprovação, mas não há nenhuma tool para o
	// modelo sinalizar essa aprovação ao ADK; dizer "aprovado" em texto não
	// grava Actions.Escalate, então não significa nada para o loopAgent.Run.
	reviewer, err := llmagent.New(llmagent.Config{
		Name:        "unbounded_reviewer",
		Model:       model,
		Description: "Reviews the checkout-api rollout plan and says whether it approves.",
		Instruction: "Review a rollout plan for checkout-api: canary 5% for 5 minutes, then full rollout, " +
			"rollback via kubectl rollout undo. Say in one sentence, in Brazilian Portuguese, whether you " +
			"approve it. You have no tool to signal approval to the system — saying \"aprovado\" is only " +
			"text, it changes nothing about whether this loop continues.",
	})
	if err != nil {
		log.Fatalf("failed to create unbounded_reviewer: %v", err)
	}

	// MaxIterations: 0 (o zero value — está aqui, explícito, para deixar
	// claro que não foi esquecido) + nenhuma tool de escalate em nenhum
	// sub-agente = nada que este loopagent alguma vez produz consegue pará-lo.
	root, err := loopagent.New(loopagent.Config{
		AgentConfig: agent.Config{
			Name:        "unbounded_review_loop",
			Description: "Runs unbounded_reviewer forever — no MaxIterations, no exit_loop tool anywhere.",
			SubAgents:   []agent.Agent{reviewer},
		},
		MaxIterations: 0,
	})
	if err != nil {
		log.Fatalf("failed to create loop root: %v", err)
	}

	r, err := runner.NewInMemory("exercicio_3_loop", root)
	if err != nil {
		log.Fatalf("failed to create runner: %v", err)
	}

	fmt.Printf("rodando o loop sem MaxIterations e sem exit_loop — vou pará-lo sozinho em %s "+
		"(isso é só desta demo; o loop em si não tem teto nenhum)\n\n", demoTimeout)

	runDemo(ctx, r)
}

// runDemo consome o loop até o demoTimeout expirar e reporta, sem ambiguidade,
// que quem parou o processo foi o timeout da demo — não exit_loop (nenhuma
// tool dessas existe aqui) e não MaxIterations (é 0, sem teto).
func runDemo(ctx context.Context, r *runner.Runner) {
	demoCtx, cancel := context.WithTimeout(ctx, demoTimeout)
	defer cancel()

	userMsg := genai.NewContentFromText("revise o plano de rollout do checkout-api", genai.RoleUser)

	iteration := 0
	for event, err := range r.Run(demoCtx, "demo_user", "demo_session", userMsg, agent.RunConfig{}) {
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				fmt.Printf("\n\n--- parado pelo timeout da demo (%s) depois de %d resposta(s) do reviewer ---\n",
					demoTimeout, iteration)
				fmt.Println("Nem exit_loop (não existe aqui) nem MaxIterations (é 0) jamais teriam parado isto:")
				fmt.Println("sem uma dessas duas saídas, loopagent.Run (agent.go:75-105) é um `for {}` puro.")
				return
			}
			log.Fatalf("runner returned unexpected error: %v", err)
		}
		if event.Content == nil {
			continue
		}
		hasText := false
		for _, p := range event.Content.Parts {
			if p.Text != "" {
				hasText = true
				fmt.Print(p.Text)
			}
		}
		if hasText {
			iteration++
			fmt.Printf("\n--- fim da resposta #%d do reviewer; o loop vai chamá-lo de novo ---\n", iteration)
		}
	}
}
