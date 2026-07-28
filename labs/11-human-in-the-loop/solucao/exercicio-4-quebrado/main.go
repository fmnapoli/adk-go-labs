// exercicio-4-quebrado — Exercício 4 do Lab 11 (quebrado de propósito):
// resume não idempotente. Um único nó re-entry (RerunOnResume = &true)
// junta "pedir aprovação" e "executar" — e comete o erro clássico de
// colocar o efeito colateral (o restart) ANTES do ponto de pausa, no corpo
// da função. Como re-entry RE-RODA A FUNÇÃO INTEIRA DO ZERO a cada
// reativação (não só a parte depois de ResumeOrRequestInput), o efeito
// colateral roda de novo no resume — mesmo que, no ponto em que rodou pela
// primeira vez, a aprovação ainda nem tivesse sido pedida.
//
// Ao contrário do Lab 10's exercicio-3-quebrado (onde a repetição vem de
// RetryConfig reativando um dynamic node), aqui a reativação vem do
// mecanismo de HITL re-entry em si — não precisa de retry nenhum, só de
// RerunOnResume = &true com o efeito colateral no lugar errado.
//
//	go run ./labs/11-human-in-the-loop/solucao/exercicio-4-quebrado console
//	FIX=1 go run ./labs/11-human-in-the-loop/solucao/exercicio-4-quebrado console
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync/atomic"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// activations conta quantas vezes o CORPO do nó rodou nesta invocation (1
// no primeiro pass, 2 depois do resume). restartCount conta quantas vezes
// o efeito colateral (o "restart" simulado) realmente disparou — mesmo
// idioma do Lab 10 ("restart real-execution #%d"), reaproveitado aqui
// porque mede exatamente a mesma coisa: execuções REAIS, não reativações.
var (
	activations  int32
	restartCount int32
)

// restartFn é o nó único deste exercício. fix=false (default) dispara o
// "restart" ANTES de perguntar; fix=true move o mesmo código pra DEPOIS da
// aprovação — a única mudança entre as duas versões.
func restartFn(ctx agent.Context, service string, emit func(*session.Event) error) (string, error) {
	act := atomic.AddInt32(&activations, 1)
	fix := os.Getenv("FIX") == "1"

	doRestart := func() string {
		n := atomic.AddInt32(&restartCount, 1)
		detail := fmt.Sprintf("restart real-execution #%d for %s", n, service)
		log.Printf("activation #%d: side effect fired — %s", act, detail)
		return detail
	}

	var preDetail string
	if !fix {
		// QUEBRADO: o restart acontece aqui, ANTES de saber se o humano
		// vai aprovar — e portanto roda de novo em toda reativação.
		preDetail = doRestart()
	}

	reply, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
		InterruptID: "approve-" + ctx.InvocationID(),
		Message:     fmt.Sprintf("Approve restart of %s? (yes/no)", service),
	})
	if err != nil {
		return "", err
	}

	approved := strings.EqualFold(fmt.Sprint(reply), "yes")
	if !approved {
		return "", fmt.Errorf("rejected by operator")
	}

	var detail string
	if fix {
		// CONSERTADO: o restart só acontece aqui, DEPOIS de confirmar a
		// aprovação — em qualquer reativação, isso só roda uma vez, porque
		// na segunda reativação ResumeOrRequestInput já devolve a resposta
		// e o corpo passa direto por aqui sem pausar de novo.
		detail = doRestart()
	} else {
		detail = preDetail
	}

	label := "BROKEN"
	if fix {
		label = "FIXED"
	}
	summary := fmt.Sprintf("%s: node reactivated %d time(s), side effect fired %d time(s) for 1 approved restart — %s",
		label, atomic.LoadInt32(&activations), atomic.LoadInt32(&restartCount), detail)
	log.Print(summary)
	return summary, nil
}

func main() {
	ctx := context.Background()
	rerun := true

	node := workflow.NewEmittingFunctionNode[string, string]("restart_with_approval", restartFn,
		workflow.NodeConfig{RerunOnResume: &rerun})

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "exercicio4_quebrado",
		Description: "single re-entry node whose side effect runs before the approval it's supposedly gated by",
		Edges:       workflow.Chain(workflow.Start, node),
	})
	if err != nil {
		log.Fatalf("failed to build workflow: %v", err)
	}

	log.Printf("exercicio-4-quebrado ready (FIX=%v) — type a service, then answer yes/no", os.Getenv("FIX") == "1")

	launcherCfg := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, launcherCfg, os.Args[1:]); err != nil {
		log.Fatalf("run failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
}
